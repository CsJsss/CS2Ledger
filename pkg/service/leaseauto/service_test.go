package leaseauto

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// mockReader implements platform.LeaseReader for service tests.
type mockReader struct {
	snap          platform.LeaseSnapshot
	orderSnap     platform.LeaseSnapshot
	orderSnaps    []platform.LeaseSnapshot
	orderIdx      int
	quotes        map[platform.QuoteKey][]platform.Quote
	quoteCalls    int
	snapCalls     int32
	inFlight      int32
	maxFlight     int32
	inspectStates []platform.LiveState
	inspectIdx    int
}

func (m *mockReader) LeaseWritesVerified() bool { return true }
func (m *mockReader) Snapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	cur := atomic.AddInt32(&m.inFlight, 1)
	for {
		max := atomic.LoadInt32(&m.maxFlight)
		if cur <= max || atomic.CompareAndSwapInt32(&m.maxFlight, max, cur) {
			break
		}
	}
	atomic.AddInt32(&m.snapCalls, 1)
	time.Sleep(20 * time.Millisecond)
	atomic.AddInt32(&m.inFlight, -1)
	return m.snap, nil
}

func (m *mockReader) OrderSnapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	if m.orderIdx < len(m.orderSnaps) {
		sn := m.orderSnaps[m.orderIdx]
		m.orderIdx++
		return sn, nil
	}
	return m.orderSnap, nil
}

func (m *mockReader) Quotes(ctx context.Context, key platform.QuoteKey) ([]platform.Quote, error) {
	m.quoteCalls++
	if qs, ok := m.quotes[key]; ok {
		return qs, nil
	}
	for k, qs := range m.quotes {
		if k.TemplateID == key.TemplateID {
			return qs, nil
		}
	}
	return nil, nil
}

func (m *mockReader) Inspect(ctx context.Context, ref platform.TargetRef) (platform.LiveState, error) {
	if m.inspectIdx < len(m.inspectStates) {
		st := m.inspectStates[m.inspectIdx]
		m.inspectIdx++
		return st, nil
	}
	return platform.LiveState{}, nil
}

func mockQuotes(shorts ...int64) []platform.Quote {
	return mockQuotesTpl("tpl-1", shorts...)
}

func mockQuotesTpl(tpl string, shorts ...int64) []platform.Quote {
	qs := quotesWithShorts(shorts...)
	for i := range qs {
		l := qs[i].ShortDailyRent - 2
		qs[i].LongDailyRent = &l
		qs[i].TemplateID = tpl
		qs[i].FetchedAt = nowMs
	}
	return qs
}

func mkService(t *testing.T, reader platform.LeaseReader) (LeaseInterface, orm.ORMInterface) {
	t.Helper()
	svc, o, _ := mkServiceDB(t, reader)
	return svc, o
}

func mkServiceDB(t *testing.T, reader platform.LeaseReader) (LeaseInterface, orm.ORMInterface, *orm.GormDB) {
	t.Helper()
	o, db, err := orm.NewTestORM()
	if err != nil {
		t.Fatalf("test orm: %v", err)
	}
	svc := NewService(nil, o, func(acc *model.Account) (platform.LeaseReader, error) {
		if acc.Platform != platform.PlatformYoupin {
			return nil, fmt.Errorf("平台不支持租赁自动化: %s", acc.Platform)
		}
		if reader == nil {
			return nil, errors.New("no reader")
		}
		return reader, nil
	}, func(*model.Account) (platform.LeaseWriter, error) {
		return nil, errors.New("no writer")
	}, func() time.Time { return time.UnixMilli(nowMs) })
	return svc, o, db
}

func seedLeaseMarket(t *testing.T, db *orm.GormDB, name string, price float64) {
	t.Helper()
	if err := db.Exec("INSERT INTO market_prices (market_hash_name,youpin_price,updated_at) VALUES (?,?,?)", name, price, nowMs/1000).Error; err != nil {
		t.Fatal(err)
	}
}

func mkAccount(o orm.ORMInterface, platformName string) *model.Account {
	acc := &model.Account{Name: "acc-" + platformName, Platform: platformName, Cookie: "token"}
	if err := o.CreateAccount(acc); err != nil {
		panic(err)
	}
	return acc
}

func baseSnap() platform.LeaseSnapshot {
	return platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceInventory: true,
			platform.LeaseSourceLeasedOut: true,
			platform.LeaseSourceSublet:    true,
			platform.LeaseSourceListings:  true,
		},
	}
}

func svcPolicies(acc *model.Account) []model.LeasePolicy {
	return []model.LeasePolicy{
		{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
			Enabled: true, Mode: model.LeaseModePreview,
			AuthRepriceSublet: true, AuthRepriceNormal: true,
			AuthListNormal: true, AuthEnableSublet: true,
			MinDailyRentFen: 1, MaxDailyRentFen: 10000,
			CoefficientBP: 10000, PricingMode: model.LeasePricingMedian5,
			LongEnabled: true, MaxDays: 30, CompensationType: int64p(0),
			DepositPositionBP: int64p(5000), Timezone: "Asia/Shanghai", RoundCap: 5},
	}
}

func TestPreviewLeasePlan_Success(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
		{CommodityID: "c-2", AssetID: "a-2", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)

	policies := svcPolicies(acc)
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true},
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-2", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		if err := o.CreateLeasePolicy(&policies[i]); err != nil {
			t.Fatalf("create policy: %v", err)
		}
	}

	preview, err := svc.PreviewLeasePlan(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("PreviewLeasePlan: %v", err)
	}
	if len(preview.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(preview.Entries))
	}
	if preview.Entries[0].Action != "reprice" || preview.Entries[1].Action != "reprice" {
		t.Fatalf("expected reprice entries: %+v", preview.Entries)
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 2 {
		t.Fatalf("expected 2 persisted targets, got %d", len(targets))
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 2 {
		t.Fatalf("expected 2 preview actions, got %d", len(actions))
	}
	if actions[0].Status != "preview" || actions[0].RunID != actions[1].RunID || actions[0].RunID == "" {
		t.Fatalf("expected preview actions with shared run id: %+v", actions)
	}
}

func TestPreviewLeasePlan_AccountDisabled(t *testing.T) {
	reader := &mockReader{snap: baseSnap()}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	// no policy at all
	preview, err := svc.PreviewLeasePlan(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("PreviewLeasePlan: %v", err)
	}
	if len(preview.Entries) != 0 || len(preview.Warnings) == 0 {
		t.Fatalf("expected empty preview with warning, got %+v", preview)
	}
	if reader.snapCalls != 0 {
		t.Fatal("Snapshot must not be called for disabled account")
	}

	// disabled policy
	pol := svcPolicies(acc)
	pol[0].Enabled = false
	if err := o.CreateLeasePolicy(&pol[0]); err != nil {
		t.Fatalf("create policy: %v", err)
	}
	preview2, _ := svc.PreviewLeasePlan(context.Background(), acc.ID)
	if len(preview2.Entries) != 0 || reader.snapCalls != 0 {
		t.Fatalf("disabled policy must not hit network: %+v calls=%d", preview2, reader.snapCalls)
	}
}

func TestPreviewLeasePlan_UnsupportedPlatform(t *testing.T) {
	reader := &mockReader{snap: baseSnap()}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformBuff)
	policies := svcPolicies(acc)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	if _, err := svc.PreviewLeasePlan(context.Background(), acc.ID); err == nil {
		t.Fatal("expected error for unsupported platform")
	}
}

