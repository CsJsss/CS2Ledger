package orm

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

func TestLeasePolicyRevisionCAS(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	p := &model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Mode: "preview", Enabled: true,
		AuthRepriceSublet: true,
		LongEnabled:       true,
		MaxDays:           30,
		CompensationType:  ptr(int64(0)),
	}
	if err := o.CreateLeasePolicy(p); err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.ID == 0 || p.Revision != 0 {
		t.Fatalf("expected id set and revision 0, got %+v", p)
	}

	// update with expected revision succeeds, revision bumps to 1
	p.AuthRepriceNormal = true
	if err := o.UpdateLeasePolicyWithRevision(p); err != nil {
		t.Fatalf("update with matching revision: %v", err)
	}
	if p.Revision != 1 {
		t.Fatalf("expected revision 1 after update, got %d", p.Revision)
	}

	// stale revision fails
	stale := *p
	stale.Revision = 0
	if err := o.UpdateLeasePolicyWithRevision(&stale); !errors.Is(err, ErrLeaseRevisionMismatch) {
		t.Fatalf("expected ErrLeaseRevisionMismatch, got %v", err)
	}

	// CAS also constrains account and id
	wrongAcc := *p
	wrongAcc.AccountID = 999
	if err := o.UpdateLeasePolicyWithRevision(&wrongAcc); !errors.Is(err, ErrLeaseRevisionMismatch) {
		t.Fatalf("expected mismatch for wrong account, got %v", err)
	}
}

func TestLeasePolicy_ExplicitZeroValues(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	p := &model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, LongEnabled: true, MaxDays: 30,
		CompensationType: ptr(int64(0)),
	}
	if err := o.CreateLeasePolicy(p); err != nil {
		t.Fatalf("create: %v", err)
	}

	// turn off long-rent and clear compensation — must write false/nil, not skip
	p.LongEnabled = false
	p.CompensationType = nil
	if err := o.UpdateLeasePolicyWithRevision(p); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := o.FindLeasePoliciesByAccount(1)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 1 || got[0].LongEnabled || got[0].CompensationType != nil {
		t.Fatalf("expected false/nil persisted, got %+v", got)
	}

	// fresh create with LongEnabled=false must read back false
	p2 := &model.LeasePolicy{
		AccountID: 2, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, LongEnabled: false,
	}
	if err := o.CreateLeasePolicy(p2); err != nil {
		t.Fatalf("create: %v", err)
	}
	got2, err := o.FindLeasePoliciesByAccount(2)
	if err != nil || len(got2) != 1 {
		t.Fatalf("find: %v %+v", err, got2)
	}
	if got2[0].LongEnabled {
		t.Fatal("expected LongEnabled=false read back")
	}
}

func TestLeaseTargetUpsert(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	tgt := &model.LeaseTarget{
		AccountID: 1, Kind: "listing", ExternalID: "c-1",
		AssetID: "a-1", Channel: "lease", LastConfirmedPrice: 100,
	}
	if err := o.UpsertLeaseTarget(tgt); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	tgt2 := &model.LeaseTarget{
		AccountID: 1, Kind: "listing", ExternalID: "c-1",
		AssetID: "a-1", Channel: "lease", LastConfirmedPrice: 200,
	}
	if err := o.UpsertLeaseTarget(tgt2); err != nil {
		t.Fatalf("upsert again: %v", err)
	}

	all, err := o.FindLeaseTargetsByAccount(1)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("expected single row after upsert, got %d", len(all))
	}
	if all[0].LastConfirmedPrice != 200 {
		t.Fatalf("expected fields updated, got %+v", all[0])
	}
}

func TestLeaseActionCreateAndList(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	a1 := &model.LeaseAction{ActionID: "act-1", RunID: "run-1", AccountID: 1, ResourceKey: "c-1", Operation: "reprice", Status: "preview"}
	a2 := &model.LeaseAction{ActionID: "act-2", RunID: "run-1", AccountID: 1, ResourceKey: "c-2", Operation: "reprice", Status: "preview"}
	if err := o.CreateLeaseAction(a1); err != nil {
		t.Fatalf("create a1: %v", err)
	}
	if err := o.CreateLeaseAction(a2); err != nil {
		t.Fatalf("create a2: %v", err)
	}

	all, err := o.FindLeaseActionsByAccount(1, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(all))
	}
	if all[0].ActionID != "act-2" {
		t.Fatalf("expected newest first, got %+v", all[0])
	}
	one, err := o.FindLeaseActionsByAccount(1, 1)
	if err != nil || len(one) != 1 || one[0].ActionID != "act-2" {
		t.Fatalf("limit 1: %v %+v", err, one)
	}
}