func TestPreviewLeasePlan_QuotesShared(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
		{CommodityID: "c-2", AssetID: "a-2", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true},
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-2", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	if _, err := svc.PreviewLeasePlan(context.Background(), acc.ID); err != nil {
		t.Fatalf("PreviewLeasePlan: %v", err)
	}
	if reader.quoteCalls != 1 {
		t.Fatalf("expected 1 quote fetch for shared market, got %d", reader.quoteCalls)
	}
}

func TestPreviewLeasePlan_IncompleteBlocksWrites(t *testing.T) {
	snap := baseSnap()
	snap.Complete[platform.LeaseSourceListings] = false
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	preview, err := svc.PreviewLeasePlan(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("PreviewLeasePlan: %v", err)
	}
	if len(preview.Entries) != 1 || preview.Entries[0].Action != "none" ||
		preview.Entries[0].Reason != "snapshot_incomplete:listings" {
		t.Fatalf("expected blocked entry, got %+v", preview.Entries)
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 0 {
		t.Fatalf("expected no action rows when blocked, got %+v", actions)
	}
	if len(preview.Warnings) == 0 {
		t.Fatal("expected incompleteness warning")
	}
}

func TestSaveLeasePolicy_RevisionConflict(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "", Enabled: true, Mode: model.LeaseModePreview, LongEnabled: true, Timezone: "Asia/Shanghai", CycleMinutes: 30}
	if err := svc.SaveLeasePolicy(p); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, _ := svc.ListLeasePolicies(acc.ID)
	if len(got) != 1 {
		t.Fatalf("expected 1 policy, got %+v", got)
	}
	// update with matching revision
	p2 := got[0]
	p2.Enabled = false
	if err := svc.SaveLeasePolicy(p2); err != nil {
		t.Fatalf("save with revision: %v", err)
	}
	// stale revision
	p3 := got[0]
	p3.Enabled = true
	if err := svc.SaveLeasePolicy(p3); !errors.Is(err, orm.ErrLeaseRevisionMismatch) {
		t.Fatalf("expected revision mismatch, got %v", err)
	}
}

func TestSaveLeasePolicy_FirstEdit(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "", Enabled: true, Mode: model.LeaseModePreview, LongEnabled: true, Timezone: "Asia/Shanghai", CycleMinutes: 30}
	if err := svc.SaveLeasePolicy(p); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := svc.ListLeasePolicies(acc.ID)
	if err != nil || len(got) != 1 || got[0].Revision != 0 {
		t.Fatalf("list: %v %+v", err, got)
	}
	// 以非零 ID 和 revision 0 关闭
	loaded := got[0]
	loaded.Enabled = false
	if err := svc.SaveLeasePolicy(loaded); err != nil {
		t.Fatalf("disable: %v", err)
	}
	got2, _ := svc.ListLeasePolicies(acc.ID)
	if len(got2) != 1 || got2[0].Revision != 1 || got2[0].Enabled {
		t.Fatalf("expected single row revision 1 disabled, got %+v", got2)
	}
	// 重新开启
	re := got2[0]
	re.Enabled = true
	if err := svc.SaveLeasePolicy(re); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	got3, _ := svc.ListLeasePolicies(acc.ID)
	if len(got3) != 1 || !got3[0].Enabled || got3[0].Revision != 2 {
		t.Fatalf("expected enabled revision 2, got %+v", got3)
	}
}

func TestSaveLeasePolicy_Validation(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	cases := []struct {
		name string
		p    model.LeasePolicy
	}{
		{"bad timezone", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, Timezone: "Mars/Olympus"}},
		{"cycle too small", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, Timezone: "Asia/Shanghai", CycleMinutes: 1}},
		{"account scope id", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "x", Timezone: "Asia/Shanghai", CycleMinutes: 30}},
		{"item scope empty id", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "", Timezone: "Asia/Shanghai", CycleMinutes: 30}},
		{"bad pricing mode", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, Timezone: "Asia/Shanghai", CycleMinutes: 30, PricingMode: "bogus"}},
		{"bad deposit position", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, Timezone: "Asia/Shanghai", CycleMinutes: 30, DepositPositionBP: int64p(10001)}},
		{"bad scope type", model.LeasePolicy{AccountID: acc.ID, ScopeType: "bogus", ScopeID: "x", Timezone: "Asia/Shanghai", CycleMinutes: 30}},
		{"nonzero revision as new", model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, Timezone: "Asia/Shanghai", CycleMinutes: 30, Revision: 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := svc.SaveLeasePolicy(tc.p); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestPreviewLeasePlan_SerialPerAccount(t *testing.T) {
	snap := baseSnap()
	reader := &mockReader{snap: snap}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.PreviewLeasePlan(context.Background(), acc.ID)
		}()
	}
	wg.Wait()
	if reader.maxFlight > 1 {
		t.Fatalf("expected serialized snapshots, max in-flight %d", reader.maxFlight)
	}
}

func TestPreviewLeasePlan_NoLedgerWrites(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	// seed ledger rows
	_ = o.CreateBill(&model.BillRecord{AccountID: acc.ID, TypeID: model.BillTypeRentalIncome, ThisMoney: 500, AddTime: nowMs})
	_ = o.CreateTrade(&model.TradeRecord{AccountID: acc.ID, TradeType: "buy", Quantity: 1})
	_ = o.UpsertInventory(&model.InventoryItem{AccountID: acc.ID, CS2Item: model.CS2Item{AssetID: "a-1"}, Status: model.InventoryStatusInInventory, Quantity: 1, ListedPrice: int64p(500)})

	if _, err := svc.PreviewLeasePlan(context.Background(), acc.ID); err != nil {
		t.Fatalf("preview: %v", err)
	}
	bills, _ := o.ListLeaseBills(acc.ID, 0, nowMs+1000)
	trades, _ := o.FindTradesByAccount(acc.ID, "buy", 100)
	inv, _ := o.FindInventoryByAccount(acc.ID, "")
	if len(bills) != 1 || len(trades) != 1 || len(inv) != 1 || inv[0].ListedPrice == nil || *inv[0].ListedPrice != 500 {
		t.Fatalf("preview must not touch ledger: bills=%d trades=%d inv=%+v", len(bills), len(trades), inv)
	}
}

func TestRefreshLeaseState_NoQuotesNoActions(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	if _, err := svc.RefreshLeaseState(context.Background(), acc.ID); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if reader.quoteCalls != 0 {
		t.Fatalf("state refresh must not fetch quotes, got %d", reader.quoteCalls)
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 0 {
		t.Fatalf("state refresh must not write actions, got %+v", actions)
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 1 {
		t.Fatalf("expected targets persisted, got %d", len(targets))
	}
}

func TestRecheckOrders_OnlyOrderSources(t *testing.T) {
	orderSnap := platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true,
			platform.LeaseSourceSublet:    true,
		},
		LeasedOut:        []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-2", TemplateID: "tpl-2", ExpiresAt: nowMs + 2*3600*1000}},
		SubletCandidates: []platform.SubletCandidate{{OrderID: "o-1", AssetID: "a-2", TemplateID: "tpl-2"}},
	}
	reader := &mockReader{snap: baseSnap(), orderSnap: orderSnap}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	// seed prev target
	_ = o.UpsertLeaseTarget(&model.LeaseTarget{AccountID: acc.ID, Kind: "order", ExternalID: "o-1", AssetID: "a-2", ExpiresAt: nowMs + 3*3600*1000})

	if err := svc.RecheckOrders(context.Background(), acc.ID); err != nil {
		t.Fatalf("recheck: %v", err)
	}
	if reader.snapCalls != 0 {
		t.Fatal("recheck must not run full snapshot")
	}
	if reader.quoteCalls != 0 {
		t.Fatal("recheck must not fetch quotes")
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 1 || targets[0].ExpiresAt != nowMs+2*3600*1000 {
		t.Fatalf("expected updated expiry, got %+v", targets)
	}
	if targets[0].Eligible == nil || !*targets[0].Eligible {
		t.Fatalf("expected eligible=true after candidate hit, got %v", targets[0].Eligible)
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 0 {
		t.Fatalf("recheck must not write actions, got %+v", actions)
	}
}

func TestRecheckOrders_IncompletePreservesFields(t *testing.T) {
	orderSnap := platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete:    map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: false, platform.LeaseSourceSublet: false},
	}
	reader := &mockReader{snap: baseSnap(), orderSnap: orderSnap}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	prev := &model.LeaseTarget{AccountID: acc.ID, Kind: "order", ExternalID: "o-1", AssetID: "a-2", ExpiresAt: nowMs + 3*3600*1000, Eligible: boolp(true)}
	_ = o.UpsertLeaseTarget(prev)

	if err := svc.RecheckOrders(context.Background(), acc.ID); err != nil {
		t.Fatalf("recheck: %v", err)
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 1 || targets[0].ExpiresAt != nowMs+3*3600*1000 || targets[0].Eligible == nil || !*targets[0].Eligible {
		t.Fatalf("incomplete recheck must preserve fields, got %+v", targets)
	}
}

func TestGetLeaseIncome(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	_ = o.CreateLeasePolicy(&model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "", Enabled: true, Timezone: "Asia/Shanghai"})

	rows := []model.BillRecord{
		{AccountID: acc.ID, TypeID: model.BillTypeRentalIncome, ThisMoney: 1000, AddTime: nowMs},               // 租金
		{AccountID: acc.ID, TypeID: model.BillTypeRenewalRental, ThisMoney: 200, AddTime: nowMs},               // 续租
		{AccountID: acc.ID, TypeID: model.BillTypeRentalFee, ThisMoney: -60, AddTime: nowMs},                   // 服务费
		{AccountID: acc.ID, TypeID: model.BillTypeSell, ThisMoney: 9999, AddTime: nowMs},                       // 无关
		{AccountID: acc.ID, TypeID: model.BillTypeRentalIncome, ThisMoney: 500, AddTime: nowMs + 24*3600*1000}, // 跨日边界（下一天）
	}
	for i := range rows {
		if err := o.CreateBill(&rows[i]); err != nil {
			t.Fatalf("bill: %v", err)
		}
	}

	inc, err := svc.GetLeaseIncome(acc.ID, nowMs, nowMs+24*3600*1000+10)
	if err != nil {
		t.Fatalf("income: %v", err)
	}
	if len(inc.Bills) != 4 {
		t.Fatalf("expected only rental bills: %+v", inc.Bills)
	}
	if inc.RentFen != 1500 || inc.RenewalFen != 200 || inc.FeeFen != -60 || inc.NetFen != 1640 {
		t.Fatalf("unexpected totals: %+v", inc)
	}
	// 日汇总：跨日边界 → 2 天；首日 1000+200-60=1140，次日 500
	if len(inc.Days) != 2 {
		t.Fatalf("expected 2 days, got %+v", inc.Days)
	}
	if inc.Days[0].NetFen != 1140 || inc.Days[1].NetFen != 500 {
		t.Fatalf("unexpected daily nets, got %+v", inc.Days)
	}
	// 与 SumRentalIncome 口径对账（注意范围过滤：这里区间覆盖全部租金账单）
	if inc.NetFen != inc.RentFen+inc.RenewalFen+inc.FeeFen {
		t.Fatal("net must equal rent+renewal+fee")
	}
	// 其他账号隔离
	acc2 := mkAccount(o, platform.PlatformYoupin+"-2")
	inc2, _ := svc.GetLeaseIncome(acc2.ID, nowMs, nowMs+24*3600*1000+10)
	if inc2.NetFen != 0 || len(inc2.Days) != 0 {
		t.Fatalf("expected zero income for other account, got %+v", inc2)
	}
	// 无收入区间
	inc3, _ := svc.GetLeaseIncome(acc.ID, nowMs+100*24*3600*1000, nowMs+100*24*3600*1000+100)
	if inc3.NetFen != 0 || len(inc3.Days) != 0 {
		t.Fatalf("expected zero for empty range, got %+v", inc3)
	}
	_ = fmt.Sprintf("%v", svc)
}

// ---------------------------------------------------------------------------
// B5: RunLeaseOnce / SetLeasePaused
// ---------------------------------------------------------------------------

func (*mockReader) RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error) {
	return &platform.RepriceTerms{ZeroCD: &platform.ZeroCDTerms{Switch: 1, PricingType: 0, PricingMinPercent: 95, HasPricingType: true, HasMinCoefficient: true}}, nil
}

type svcWriter struct {
	repriceZero, listZero *platform.ListZeroCDConfig
	receipt               platform.Receipt
	err                   error
	calls                 int
	urged                 []string
}

func (w *svcWriter) Reprice(ctx context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	w.repriceZero = req.ZeroCD
	w.calls++
	return w.receipt, w.err
}
func (w *svcWriter) ListAsset(ctx context.Context, req platform.ListRequest) (platform.Receipt, error) {
	w.listZero = req.ZeroCD
	return w.receipt, w.err
}
func (w *svcWriter) EnableSublet(ctx context.Context, req platform.SubletRequest) (platform.Receipt, error) {
	return w.receipt, w.err
}
func (w *svcWriter) UrgeDelivery(ctx context.Context, req platform.UrgeDeliveryRequest) (platform.Receipt, error) {
	w.urged = append(w.urged, req.OrderID)
	return w.receipt, w.err
}