func TestCreateLeaseAction_DistinguishesInFlightFromOtherUniqueErrors(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	first := &model.LeaseAction{ActionID: "act-1", RunID: "run-1", AccountID: 1, ResourceKey: "c-1", AssetID: "a-1", Operation: "reprice", Status: "pending"}
	if err := o.CreateLeaseAction(first); err != nil {
		t.Fatalf("create first: %v", err)
	}
	second := &model.LeaseAction{ActionID: "act-2", RunID: "run-1", AccountID: 1, ResourceKey: "c-1", AssetID: "a-2", Operation: "reprice", Status: "pending"}
	if err := o.CreateLeaseAction(second); !errors.Is(err, ErrLeaseActionInFlight) {
		t.Fatalf("same resource must map to in-flight, got %v", err)
	}
	dupID := &model.LeaseAction{ActionID: "act-1", RunID: "run-1", AccountID: 1, ResourceKey: "c-2", AssetID: "a-3", Operation: "reprice", Status: "preview"}
	if err := o.CreateLeaseAction(dupID); err == nil || errors.Is(err, ErrLeaseActionInFlight) {
		t.Fatalf("duplicate action ID must surface as a real error, got %v", err)
	}
}

func TestSaveLeaseRound_RollsBackOnActionFailure(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	// pre-existing action occupies the unique action_id
	if err := o.CreateLeaseAction(&model.LeaseAction{
		ActionID: "act-dup", RunID: "run-0", AccountID: 1, ResourceKey: "c-0", Operation: "reprice", Status: "preview",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	targets := []model.LeaseTarget{
		{AccountID: 1, Kind: "listing", ExternalID: "c-1", Channel: "lease"},
	}
	// duplicate action_id fails the unique index; the whole round must roll back
	actions := []model.LeaseAction{
		{ActionID: "act-dup", RunID: "run-1", AccountID: 1, ResourceKey: "c-1", Operation: "reprice", Status: "preview"},
	}
	if err := o.SaveLeaseRound(targets, actions); err == nil {
		t.Fatal("expected save round to fail")
	}
	got, err := o.FindLeaseTargetsByAccount(1)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected targets rolled back, got %+v", got)
	}
}

func TestSaveLeaseRound_Success(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	targets := []model.LeaseTarget{
		{AccountID: 1, Kind: "listing", ExternalID: "c-1", Channel: "lease", LastConfirmedPrice: 5},
	}
	actions := []model.LeaseAction{
		{ActionID: "act-1", RunID: "run-1", AccountID: 1, ResourceKey: "c-1", Operation: "reprice", Status: "preview"},
	}
	if err := o.SaveLeaseRound(targets, actions); err != nil {
		t.Fatalf("save round: %v", err)
	}
	tgts, _ := o.FindLeaseTargetsByAccount(1)
	acts, _ := o.FindLeaseActionsByAccount(1, 0)
	if len(tgts) != 1 || len(acts) != 1 {
		t.Fatalf("expected 1 target + 1 action, got %d + %d", len(tgts), len(acts))
	}
}

func TestPauseLeaseTarget_PreservesFields(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	tgt := &model.LeaseTarget{
		AccountID: 1, Kind: "listing", ExternalID: "c-1",
		AssetID: "a-1", Channel: "zero_cd", TemplateID: "tpl-1",
		LastConfirmedPrice: 100, FirstConfirmedPrice: 90, FirstConfirmedAt: 111,
		LastPriceChangeAt: 222, ObservedAt: 333,
	}
	if err := o.UpsertLeaseTarget(tgt); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := o.PauseLeaseTarget(1, "c-1", "检测到人工改价，暂停托管"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	got, _ := o.FindLeaseTargetsByAccount(1)
	if len(got) != 1 || got[0].PausedReason != "检测到人工改价，暂停托管" {
		t.Fatalf("expected pause set, got %+v", got)
	}
	if got[0].LastConfirmedPrice != 100 || got[0].FirstConfirmedPrice != 90 ||
		got[0].FirstConfirmedAt != 111 || got[0].LastPriceChangeAt != 222 ||
		got[0].AssetID != "a-1" || got[0].TemplateID != "tpl-1" || got[0].ObservedAt != 333 {
		t.Fatalf("pause must preserve all other fields, got %+v", got[0])
	}
}

func TestListEnabledLeaseAccountPolicies(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	for i := uint(1); i <= 3; i++ {
		p := &model.LeasePolicy{
			AccountID: i, ScopeType: model.LeaseScopeAccount, ScopeID: "",
			Enabled: i != 3, // account 3 disabled
		}
		if err := o.CreateLeasePolicy(p); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	// non-account scope row must not appear
	item := &model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true}
	if err := o.CreateLeasePolicy(item); err != nil {
		t.Fatalf("create item: %v", err)
	}

	enabled, err := o.ListEnabledLeaseAccountPolicies()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(enabled) != 2 {
		t.Fatalf("expected 2 enabled account policies, got %+v", enabled)
	}
	for _, p := range enabled {
		if p.ScopeType != model.LeaseScopeAccount || !p.Enabled {
			t.Fatalf("unexpected policy: %+v", p)
		}
	}
}

func TestListLeaseBills(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	rows := []model.BillRecord{
		{AccountID: 1, TypeID: model.BillTypeRentalIncome, ThisMoney: 1000, AddTime: 1000},
		{AccountID: 1, TypeID: model.BillTypeRentalFee, ThisMoney: -60, AddTime: 2000},
		{AccountID: 1, TypeID: model.BillTypeRentalIncome, ThisMoney: 500, AddTime: 3000}, // outside range
		{AccountID: 2, TypeID: model.BillTypeRentalIncome, ThisMoney: 999, AddTime: 1500}, // other account
	}
	for i := range rows {
		if err := o.CreateBill(&rows[i]); err != nil {
			t.Fatalf("create bill: %v", err)
		}
	}

	bills, err := o.ListLeaseBills(1, 0, 2500)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(bills) != 2 {
		t.Fatalf("expected 2 bills in range, got %+v", bills)
	}
}

func TestLeaseMigrationsApply(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)

	mfs := repoFSForTest(t)
	_, gdb, err := NewORM(db, mfs)
	if err != nil {
		t.Fatalf("NewORM: %v", err)
	}

	var version int
	if err := gdb.Raw("SELECT COALESCE(MAX(version),0) FROM schema_version").Scan(&version).Error; err != nil {
		t.Fatalf("version: %v", err)
	}
	if version < 6 {
		t.Fatalf("expected schema_version >= 6, got %d", version)
	}
	if !gdb.Migrator().HasIndex(&model.LeaseAction{}, "idx_lease_actions_asset") {
		t.Fatal("missing asset claim index")
	}
	for _, table := range []string{"lease_policies", "lease_targets", "lease_actions"} {
		if !gdb.Migrator().HasTable(table) {
			t.Fatalf("expected table %s", table)
		}
	}
	var idx string
	if err := gdb.Raw("SELECT name FROM sqlite_master WHERE type='index' AND name='idx_lease_actions_pending'").Scan(&idx).Error; err != nil {
		t.Fatalf("partial index: %v", err)
	}
	if idx != "idx_lease_actions_pending" {
		t.Fatalf("expected partial unique index, got %q", idx)
	}
}

func ptr[T any](v T) *T { return &v }

func TestLeaseUpgradeFromGoodsPrices(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	files := repoFSForTest(t)
	_, old, err := NewORM(db, migrationsBefore{files, "006_"})
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Exec("INSERT INTO user_config(key,value) VALUES('test','preserved')").Error; err != nil {
		t.Fatal(err)
	}
	_, upgraded, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	var value string
	if err := upgraded.Raw("SELECT value FROM user_config WHERE key='test'").Row().Scan(&value); err != nil || value != "preserved" {
		t.Fatalf("existing config after upgrade: %q, err %v", value, err)
	}
	p := model.LeasePolicy{AccountID: 1, ScopeType: "account", RoundCap: 5}
	target := model.LeaseTarget{AccountID: 1, Kind: "asset", ExternalID: "a", AutoListed: true}
	action := model.LeaseAction{AccountID: 1, ActionID: "x", RunID: "r", ResourceKey: "a", Operation: "list_asset", Status: "preview", ItemName: "test"}
	for _, row := range []any{&p, &target, &action} {
		if err := upgraded.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := upgraded.Delete(&action).Error; err != nil {
		t.Fatal(err)
	}
	_, reopened, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	var saved model.LeasePolicy
	var observed model.LeaseTarget
	var archived model.LeaseAction
	for _, row := range []any{&saved, &observed, &archived} {
		if err := reopened.Unscoped().First(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if saved.RoundCap != 5 || !observed.AutoListed || archived.ItemName != action.ItemName {
		t.Fatal("lease fields changed on reopen")
	}
	if !saved.CreatedAt.Equal(p.CreatedAt) || !observed.UpdatedAt.Equal(target.UpdatedAt) || !archived.DeletedAt.Valid || !archived.DeletedAt.Time.Equal(action.DeletedAt.Time) {
		t.Fatal("lease timestamps changed on reopen")
	}
	if err := reopened.Exec("INSERT INTO lease_policies(account_id,scope_type,scope_id,long_enabled) VALUES(2,'account','',0)").Error; err != nil {
		t.Fatal(err)
	}
	var fresh model.LeasePolicy
	if err := reopened.Where("account_id = ?", 2).First(&fresh).Error; err != nil {
		t.Fatal(err)
	}
	if fresh.RoundCap != 30 || fresh.LongLeaseDays != 60 || fresh.DepositMinBP != 12000 || fresh.DepositMaxBP != 16000 {
		t.Fatalf("unexpected lease defaults: %+v", fresh)
	}
}

func TestLeaseUrgeMigrationCreatesColumns(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	files := repoFSForTest(t)
	old, oldDB, err := NewORM(db, migrationsBefore{files, "009_"})
	if err != nil {
		t.Fatal(err)
	}
	if old == nil {
		t.Fatal("old ORM nil")
	}
	columns := func(table string) map[string]bool {
		rows, err := oldDB.Raw("PRAGMA table_info(" + table + ")").Rows()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]bool{}
		for rows.Next() {
			var cid, notnull, pk int
			var name, ctype string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				t.Fatal(err)
			}
			out[name] = true
		}
		return out
	}
	if columns("lease_policies")["urge_interval_minutes"] || columns("lease_targets")["last_urge_at"] {
		t.Fatal("urge columns must not exist before 009")
	}
	o, upgraded, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	if !columns("lease_policies")["urge_interval_minutes"] || !columns("lease_targets")["last_urge_at"] {
		t.Fatal("009 must create urge columns")
	}
	p := model.LeasePolicy{AccountID: 1, ScopeType: "account", Enabled: true, CycleMinutes: 30, Timezone: "Asia/Shanghai"}
	if err := o.CreateLeasePolicy(&p); err != nil {
		t.Fatal(err)
	}
	var saved model.LeasePolicy
	if err := upgraded.First(&saved, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.UrgeIntervalMinutes != 60 {
		t.Fatalf("default urge interval = %d, want 60", saved.UrgeIntervalMinutes)
	}
}

func TestLeaseTrendMigrationCreatesTable(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	files := repoFSForTest(t)
	_, old, err := NewORM(db, migrationsBefore{files, "008_"})
	if err != nil {
		t.Fatal(err)
	}
	if old.Migrator().HasTable("lease_trend_points") {
		t.Fatal("lease_trend_points must not exist before 008")
	}
	o, upgraded, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	if !upgraded.Migrator().HasTable("lease_trend_points") {
		t.Fatal("008 must create lease_trend_points")
	}
	if err := o.SaveLeaseTrend(&model.LeaseTrendPoint{AccountID: 1, Hour: 2, CollectedAt: 20, Orders: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestLeaseTrendLatestPerAccountHour(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()
	for _, p := range []model.LeaseTrendPoint{{AccountID: 1, Hour: 2, CollectedAt: 20}, {AccountID: 1, Hour: 1, CollectedAt: 11}, {AccountID: 1, Hour: 1, CollectedAt: 12}, {AccountID: 1, Hour: 1, CollectedAt: 10}, {AccountID: 2, Hour: 1, CollectedAt: 13}} {
		if err := o.SaveLeaseTrend(&p); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := o.ListLeaseTrend(1)
	if err != nil || len(rows) != 2 || rows[0].CollectedAt != 12 || rows[1].CollectedAt != 20 {
		t.Fatalf("%+v %v", rows, err)
	}
}

func TestLeaseReferenceMigrationAndUpsert(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	files := repoFSForTest(t)
	if _, _, err = NewORM(db, migrationsBefore{files, "012_"}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO lease_reference_prices VALUES
 ('1','同名',100,'inventory',1),('2','同名',200,'listings',2)`); err != nil {
		t.Fatal(err)
	}
	o, _, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := o.LeaseReferencePricesSince("uuyp", 0)
	if err != nil || len(migrated) != 1 || migrated[0].PriceFen != 200 || migrated[0].ItemName != "同名" {
		t.Fatalf("migration: %+v err=%v", migrated, err)
	}
	row := model.LeaseReferencePrice{Platform: "uuyp", ItemName: "爪子刀（★） | 自由之手 (久经沙场)", PriceFen: 277000, Source: "inventory", ObservedAt: 10}
	for _, at := range []int64{10, 20, 15} {
		row.ObservedAt = at
		if err = o.SaveLeaseReferencePrices([]model.LeaseReferencePrice{row}); err != nil {
			t.Fatal(err)
		}
	}
	row.Platform = "other"
	row.PriceFen = 123
	row.ObservedAt = 30
	if err = o.SaveLeaseReferencePrices([]model.LeaseReferencePrice{row}); err != nil {
		t.Fatal(err)
	}
	rows, err := o.LeaseReferencePricesSince("uuyp", 15)
	if err != nil || len(rows) != 1 || rows[0].ObservedAt != 20 || rows[0].PriceFen != 277000 {
		t.Fatalf("prices=%+v err=%v", rows, err)
	}
}