func mkServiceFull(t *testing.T, reader platform.LeaseReader, writer platform.LeaseWriter) (LeaseInterface, orm.ORMInterface) {
	t.Helper()
	o, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatalf("test orm: %v", err)
	}
	svc := NewService(nil, o,
		func(acc *model.Account) (platform.LeaseReader, error) {
			if acc.Platform != platform.PlatformYoupin {
				return nil, fmt.Errorf("平台不支持租赁自动化: %s", acc.Platform)
			}
			if reader == nil {
				return nil, errors.New("no reader")
			}
			return reader, nil
		},
		func(*model.Account) (platform.LeaseWriter, error) {
			if writer == nil {
				return nil, errors.New("no writer")
			}
			return writer, nil
		},
		func() time.Time { return time.UnixMilli(nowMs) },
	)
	return svc, o
}

func TestRunLeaseOnce_ManagedExecutes(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	// 发送前复查：Inspect 现价 = before；回查：现价 = desired
	reader.inspectStates = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 100, SourceComplete: true},
	}
	writer := &svcWriter{receipt: platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies[0].Mode = model.LeaseModeManaged
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}

	preview, err := svc.RunLeaseOnce(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	if writer.calls != 1 {
		t.Fatalf("expected 1 writer submission, got %d", writer.calls)
	}
	if len(preview.Actions) != 1 || preview.Actions[0].Status != "confirmed" {
		t.Fatalf("expected confirmed action in preview, got %+v", preview.Actions)
	}
	targets, err := o.FindLeaseTargetsByAccount(acc.ID)
	if err != nil || len(targets) == 0 || targets[0].LastConfirmedPrice != 100 || targets[0].LastPriceChangeAt != nowMs {
		t.Fatalf("lost price memory: %+v, %v", targets, err)
	}
}

func TestRunLeaseOnce_PreviewModeNoWrites(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	writer := &svcWriter{}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc) // preview mode
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}

	preview, err := svc.RunLeaseOnce(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	if writer.calls != 0 {
		t.Fatalf("preview mode must not write, got %d", writer.calls)
	}
	if len(preview.Actions) != 1 || preview.Actions[0].Status != "preview" {
		t.Fatalf("expected preview action row, got %+v", preview.Actions)
	}
}

func TestRunLeaseOnce_ReconcileFirst(t *testing.T) {
	// 存在 unknown 动作：先回查（确认 → confirmed），再执行新计划
	snap := baseSnap()
	reader := &mockReader{snap: snap}
	reader.inspectStates = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-old", ShortDailyRent: 90, SourceComplete: true},
	}
	writer := &svcWriter{}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies[0].Mode = model.LeaseModeManaged
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	_ = o.CreateLeaseAction(&model.LeaseAction{
		ActionID: "old", RunID: "r0", AccountID: acc.ID,
		ResourceKey: "c-old", Operation: "reprice", Status: "unknown",
		BeforeJSON: `{"short":100}`, DesiredJSON: `{"short":90}`,
	})

	if _, err := svc.RunLeaseOnce(context.Background(), acc.ID); err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 1 || actions[0].Status != "confirmed" {
		t.Fatalf("expected old action reconciled to confirmed, got %+v", actions)
	}
}

func TestSetLeasePaused_ExpiresPendingActions(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	_ = o.UpsertLeaseTarget(&model.LeaseTarget{AccountID: acc.ID, Kind: "listing", ExternalID: "c-1"})
	_ = o.CreateLeaseAction(&model.LeaseAction{
		ActionID: "p1", RunID: "r0", AccountID: acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "pending",
	})

	if err := svc.SetLeasePaused(acc.ID, "c-1", "用户手动暂停", true); err != nil {
		t.Fatalf("pause: %v", err)
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 1 || targets[0].PausedReason != "用户手动暂停" {
		t.Fatalf("expected paused target, got %+v", targets)
	}
	actions, _ := o.FindLeaseActionsByAccount(acc.ID, 0)
	if len(actions) != 1 || actions[0].Status != "expired" {
		t.Fatalf("expected pending action expired, got %+v", actions)
	}

	// 恢复
	if err := svc.SetLeasePaused(acc.ID, "c-1", "", false); err != nil {
		t.Fatalf("resume: %v", err)
	}
	targets2, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if targets2[0].PausedReason != "" {
		t.Fatalf("expected cleared pause, got %+v", targets2[0])
	}
	// 未知目标
	if err := svc.SetLeasePaused(acc.ID, "nope", "", false); err == nil {
		t.Fatal("expected error for unknown target")
	}
}

// ---------------------------------------------------------------------------
// C4: all-ops round + cap across ops
// ---------------------------------------------------------------------------

func allOpsReader() *mockReader {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	snap.Inventory = []platform.LeaseInventoryItem{
		{AssetID: "a-9", TemplateID: "tpl-9", ItemName: "蝴蝶刀（★） | 虎牙", Category: "knife", Tradable: true, Leasable: true,
			MarkPrice: 200000},
	}
	snap.LeasedOut = []platform.LeaseOrder{
		{OrderID: "o-1", AssetID: "a-2", TemplateID: "tpl-2", ItemName: "M4A1-S | Guardian", ExpiresAt: nowMs + 20*3600*1000},
	}
	snap.SubletCandidates = []platform.SubletCandidate{
		{OrderID: "o-1", AssetID: "a-2", TemplateID: "tpl-2", ItemName: "M4A1-S | Guardian"},
	}
	reader := &mockReader{
		snap: snap,
		quotes: map[platform.QuoteKey][]platform.Quote{
			{TemplateID: "tpl-1"}: mockQuotesTpl("tpl-1", 90, 98, 100, 102, 105),
			{TemplateID: "tpl-2"}: mockQuotesTpl("tpl-2", 90, 98, 100, 102, 105),
			{TemplateID: "tpl-9"}: mockQuotesTpl("tpl-9", 90, 98, 100, 102, 105),
		},
	}
	// planner 输出顺序：listing → order → asset
	reader.inspectStates = []platform.LiveState{
		// reprice 预检 + 回查
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 100, SourceComplete: true},
		// list 复查：库存有 → 无挂单 → 回查新挂单
		{Found: true, Kind: "asset", AssetID: "a-9", SourceComplete: true, Inventory: validInventory()},
		{Found: false, SourceComplete: true},
		{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-new", SourceComplete: true, Channel: platform.LeaseChannelNormal, ShortDailyRent: 100, LongDailyRent: int64p(98), Deposit: 280000, MaxDays: 30},
	}
	reader.orderSnaps = []platform.LeaseSnapshot{
		{CollectedAt: nowMs, Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true, platform.LeaseSourceSublet: true},
			LeasedOut:        []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-2", ExpiresAt: nowMs + 20*3600*1000}},
			SubletCandidates: []platform.SubletCandidate{{OrderID: "o-1", AssetID: "a-2"}}},
		{CollectedAt: nowMs, Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true, platform.LeaseSourceSublet: true},
			LeasedOut:        []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-2", SubletEnabled: boolp(true), ExpiresAt: nowMs + 20*3600*1000}},
			SubletCandidates: []platform.SubletCandidate{{OrderID: "o-1", AssetID: "a-2"}}},
	}
	return reader
}
func TestRunLeaseOnce_AllOps(t *testing.T) {
	reader := allOpsReader()
	writer := &svcWriter{receipt: platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "x", Status: platform.ReceiptAccepted, NewCommodityID: "c-new"},
	}}}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies[0].Mode = model.LeaseModeManaged
	policies = append(policies,
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true},
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-9", Enabled: true, AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true},
	)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}
	_ = o.UpsertLeaseTarget(&model.LeaseTarget{AccountID: acc.ID, Kind: "asset", ExternalID: "a-9"})

	preview, err := svc.RunLeaseOnce(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	if len(preview.Actions) != 3 {
		t.Fatalf("expected 3 actions, got %+v", preview.Actions)
	}
	for _, a := range preview.Actions {
		if a.Status != "confirmed" {
			t.Fatalf("expected confirmed action, got %+v", a)
		}
	}
	ops := map[string]bool{}
	for _, a := range preview.Actions {
		ops[a.Operation] = true
	}
	if !ops["reprice"] || !ops["list_asset"] || !ops["enable_sublet"] {
		t.Fatalf("expected all three operations, got %v", ops)
	}
	for _, cfg := range []*platform.ListZeroCDConfig{writer.repriceZero, writer.listZero} {
		if cfg == nil || cfg.PricingType != 0 || cfg.PricingMinPercent != 95 {
			t.Fatalf("missing inline config: %+v", cfg)
		}
	}
	// 资产目标转为挂单
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	foundListing := false
	for _, tg := range targets {
		if tg.Kind == "listing" && tg.ExternalID == "c-new" {
			foundListing = true
		}
	}
	if !foundListing {
		t.Fatalf("expected asset target converted, got %+v", targets)
	}
}

func TestRefreshLeaseStateRecordsTrend(t *testing.T) {
	snap := baseSnap()
	snap.LeasedOut = []platform.LeaseOrder{{OrderID: "o-1", ReferencePrice: 100000, DailyRentFen: int64p(120)}}
	reader := &mockReader{snap: snap}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	if err := o.CreateLeasePolicy(&policies[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshLeaseState(context.Background(), acc.ID); err != nil {
		t.Fatalf("RefreshLeaseState: %v", err)
	}
	rows, err := svc.ListLeaseTrend(acc.ID)
	if err != nil || len(rows) != 1 || rows[0].Orders != 1 || rows[0].RentFen != 120 || rows[0].ValueFen != 100000 || rows[0].Permille == nil || *rows[0].Permille != 1.2 {
		t.Fatalf("trend rows: %+v err=%v", rows, err)
	}
}

func TestRefreshLeaseStateRecordsTrendWithMarketValueFallback(t *testing.T) {
	snap := baseSnap()
	snap.LeasedOut = []platform.LeaseOrder{{OrderID: "o-1", MarketHashName: "AK-47 | Redline", DailyRentFen: int64p(120)}}
	reader := &mockReader{snap: snap}
	svc, o, db := mkServiceDB(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	if err := o.CreateLeasePolicy(&policies[0]); err != nil {
		t.Fatal(err)
	}
	seedLeaseMarket(t, db, "AK-47 | Redline", 1000)
	if _, err := svc.RefreshLeaseState(context.Background(), acc.ID); err != nil {
		t.Fatalf("RefreshLeaseState: %v", err)
	}
	rows, err := svc.ListLeaseTrend(acc.ID)
	if err != nil || len(rows) != 1 || rows[0].RentFen != 120 || rows[0].ValueFen != 100000 || rows[0].Permille == nil || *rows[0].Permille != 1.2 {
		t.Fatalf("trend rows: %+v err=%v", rows, err)
	}
}

func TestUrgeLeaseDelivery(t *testing.T) {
	writer := &svcWriter{receipt: platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{{ResourceKey: "o-1", Status: platform.ReceiptAccepted}}}}
	// No reader snapshot should be needed for a manual urge; the platform
	// button check is enforced inside UrgeDelivery.
	svc, o := mkServiceFull(t, nil, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	if err := svc.UrgeLeaseDelivery(context.Background(), acc.ID, " o-1 "); err != nil {
		t.Fatalf("UrgeLeaseDelivery: %v", err)
	}
	if len(writer.urged) != 1 || writer.urged[0] != "o-1" {
		t.Fatalf("expected one urge for o-1, got %v", writer.urged)
	}
	if err := svc.UrgeLeaseDelivery(context.Background(), acc.ID, "   "); err == nil {
		t.Fatal("empty order ID must be rejected")
	}
	writer.receipt = platform.Receipt{Status: platform.ReceiptRejected, Items: []platform.ItemResult{{ResourceKey: "o-1", Status: platform.ReceiptRejected, Reason: "按钮不可用"}}}
	if err := svc.UrgeLeaseDelivery(context.Background(), acc.ID, "o-1"); err == nil {
		t.Fatal("expected platform rejection error")
	}
	writer.receipt = platform.Receipt{Status: platform.ReceiptUnknown, Items: []platform.ItemResult{{ResourceKey: "o-1", Status: platform.ReceiptUnknown}}}
	if err := svc.UrgeLeaseDelivery(context.Background(), acc.ID, "o-1"); err == nil {
		t.Fatal("expected unknown-outcome error")
	}
}

func TestRunLeaseOnce_CapAcrossOps(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
		{CommodityID: "c-2", AssetID: "a-2", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	writer := &svcWriter{receipt: platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "x", Status: platform.ReceiptAccepted},
	}}}
	// 每个 reprice：预检+回查 → 4 个 Inspect
	reader.inspectStates = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 100, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-2", AssetID: "a-2", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-2", AssetID: "a-2", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 100, SourceComplete: true},
	}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies[0].Mode = model.LeaseModeManaged
	policies[0].RoundCap = 1
	policies = append(policies,
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true},
		model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-2", Enabled: true, AuthRepriceSublet: true},
	)
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}

	preview, err := svc.RunLeaseOnce(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	if len(preview.Actions) != 1 {
		t.Fatalf("expected cap 1 across ops, got %+v", preview.Actions)
	}
}

// ---------------------------------------------------------------------------
// Final review fix: manual-override pause survives the round persist
// ---------------------------------------------------------------------------

func TestRunLeaseOnce_ManualOverridePauseSurvives(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{
		{CommodityID: "c-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 106, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30},
	}
	reader := &mockReader{snap: snap, quotes: map[platform.QuoteKey][]platform.Quote{
		{TemplateID: "tpl-1"}: mockQuotes(90, 98, 100, 102, 105),
	}}
	// 预检通过 → 提交受理 → 立即回查发现第三方价格 88（既非 before 也非 desired）
	reader.inspectStates = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", AssetID: "a-1", Channel: platform.LeaseChannelZeroCD, LongDailyRent: int64p(98), Deposit: 10000, MaxDays: 30, ShortDailyRent: 88, SourceComplete: true},
	}
	writer := &svcWriter{receipt: platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}}
	svc, o := mkServiceFull(t, reader, writer)
	acc := mkAccount(o, platform.PlatformYoupin)
	policies := svcPolicies(acc)
	policies[0].Mode = model.LeaseModeManaged
	policies = append(policies, model.LeasePolicy{AccountID: acc.ID, ScopeType: model.LeaseScopeItem, ScopeID: "a-1", Enabled: true, AuthRepriceSublet: true})
	for i := range policies {
		_ = o.CreateLeasePolicy(&policies[i])
	}

	if _, err := svc.RunLeaseOnce(context.Background(), acc.ID); err != nil {
		t.Fatalf("RunLeaseOnce: %v", err)
	}
	targets, _ := o.FindLeaseTargetsByAccount(acc.ID)
	if len(targets) != 1 || targets[0].PausedReason == "" {
		t.Fatalf("manual-override pause must survive the round persist, got %+v", targets)
	}
}

func TestSettingsReplaceScopesAndInherit(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.CycleMinutes = 30
	p.AuthEnableSublet = true
	if err := svc.SaveLeaseSettings(p, []string{"knife", "gloves"}, nil, []string{"a-2"}, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.ListLeasePolicies(acc.ID)
	if err != nil || len(rows) != 4 {
		t.Fatalf("settings: %+v %v", rows, err)
	}
	p = *accountPolicyOf(rows)
	if !p.AuthEnableSublet {
		t.Fatal("sublet auth must survive save; it is client-controlled")
	}
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-1", "tpl-1", "蝴蝶刀（★） | 虎牙", true)}
	res, err := newPlanner().Plan(snap, nil, rows, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	if err != nil || res.Entries[0].Action != "list_asset" {
		t.Fatalf("scope did not inherit: %+v %v", res, err)
	}
	if err := svc.SaveLeaseSettings(p, []string{"gloves"}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err == nil {
		t.Fatal("stale settings accepted")
	}
	rows, err = svc.ListLeasePolicies(acc.ID)
	if err != nil || len(rows) != 2 || rows[1].ScopeID != "gloves" {
		t.Fatalf("stale or removed scopes: %+v %v", rows, err)
	}
}

type unverifiedReader struct{ *mockReader }

func (*unverifiedReader) LeaseWritesVerified() bool { return false }

func TestUnverifiedManagedAccountSyncOnly(t *testing.T) {
	snap := baseSnap()
	snap.Listings = []platform.LeaseListing{listing("c1", "a1", "tpl-1", "item", platform.LeaseChannelNormal, 106, int64p(98))}
	r := &unverifiedReader{&mockReader{snap: snap}}
	w := &svcWriter{}
	svc, o := mkServiceFull(t, r, w)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.Mode = model.LeaseModeManaged
	p.CycleMinutes = 30
	if err := svc.SaveLeaseSettings(p, nil, []string{"a1"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err := svc.RunLeaseOnce(context.Background(), acc.ID)
	if err != nil || len(got.Warnings) == 0 || len(got.Entries) != 1 || r.quoteCalls != 0 || w.calls != 0 {
		t.Fatalf("unsafe managed round: %+v %v", got, err)
	}
}

func TestLeaseIncomeAllAccounts(t *testing.T) {
	svc, o := mkService(t, nil)
	a, b := mkAccount(o, "youpin"), mkAccount(o, "eco")
	for _, row := range []model.BillRecord{
		{AccountID: a.ID, TypeID: 3, AddTime: nowMs, ThisMoney: 500},
		{AccountID: b.ID, TypeID: 4, AddTime: nowMs, ThisMoney: 300},
		{AccountID: b.ID, TypeID: 5, AddTime: nowMs + 86400000, ThisMoney: -60},
		{AccountID: 999, TypeID: 3, AddTime: nowMs, ThisMoney: 500},
	} {
		if err := o.CreateBill(&row); err != nil {
			t.Fatal(err)
		}
	}
	income, err := svc.GetLeaseIncome(0, 0, nowMs+86400001)
	if err != nil || income.NetFen != 740 || len(income.Bills) != 3 || len(income.Days) != 2 || income.Days[1].NetFen != -60 {
		t.Fatalf("combined: %+v %v", income, err)
	}
}

func TestSettingsPersistRatioAndPatterns(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.CycleMinutes = 30
	p.MinRentBP = 10
	p.ExcludeNames = "二西莫夫"
	p.IncludeNames = "蝴蝶刀*"
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.ListLeasePolicies(acc.ID)
	if err != nil || len(rows) != 1 || rows[0].MinRentBP != 10 || rows[0].ExcludeNames != p.ExcludeNames || rows[0].IncludeNames != p.IncludeNames {
		t.Fatalf("failed insert: %+v %v", rows, err)
	}
	p = rows[0]
	p.MinRentBP = 0
	p.ExcludeNames = ""
	p.IncludeNames = ""
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	rows, err = svc.ListLeasePolicies(acc.ID)
	if err != nil || len(rows) != 1 || rows[0].MinRentBP != 0 || rows[0].ExcludeNames != "" || rows[0].IncludeNames != "" {
		t.Fatalf("failed reset: %+v %v", rows, err)
	}
}

type simulationReader struct{ *mockReader }

func (*simulationReader) LeaseWritesVerified() bool { return false }
func (*simulationReader) RepricePrecheckChannel(_ context.Context, _ string, channel platform.LeaseChannel) (*platform.RepriceTerms, error) {
	if channel != platform.LeaseChannelZeroCD {
		return nil, errors.New("expected zero_cd precheck")
	}
	return &platform.RepriceTerms{IsCanLease: true, CurrentShortFen: 106, CurrentLongFen: int64p(98), DepositFen: 10000, MaxDays: 30}, nil
}

func TestSimulationChecksAllOperationsWithoutWriter(t *testing.T) {
	reader := &simulationReader{allOpsReader()}
	states := reader.inspectStates
	reader.inspectStates = []platform.LiveState{states[0], states[2], states[3]}
	svc, o := mkServiceFull(t, reader, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.Mode = model.LeaseModeSimulation
	p.CycleMinutes = 30
	save := func() {
		t.Helper()
		if err := svc.SaveLeaseSettings(p, nil, []string{"a-1", "a-9"}, nil, nil); err != nil {
			t.Fatal(err)
		}
		policies, err := svc.ListLeasePolicies(acc.ID)
		if err != nil {
			t.Fatal(err)
		}
		p = *accountPolicyOf(policies)
	}
	save()
	ctx := context.Background()
	result, err := svc.SimulateLeaseOnce(ctx, acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != 3 || reader.inspectIdx != 3 || reader.orderIdx != 1 || reader.quoteCalls != 3 {
		t.Fatalf("expected 3 checks and 3 quotes, got %+v, quotes %d", result.Entries, reader.quoteCalls)
	}
	history, err := svc.ListLeaseActions(acc.ID, 100)
	if err != nil || len(history) != 3 {
		t.Fatalf("history: %v %+v", err, history)
	}
	for _, a := range history {
		if a.Status != "simulated" || a.ConfirmedAt != 0 {
			t.Fatalf("unexpected history %+v", a)
		}
	}
	for _, target := range result.Targets {
		if target.LastConfirmedPrice != 0 || target.AutoListed {
			t.Fatalf("fake confirmation %+v", target)
		}
	}
	p.RoundCap = 1
	save()
	reader.inspectStates = append(reader.inspectStates, platform.LiveState{})
	result, err = svc.SimulateLeaseOnce(ctx, acc.ID)
	if err != nil || len(result.Actions) != 1 || result.Actions[0].Status != "simulation_blocked" || reader.orderIdx != 1 {
		t.Fatalf("cap or failed check: %v %+v", err, result)
	}
	p.Mode = model.LeaseModePreview
	save()
	if _, err := svc.SimulateLeaseOnce(ctx, acc.ID); err == nil {
		t.Fatal("simulation after mode change")
	}
}

func TestSimulationRechecksOrdersOncePerRound(t *testing.T) {
	r := allOpsReader()
	r.snap.Inventory = nil
	r.snap.Listings = nil
	second := r.snap.LeasedOut[0]
	second.OrderID, second.AssetID = "o-2", "a-3"
	r.snap.LeasedOut = append(r.snap.LeasedOut, second)
	r.snap.SubletCandidates = append(r.snap.SubletCandidates, platform.SubletCandidate{OrderID: "o-2", AssetID: "a-3", TemplateID: second.TemplateID})
	r.orderSnaps = []platform.LeaseSnapshot{r.snap, r.snap, r.snap, r.snap}
	svc, o := mkServiceFull(t, r, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.Mode = model.LeaseModeSimulation
	p.CycleMinutes = 30
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 2; round++ {
		result, err := svc.SimulateLeaseOnce(t.Context(), acc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if r.orderIdx != round || len(result.Actions) != 2 || result.Actions[0].Status != "simulated" || result.Actions[1].Status != "simulated" {
			t.Fatalf("round %d, checks %d, actions %+v", round, r.orderIdx, result.Actions)
		}
	}
}

func TestDepositOverrideSettings(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.CycleMinutes = 30
	p.DepositMinBP, p.DepositMaxBP = 11000, 17500
	p.DepositOverrides = []model.LeaseDepositOverride{{AssetID: "10000000003", MinBP: 14000, MaxBP: 15000, PositionBP: 10000}}
	for i := 0; i < 3; i++ {
		if err := svc.SaveLeaseSettings(p, []string{"knife"}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		rows, err := svc.ListLeasePolicies(acc.ID)
		if err != nil || len(rows) != 2 {
			t.Fatalf("unexpected scopes %v %v", rows, err)
		}
		saved := accountPolicyOf(rows)
		if saved.DepositMinBP != p.DepositMinBP || saved.DepositMaxBP != p.DepositMaxBP || len(saved.DepositOverrides) != len(p.DepositOverrides) || len(p.DepositOverrides) > 0 && saved.DepositOverrides[0] != p.DepositOverrides[0] {
			t.Fatalf("failed roundtrip %+v", saved)
		}
		p = *saved
		if i == 0 {
			p.DepositMinBP = 10000
			p.DepositOverrides[0].PositionBP = 0
		} else {
			p.DepositOverrides = nil
		}
	}
	p.DepositMaxBP = 9000
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err == nil {
		t.Fatal("inverted bounds accepted")
	}
}

// ---------------------------------------------------------------------------
// 按模板定价覆盖（免费租等平台限价品类）
// ---------------------------------------------------------------------------

func TestSaveLeaseSettings_TemplatePricingRows(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := model.LeasePolicy{
		AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, Mode: model.LeaseModePreview, LongEnabled: true,
		CycleMinutes: 30, Timezone: "Asia/Shanghai", RoundCap: 1,
	}
	templates := []model.LeasePolicy{
		{ScopeType: model.LeaseScopeTemplate, ScopeID: "tpl-free", PricingMode: model.LeasePricingLowestMinusOne, MaxDailyRentFen: 71},
	}
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, templates); err != nil {
		t.Fatalf("save: %v", err)
	}
	policies, _ := svc.ListLeasePolicies(acc.ID)
	found := false
	for _, r := range policies {
		if r.ScopeType == model.LeaseScopeTemplate && r.ScopeID == "tpl-free" {
			found = true
			if r.PricingMode != model.LeasePricingLowestMinusOne || r.MaxDailyRentFen != 71 {
				t.Fatalf("template pricing not persisted: %+v", r)
			}
		}
	}
	if !found {
		t.Fatalf("template row missing: %+v", policies)
	}
	// 再次保存（不带模板）→ 模板行随集合重建被清空；账号行按 ID+revision 更新
	loaded, _ := svc.ListLeasePolicies(acc.ID)
	var accRow model.LeasePolicy
	for _, r := range loaded {
		if r.ScopeType == model.LeaseScopeAccount {
			accRow = r
		}
	}
	if err := svc.SaveLeaseSettings(accRow, nil, nil, nil, nil); err != nil {
		t.Fatalf("save2: %v", err)
	}
	policies2, _ := svc.ListLeasePolicies(acc.ID)
	for _, r := range policies2 {
		if r.ScopeType == model.LeaseScopeTemplate && r.ScopeID == "tpl-free" {
			t.Fatalf("template row must be replaced with the settings set, got %+v", r)
		}
	}
	// 非法模板行被拒绝
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, []model.LeasePolicy{
		{ScopeType: model.LeaseScopeTemplate, ScopeID: "", PricingMode: model.LeasePricingLowestMinusOne},
	}); err == nil {
		t.Fatal("expected error for template row without id")
	}
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, []model.LeasePolicy{
		{ScopeType: model.LeaseScopeTemplate, ScopeID: "t", PricingMode: "bogus"},
	}); err == nil {
		t.Fatal("expected error for bogus pricing mode")
	}
}

func TestSaveLeaseSettings_UrgeIntervalValidation(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	base := svcPolicies(acc)[0]
	base.CycleMinutes = 30
	base.Timezone = "Asia/Shanghai"
	base.UrgeIntervalMinutes = 0
	if err := svc.SaveLeaseSettings(base, nil, nil, nil, nil); err != nil {
		t.Fatalf("default urge interval save: %v", err)
	}
	rows, _ := svc.ListLeasePolicies(acc.ID)
	if len(rows) != 1 || rows[0].UrgeIntervalMinutes != 60 {
		t.Fatalf("expected default urge interval 60, got %+v", rows)
	}
	for _, bad := range []int64{1, 30} {
		p := rows[0]
		p.UrgeIntervalMinutes = bad
		if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err == nil {
			t.Fatalf("urge interval %d must be rejected", bad)
		}
	}
	p := rows[0]
	p.UrgeIntervalMinutes = 31
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err != nil {
		t.Fatalf("urge interval 31 should be accepted: %v", err)
	}
	rows, _ = svc.ListLeasePolicies(acc.ID)
	if len(rows) != 1 || rows[0].UrgeIntervalMinutes != 31 {
		t.Fatalf("urge interval not persisted: %+v", rows)
	}
}

func TestSaveLeaseSettings_LongLeaseDaysValidation(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	base := func() model.LeasePolicy {
		return model.LeasePolicy{
			AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
			Enabled: true, Mode: model.LeaseModePreview, LongEnabled: true,
			CycleMinutes: 30, Timezone: "Asia/Shanghai", RoundCap: 1,
		}
	}
	// 0 → 默认 60
	p := base()
	if err := svc.SaveLeaseSettings(p, nil, nil, nil, nil); err != nil {
		t.Fatalf("default save: %v", err)
	}
	policies, _ := svc.ListLeasePolicies(acc.ID)
	if policies[0].LongLeaseDays != 60 {
		t.Fatalf("expected default 60, got %d", policies[0].LongLeaseDays)
	}
	// 边界 22/100 合法，21/101 拒绝（每次用最新行避免版本冲突）
	reload := func() model.LeasePolicy {
		rows, _ := svc.ListLeasePolicies(acc.ID)
		for _, r := range rows {
			if r.ScopeType == model.LeaseScopeAccount {
				return r
			}
		}
		t.Fatal("account row missing")
		return model.LeasePolicy{}
	}
	for _, days := range []int64{22, 100} {
		accRow := reload()
		accRow.LongLeaseDays = days
		if err := svc.SaveLeaseSettings(accRow, nil, nil, nil, nil); err != nil {
			t.Fatalf("days %d should be valid: %v", days, err)
		}
	}
	for _, days := range []int64{21, 101} {
		accRow := reload()
		accRow.LongLeaseDays = days
		if err := svc.SaveLeaseSettings(accRow, nil, nil, nil, nil); err == nil {
			t.Fatalf("days %d should be rejected", days)
		}
	}
}

func TestPreviewActions_RecordItemName(t *testing.T) {
	entries := []PlanEntry{
		{Action: "reprice", ExternalID: "c-1", ItemName: "AWP | 二西莫夫 (久经沙场)"},
		{Action: "list_asset", ExternalID: "a-1", ItemName: "AK-47 (战痕累累)"},
		{Action: "keep", ExternalID: "c-2", ItemName: "skip-me"},
	}
	actions := previewActions(1, 2, entries)
	if len(actions) != 2 {
		t.Fatalf("expected 2 preview actions, got %+v", actions)
	}
	if actions[0].ItemName != "AWP | 二西莫夫 (久经沙场)" || actions[1].ItemName != "AK-47 (战痕累累)" {
		t.Fatalf("item names not recorded: %+v", actions)
	}
}

func TestManagedPolicyKeepsSubletRepriceAuth(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.Mode = model.LeaseModeManaged
	p.Enabled = true
	p.AuthListNormal = true
	p.CycleMinutes = 30
	p.AuthRepriceSublet = true
	if err := svc.SaveLeasePolicy(p); err != nil {
		t.Fatalf("SaveLeasePolicy: %v", err)
	}
	rows, err := svc.ListLeasePolicies(acc.ID)
	if err != nil || len(rows) != 1 || !rows[0].AuthRepriceSublet {
		t.Fatalf("managed sublet reprice auth must survive save: %+v %v", rows, err)
	}
	if err := svc.SaveLeaseSettings(rows[0], nil, nil, nil, nil); err != nil {
		t.Fatalf("SaveLeaseSettings: %v", err)
	}
	rows, _ = svc.ListLeasePolicies(acc.ID)
	if len(rows) != 1 || !rows[0].AuthRepriceSublet {
		t.Fatalf("managed sublet reprice auth must survive settings save: %+v", rows)
	}
}

func TestRentRatioOverridePersistence(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	p := svcPolicies(acc)[0]
	p.CycleMinutes = 30
	if err := svc.SaveLeaseSettings(p, nil, []string{"a"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	read := func() model.LeasePolicy {
		rows, err := svc.ListLeasePolicies(acc.ID)
		if err != nil || len(rows) != 2 || accountPolicyOf(rows) == nil {
			t.Fatalf("scopes: %+v %v", rows, err)
		}
		return *accountPolicyOf(rows)
	}
	p = read()
	if p.MaxChangeBP != 1500 {
		t.Fatal("default max cut")
	}
	p.MaxChangeBP = 500
	p.RentRatioOverrides = map[string]int64{"a": 5}
	if err := svc.SaveLeasePolicy(p); err != nil {
		t.Fatal(err)
	}
	p = read()
	if p.MaxChangeBP != 500 || p.RentRatioOverrides["a"] != 5 {
		t.Fatalf("saved: %+v", p)
	}
	p.RentRatioOverrides["a"] = 0
	if err := svc.SaveLeasePolicy(p); err == nil {
		t.Fatal("accepted zero override")
	}
	delete(p.RentRatioOverrides, "a")
	p.MaxChangeBP = 5100
	if err := svc.SaveLeasePolicy(p); err == nil {
		t.Fatal("accepted cut above 50%")
	}
	p.MaxChangeBP = 5000
	if err := svc.SaveLeasePolicy(p); err != nil {
		t.Fatal(err)
	}
	if len(read().RentRatioOverrides) != 0 {
		t.Fatal("override not cleared")
	}
}

func TestManualDelistingKeepsOldListingGone(t *testing.T) {
	svc, o := mkService(t, nil)
	acc := mkAccount(o, platform.PlatformYoupin)
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a", "tpl", "爪子刀（★） | 自动化", true)}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a")}
	policies[0].AccountID = acc.ID
	first, err := newPlanner().Plan(snap, []model.LeaseTarget{{Kind: "listing", ExternalID: "c", AssetID: "a", AccountID: acc.ID}}, policies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = o.SaveLeaseRound(first.Targets, nil); err != nil {
		t.Fatal(err)
	}
	for _, paused := range []bool{true, false} {
		if err = svc.SetLeasePaused(acc.ID, "a", "已主动下架", paused); err != nil {
			t.Fatal(err)
		}
		prev, err := o.FindLeaseTargetsByAccount(acc.ID)
		if err != nil {
			t.Fatal(err)
		}
		result, err := newPlanner().Plan(snap, prev, policies, nil)
		if err != nil || len(result.Entries) != 1 {
			t.Fatalf("plan: %+v %v", result, err)
		}
		e := result.Entries[0]
		if e.DeliveryState == "check" || (paused && (e.Action != "none" || e.PausedReason != "已主动下架")) || (!paused && e.PausedReason != "") {
			t.Fatalf("paused=%v entry=%+v", paused, e)
		}
	}
}

func TestPreviewPersonalTodosAreDisplayOnly(t *testing.T) {
	snap := baseSnap()
	snap.OrderTodos = []platform.OrderTodo{{OrderNo: "t-1", ItemName: "M9", Message: "待您发送报价"}}
	svc, o := mkService(t, &mockReader{snap: snap})
	acc := mkAccount(o, platform.PlatformYoupin)
	if err := o.CreateLeasePolicy(&svcPolicies(acc)[0]); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewLeasePlan(t.Context(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Actions) != 0 || len(preview.Targets) != 0 || len(preview.Entries) != 1 {
		t.Fatalf("unexpected preview %+v", preview)
	}
	e := preview.Entries[0]
	if e.Kind != "todo" || e.ExternalID != "t-1" || e.Action != "none" || e.Reason != "待您发送报价" {
		t.Fatalf("unexpected reminder %+v", e)
	}
}
