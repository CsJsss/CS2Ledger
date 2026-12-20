package leaseauto

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// fakeWriter records submitted receipts.
type fakeWriter struct {
	receipt    platform.Receipt
	err        error
	calls      int
	lastReq    platform.RepriceRequest
	lastList   platform.ListRequest
	lastSublet platform.SubletRequest
	lastUrge   platform.UrgeDeliveryRequest
}

func (f *fakeWriter) Reprice(ctx context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	f.calls++
	f.lastReq = req
	return f.receipt, f.err
}

func (f *fakeWriter) ListAsset(ctx context.Context, req platform.ListRequest) (platform.Receipt, error) {
	f.calls++
	f.lastList = req
	return f.receipt, f.err
}

func (f *fakeWriter) EnableSublet(ctx context.Context, req platform.SubletRequest) (platform.Receipt, error) {
	f.calls++
	f.lastSublet = req
	return f.receipt, f.err
}

func (f *fakeWriter) UrgeDelivery(ctx context.Context, req platform.UrgeDeliveryRequest) (platform.Receipt, error) {
	f.calls++
	f.lastUrge = req
	return f.receipt, f.err
}

// fakeReader returns a fixed live state per Inspect call.
type fakeReader struct {
	state      platform.LiveState
	states     []platform.LiveState
	idx        int
	orderSnap  platform.LeaseSnapshot
	orderSnaps []platform.LeaseSnapshot
	orderIdx   int
	zeroSwitch int64
	zeroCoef   int64
}

func (f *fakeReader) Snapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	return platform.LeaseSnapshot{}, nil
}
func (f *fakeReader) OrderSnapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	if f.orderIdx < len(f.orderSnaps) {
		sn := f.orderSnaps[f.orderIdx]
		f.orderIdx++
		return sn, nil
	}
	return f.orderSnap, nil
}
func (f *fakeReader) Quotes(ctx context.Context, key platform.QuoteKey) ([]platform.Quote, error) {
	return nil, nil
}
func (f *fakeReader) Inspect(ctx context.Context, ref platform.TargetRef) (platform.LiveState, error) {
	if f.idx < len(f.states) {
		st := f.states[f.idx]
		f.idx++
		return st, nil
	}
	return f.state, nil
}

func (f *fakeReader) RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error) {
	coef := f.zeroCoef
	if coef == 0 {
		coef = 95
	}
	return &platform.RepriceTerms{ZeroCD: &platform.ZeroCDTerms{Switch: f.zeroSwitch, PricingType: 0, PricingMinPercent: coef, HasPricingType: true, HasMinCoefficient: true}}, nil
}

type execEnv struct {
	t      *testing.T
	orm    orm.ORMInterface
	writer *fakeWriter
	reader *fakeReader
	exec   *Executor
	now    int64
	acc    *model.Account
}

func newExecEnv(t *testing.T) *execEnv {
	t.Helper()
	o, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatalf("orm: %v", err)
	}
	acc := &model.Account{Name: "acc", Platform: platform.PlatformYoupin, Cookie: "x"}
	if err := o.CreateAccount(acc); err != nil {
		t.Fatalf("account: %v", err)
	}
	writer := &fakeWriter{}
	reader := &fakeReader{}
	env := &execEnv{t: t, orm: o, writer: writer, reader: reader, now: time.Now().UnixMilli(), acc: acc}
	env.exec = NewExecutor(nil, o,
		func(*model.Account) (platform.LeaseWriter, error) { return writer, nil },
		func(*model.Account) (platform.LeaseReader, error) { return reader, nil },
		func() time.Time { return time.UnixMilli(env.now) },
	)
	return env
}

func (e *execEnv) advance(d time.Duration) { e.now += d.Milliseconds() }

func managedPolicy(acc *model.Account) *model.LeasePolicy {
	p := &model.LeasePolicy{
		AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, Mode: model.LeaseModeManaged, RoundCap: 5,
		AuthRepriceSublet: true, AuthRepriceNormal: true,
		AuthListNormal: true, AuthEnableSublet: true,
	}
	return p
}

func repriceEntry(commodity string) PlanEntry {
	return PlanEntry{
		Kind: "listing", ExternalID: commodity,
		QuotedAt: time.Now().UnixMilli() - 1000, Action: "reprice", Channel: platform.LeaseChannelZeroCD,
		CurrentShortFen: int64p(106), SuggestedShortFen: int64p(100),
	}
}

func pendingActions(t *testing.T, o orm.ORMInterface, accID uint) []model.LeaseAction {
	t.Helper()
	all, err := o.FindLeaseActionsByAccount(accID, 0)
	if err != nil {
		t.Fatalf("actions: %v", err)
	}
	return all
}

func TestExecute_RepriceFlow(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}
	// 发送前复查：现价 = before；回查：现价 = desired → confirmed
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true},
	}

	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %+v", actions)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed after recon, got %+v", got)
	}
	if e.writer.calls != 1 || e.writer.lastReq.DesiredShortFen != 100 {
		t.Fatalf("expected single submit with desired 100, calls=%d", e.writer.calls)
	}
	// target prices updated
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if len(targets) != 1 || targets[0].LastConfirmedPrice != 100 || targets[0].FirstConfirmedPrice != 100 {
		t.Fatalf("expected confirmed prices on target, got %+v", targets)
	}
}

func TestExecute_RepriceZeroCDMustBeConfirmed(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true},
	}
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})
	entry := repriceEntry("c-1")
	entry.EnableZeroCD = true

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{entry}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if e.writer.lastReq.ZeroCD == nil || e.writer.lastReq.ZeroCD.PricingMinPercent != 95 {
		t.Fatalf("expected inline 0CD config, got %+v", e.writer.lastReq.ZeroCD)
	}
	if len(actions) != 1 || actions[0].Status != "unknown" || actions[0].Reason == "" {
		t.Fatalf("unconfirmed 0CD must stay unknown, got %+v", actions)
	}
}

func TestExecute_RepriceZeroCDCoefficientVerified(t *testing.T) {
	for _, tc := range []struct {
		name       string
		submitted  int64
		platform   int64
		wantStatus string
	}{
		{"preserved 90", 90, 90, "confirmed"},
		{"changed coefficient", 95, 90, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newExecEnv(t)
			e.reader.zeroSwitch = 1
			e.reader.zeroCoef = tc.platform
			e.writer.receipt = platform.Receipt{
				Status: platform.ReceiptAccepted,
				Items:  []platform.ItemResult{{ResourceKey: "c-1", Status: platform.ReceiptAccepted}},
				ZeroCD: &platform.ListZeroCDConfig{PricingType: 0, PricingMinPercent: tc.submitted},
			}
			e.reader.states = []platform.LiveState{
				{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
				{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true},
			}
			pol := managedPolicy(e.acc)
			_ = e.orm.CreateLeasePolicy(pol)
			_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})
			entry := repriceEntry("c-1")
			entry.EnableZeroCD = true

			actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1", []PlanEntry{entry}, []model.LeasePolicy{*pol}, 5)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(actions) != 1 || actions[0].Status != tc.wantStatus {
				t.Fatalf("want %s, got %+v", tc.wantStatus, actions)
			}
			if !strings.Contains(actions[0].DesiredJSON, `"zeroCDMinCoefficient":`+strconv.FormatInt(tc.submitted, 10)) {
				t.Fatalf("desired JSON must persist submitted coefficient: %s", actions[0].DesiredJSON)
			}
		})
	}
}

func TestExecute_RepriceCustomZeroCDPaused(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{
		Status: platform.ReceiptRejected,
		Items: []platform.ItemResult{{
			ResourceKey: "c-1", Status: platform.ReceiptRejected, Reason: platform.ZeroCDCustomPricingReason,
		}},
	}
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
	}
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})
	entry := repriceEntry("c-1")
	entry.EnableZeroCD = true

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1", []PlanEntry{entry}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 || actions[0].Status != "rejected" || actions[0].Reason != platform.ZeroCDCustomPricingReason {
		t.Fatalf("custom 0CD listing must be skipped, got %+v", actions)
	}
	targets, err := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if err != nil {
		t.Fatalf("targets: %v", err)
	}
	found := false
	for _, tgt := range targets {
		if tgt.Kind == "listing" && tgt.ExternalID == "c-1" {
			found = true
			if tgt.PausedReason != platform.ZeroCDCustomPricingReason {
				t.Fatalf("custom 0CD target must be paused automatically, got %q", tgt.PausedReason)
			}
		}
	}
	if !found {
		t.Fatal("listing target missing")
	}
}

func TestExecute_UrgeDelivery(t *testing.T) {
	e := newExecEnv(t)
	e.reader.orderSnap = platform.LeaseSnapshot{
		Complete:  map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true},
		LeasedOut: []platform.LeaseOrder{{OrderID: "o-1", SubletPendingDelivery: true}},
	}
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{{ResourceKey: "o-1", Status: platform.ReceiptAccepted}}}
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "order", ExternalID: "o-1"})
	entry := PlanEntry{Kind: "order", ExternalID: "o-1", Action: "urge_delivery", DeliveryState: "sublet_pending"}

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1", []PlanEntry{entry}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 || actions[0].Status != "confirmed" || actions[0].Operation != "urge_delivery" || e.writer.calls != 1 || e.writer.lastUrge.OrderID != "o-1" {
		t.Fatalf("unexpected urge action: actions=%+v calls=%d req=%+v", actions, e.writer.calls, e.writer.lastUrge)
	}
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if len(targets) != 1 || targets[0].LastUrgeAt != e.now {
		t.Fatalf("last urge time not recorded: %+v", targets)
	}
}

func TestExecute_CapLimits(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "x", Status: platform.ReceiptAccepted},
	}}
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", ShortDailyRent: 106, SourceComplete: true},
		{Found: false, SourceComplete: true},
		{Found: true, Kind: "listing", ShortDailyRent: 106, SourceComplete: true},
		{Found: false, SourceComplete: true},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))

	entries := []PlanEntry{
		repriceEntry("c-1"),
		repriceEntry("c-2"),
		repriceEntry("c-3"),
	}
	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1", entries, []model.LeasePolicy{*managedPolicy(e.acc)}, 2)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 2 {
		t.Fatalf("expected cap 2 actions, got %d", len(actions))
	}
	if e.writer.calls != 2 {
		t.Fatalf("expected 2 submissions, got %d", e.writer.calls)
	}
}

func TestExecute_DuplicateClaimBlocked(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	// 已有在途动作 → 本轮跳过
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "in-flight", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "unknown",
	})

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 0 {
		t.Fatalf("expected skip on in-flight action, got %+v", actions)
	}
	if e.writer.calls != 0 {
		t.Fatalf("expected no submissions, got %d", e.writer.calls)
	}
}

func TestExecute_TermsChangedDiscards(t *testing.T) {
	e := newExecEnv(t)
	// 发送前复查：现价 ≠ before → 废弃
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 999, SourceComplete: true}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "expired" {
		t.Fatalf("expected expired, got %+v", got)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 recorded action row, got %d", len(actions))
	}
	if e.writer.calls != 0 {
		t.Fatal("must not submit when state changed")
	}
}

func TestExecute_RejectedRecordsReason(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptRejected, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptRejected, Reason: "平台拒绝：价格无效"},
	}}
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))

	_, _ = e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "rejected" || got[0].Reason == "" {
		t.Fatalf("expected rejected with reason, got %+v", got)
	}
}

func TestExecute_NetworkErrorUnknown(t *testing.T) {
	e := newExecEnv(t)
	e.writer.err = errors.New("connection reset")
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))

	_, _ = e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "unknown" {
		t.Fatalf("expected unknown with lock kept, got %+v", got)
	}
}

func TestReconcile_CrashAfterSend(t *testing.T) {
	e := newExecEnv(t)
	// 重启后：sending 行存在，回读现价 == desired → confirmed，不二次提交
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "crash", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "sending",
		BeforeJSON: `{"short":106}`, DesiredJSON: `{"short":100}`,
	})
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true}
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})

	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("ReconcilePending: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed, got %+v", got)
	}
	if e.writer.calls != 0 {
		t.Fatalf("must not resubmit after crash, got %d", e.writer.calls)
	}
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if len(targets) != 1 || targets[0].LastConfirmedPrice != 100 {
		t.Fatalf("expected target updated, got %+v", targets)
	}
}

func TestReconcile_ManualOverridePauses(t *testing.T) {
	e := newExecEnv(t)
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "ovr", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "unknown",
		BeforeJSON: `{"short":106}`, DesiredJSON: `{"short":100}`,
	})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})
	// 人工改成了 88：既非 before 也非 desired
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 88, SourceComplete: true}

	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("ReconcilePending: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "rejected" || got[0].Reason == "" {
		t.Fatalf("expected rejected with reason, got %+v", got)
	}
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if len(targets) != 1 || targets[0].PausedReason == "" {
		t.Fatalf("expected target paused on manual override, got %+v", targets)
	}
}

func TestReconcile_BackoffSchedule(t *testing.T) {
	e := newExecEnv(t)
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "bk", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "unknown",
		BeforeJSON: `{"short":106}`, DesiredJSON: `{"short":100}`,
	})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})
	// 回读仍为 before → 保持 unknown，按 1/5/15 分钟退避
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true}

	// 第 1 分钟前：不查（跳过）
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Attempts != 1 {
		t.Fatalf("expected first recheck counted, got %+v", got[0])
	}

	// 第二次立即调用：冷却中跳过
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got = pendingActions(t, e.orm, e.acc.ID)
	if got[0].Attempts != 1 {
		t.Fatalf("expected cooldown skip, got %+v", got[0])
	}

	// 1 分钟后：第二次回查
	e.advance(time.Minute + time.Second)
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got = pendingActions(t, e.orm, e.acc.ID)
	if got[0].Attempts != 2 {
		t.Fatalf("expected second recheck, got %+v", got[0])
	}

	// 5 分钟后：第三次
	e.advance(5*time.Minute + time.Second)
	_ = e.exec.ReconcilePending(context.Background(), e.acc.ID)
	got = pendingActions(t, e.orm, e.acc.ID)
	if got[0].Attempts != 3 {
		t.Fatalf("expected third recheck, got %+v", got[0])
	}

	// 15 分钟后：第四次 → 转人工，保持锁定
	e.advance(15*time.Minute + time.Second)
	_ = e.exec.ReconcilePending(context.Background(), e.acc.ID)
	got = pendingActions(t, e.orm, e.acc.ID)
	if got[0].Attempts != 4 || got[0].Status != "unknown" || got[0].Reason == "" {
		t.Fatalf("expected manual review after 3 rechecks, got %+v", got[0])
	}
	// 不再自动回查、不再提交
	if e.writer.calls != 0 {
		t.Fatalf("expected no submissions, got %d", e.writer.calls)
	}
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got2 := pendingActions(t, e.orm, e.acc.ID)
	if got2[0].Attempts != 4 {
		t.Fatalf("manual review must stop rechecks, got %+v", got2[0])
	}
}

func TestExecute_PreviewModeNoWrites(t *testing.T) {
	e := newExecEnv(t)
	pol := managedPolicy(e.acc)
	pol.Mode = model.LeaseModePreview
	_ = e.orm.CreateLeasePolicy(pol)

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{repriceEntry("c-1")},
		[]model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 0 || e.writer.calls != 0 {
		t.Fatalf("preview mode must not write: %+v calls=%d", actions, e.writer.calls)
	}
}

// ---------------------------------------------------------------------------
// C2: listing path
// ---------------------------------------------------------------------------

func listEntry() PlanEntry {
	return PlanEntry{
		Kind: "asset", ExternalID: "a-9", QuotedAt: time.Now().UnixMilli() - 1000, ReferenceFen: 200000, DepositRange: &platform.DepositRange{MinFen: 240000, MaxFen: 320000, StepFen: 1, OriginFen: 240000}, TemplateID: "tpl-9",
		Action:            "list_asset",
		SuggestedShortFen: int64p(100), SuggestedLongFen: int64p(80),
		DepositFen: int64p(280000), MaxDays: int64p(30), CompensationType: int64p(0),
	}
}

func TestExecute_ListFlow(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "a-9", Status: platform.ReceiptAccepted, NewCommodityID: "c-new"},
	}}
	// 复查：库存有资产 → 无既有挂单 → 回查出现新商品
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "asset", AssetID: "a-9", SourceComplete: true, Inventory: validInventory()},
		{Found: false, SourceComplete: true},
		{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-new", SourceComplete: true, Channel: platform.LeaseChannelNormal, ShortDailyRent: 100, LongDailyRent: int64p(80), Deposit: 280000, MaxDays: 30},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "asset", ExternalID: "a-9"})

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{listEntry()}, []model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %+v", actions)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed, got %+v", got)
	}
	if e.writer.lastList.AssetID != "a-9" || e.writer.lastList.ShortFen != 100 || e.writer.lastList.DepositFen != 280000 {
		t.Fatalf("unexpected list request: %+v", e.writer.lastList)
	}
	// 目标转为 listing
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if len(targets) != 1 || targets[0].Kind != "listing" || targets[0].ExternalID != "c-new" {
		t.Fatalf("expected target converted to listing c-new, got %+v", targets)
	}
}

func TestExecute_ListAcceptedThenRestart(t *testing.T) {
	e := newExecEnv(t)
	// 崩溃恢复：sending 行存在，回读挂单已出现 → confirmed，绝不二次上架
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "crash-list", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "a-9", Operation: "list_asset", Status: "sending",
		BeforeJSON: `{"asset":"a-9"}`, DesiredJSON: `{"short":100}`,
	})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "asset", ExternalID: "a-9"})
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-9", SourceComplete: true, ShortDailyRent: 100, Channel: platform.LeaseChannelNormal}

	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed from crash recovery, got %+v", got)
	}
	if e.writer.calls != 0 {
		t.Fatal("must not resubmit listing after crash")
	}
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	if targets[0].ExternalID != "c-9" {
		t.Fatalf("expected target converted, got %+v", targets)
	}
}

func TestExecute_ListConfirmWithPlannerListingTarget(t *testing.T) {
	e := newExecEnv(t)
	// 上架受理后、回查确认前，Planner 已按新商品 ID 写入 listing 目标；
	// 确认时不得再按主键把旧 asset 目标改成同一 (account, listing, commodity) 键。
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "list-with-planner-target", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "a-9", Operation: "list_asset", Status: "accepted",
		BeforeJSON: `{"asset":"a-9"}`, DesiredJSON: `{"short":100}`,
		ReceiptCommodityID: "c-9",
	})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "asset", ExternalID: "a-9", AssetID: "a-9"})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-9", AssetID: "a-9", CommodityID: "c-9", Channel: "lease"})
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-9", SourceComplete: true, ShortDailyRent: 100, Channel: platform.LeaseChannelNormal}

	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed, got %+v", got)
	}
	targets, _ := e.orm.FindLeaseTargetsByAccount(e.acc.ID)
	var listing *model.LeaseTarget
	for i := range targets {
		if targets[i].Kind == "listing" && targets[i].ExternalID == "c-9" {
			listing = &targets[i]
		}
	}
	if listing == nil || !listing.AutoListed || listing.AssetID != "a-9" {
		t.Fatalf("expected existing listing target marked auto-listed, got %+v", targets)
	}
}

func TestExecute_ListConfirmNoMatch(t *testing.T) {
	e := newExecEnv(t)
	// 回查：挂单出现但商品 ID 与受理回执不一致 → unknown 转人工
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "mismatch", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "a-9", Operation: "list_asset", Status: "accepted",
		BeforeJSON: `{"asset":"a-9"}`, DesiredJSON: `{"short":100}`,
		ReceiptCommodityID: "c-expected",
	})
	e.reader.state = platform.LiveState{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-other", SourceComplete: true, ShortDailyRent: 100, Channel: platform.LeaseChannelNormal}

	_ = e.exec.ReconcilePending(context.Background(), e.acc.ID)
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "unknown" || got[0].Reason == "" {
		t.Fatalf("expected unknown mismatch, got %+v", got)
	}
}

func TestExecute_ListBlockedWithoutDepositRange(t *testing.T) {
	e := newExecEnv(t)
	entry := listEntry()
	entry.DepositFen = nil // 无押金 → 不执行
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{entry}, []model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 0 || e.writer.calls != 0 {
		t.Fatalf("expected no write without deposit, got %+v calls=%d", actions, e.writer.calls)
	}
}

func TestExecute_ListDupListingPrecheck(t *testing.T) {
	e := newExecEnv(t)
	// 发送前复查发现既有挂单 → expired
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "asset", AssetID: "a-9", SourceComplete: true, Inventory: validInventory()},
		{Found: true, Kind: "listing", AssetID: "a-9", CommodityID: "c-exists", SourceComplete: true},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	_, _ = e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{listEntry()}, []model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "expired" {
		t.Fatalf("expected expired on duplicate listing, got %+v", got)
	}
	if e.writer.calls != 0 {
		t.Fatal("must not submit duplicate listing")
	}
}

// ---------------------------------------------------------------------------
// C3: sublet path
// ---------------------------------------------------------------------------

func subletEntry() PlanEntry {
	return PlanEntry{Kind: "order", ExternalID: "o-1", Action: "enable_sublet"}
}

func openableOrderSnap(orderID string, enabled bool) platform.LeaseSnapshot {
	var enabledPtr *bool
	if enabled {
		enabledPtr = boolp(true)
	}
	return platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true,
			platform.LeaseSourceSublet:    true,
		},
		LeasedOut:        []platform.LeaseOrder{{OrderID: orderID, AssetID: "a-2", SubletEnabled: enabledPtr, ExpiresAt: nowMs + 20*3600*1000}},
		SubletCandidates: []platform.SubletCandidate{{OrderID: orderID, AssetID: "a-2"}},
	}
}

func TestExecute_SubletFlow(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "o-1", Status: platform.ReceiptAccepted},
	}}
	// 发送前复查：可开启且未开启 → 提交 → 回查：已开启 → confirmed
	e.reader.orderSnaps = []platform.LeaseSnapshot{
		openableOrderSnap("o-1", false),
		openableOrderSnap("o-1", true),
	}
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{subletEntry()}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %+v", actions)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "confirmed" {
		t.Fatalf("expected confirmed, got %+v", got)
	}
	if e.writer.lastSublet.OrderID != "o-1" || e.writer.lastSublet.PricingMinPercent != 95 {
		t.Fatalf("unexpected sublet request: %+v", e.writer.lastSublet)
	}
	beforeSubmit := e.writer.lastSublet.BeforeSubmit
	if beforeSubmit == nil {
		t.Fatal("sublet submit must re-check authorization")
	}
	e.reader.orderSnap = openableOrderSnap("o-1", false)
	if err := beforeSubmit(); err != nil {
		t.Fatalf("valid before-submit check failed: %v", err)
	}
	updated := *pol
	if err := e.orm.UpdateLeasePolicyWithRevision(&updated); err != nil {
		t.Fatalf("bump revision: %v", err)
	}
	if err := beforeSubmit(); err == nil {
		t.Fatal("revoked policy must block the pending submit")
	}
}

func TestExecute_SubletNotAuthorizedBlocked(t *testing.T) {
	e := newExecEnv(t)
	pol := managedPolicy(e.acc)
	pol.AuthEnableSublet = false
	_ = e.orm.CreateLeasePolicy(pol)

	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{subletEntry()}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 1 || actions[0].Status == "accepted" || actions[0].Status == "confirmed" {
		t.Fatalf("expected unauthorized sublet action blocked, got %+v", actions)
	}
	if e.writer.calls != 0 {
		t.Fatal("unauthorized sublet must not reach the platform")
	}
}

func TestExecute_SubletEligibilityLost(t *testing.T) {
	e := newExecEnv(t)
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)
	// 复查：订单不在可开启列表
	e.reader.orderSnap = platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true,
			platform.LeaseSourceSublet:    true,
		},
		LeasedOut: []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-2", ExpiresAt: nowMs + 20*3600*1000}},
	}

	_, _ = e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{subletEntry()}, []model.LeasePolicy{*pol}, 5)
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "expired" || got[0].Reason != "资格已消失" {
		t.Fatalf("expected expired on lost eligibility, got %+v", got)
	}
	if e.writer.calls != 0 {
		t.Fatal("must not submit when eligibility lost")
	}
}

func TestExecute_SubletOrderTerminated(t *testing.T) {
	e := newExecEnv(t)
	// 回查：订单消失 → expired
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "term", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "o-1", Operation: "enable_sublet", Status: "accepted",
	})
	e.reader.orderSnap = platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete: map[platform.LeaseSource]bool{
			platform.LeaseSourceLeasedOut: true,
			platform.LeaseSourceSublet:    true,
		},
	}
	_ = e.exec.ReconcilePending(context.Background(), e.acc.ID)
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "expired" || got[0].Reason != "订单已终结" {
		t.Fatalf("expected expired, got %+v", got)
	}
}

func TestExecute_SubletAndListConflict(t *testing.T) {
	e := newExecEnv(t)
	pol := managedPolicy(e.acc)
	_ = e.orm.CreateLeasePolicy(pol)
	// 同资源键在途锁互斥：已有 o-1 的 enable 在途，再来一条 → 跳过
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "inflight", RunID: "r0", AccountID: e.acc.ID,
		ResourceKey: "o-1", Operation: "enable_sublet", Status: "unknown",
	})
	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{subletEntry()}, []model.LeasePolicy{*pol}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(actions) != 0 || e.writer.calls != 0 {
		t.Fatalf("expected skip on in-flight resource, got %+v calls=%d", actions, e.writer.calls)
	}
}

func TestExecute_ListDupSourceIncompleteBlocks(t *testing.T) {
	e := newExecEnv(t)
	// 挂单复查来源不完整 → 不得提交（防重复上架）
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "asset", AssetID: "a-9", SourceComplete: true, Inventory: validInventory()},
		{Found: false, SourceComplete: false}, // 挂单渠道分页失败
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	_, _ = e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{listEntry()}, []model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].Status != "expired" {
		t.Fatalf("expected expired when listing source incomplete, got %+v", got)
	}
	if e.writer.calls != 0 {
		t.Fatal("must not submit when duplicate check source is incomplete")
	}
}

func validInventory() *platform.LeaseInventoryItem {
	return &platform.LeaseInventoryItem{AssetID: "a-9", TemplateID: "tpl-9", Tradable: true, Leasable: true, MarkPrice: 200000}
}

func TestRecoveryDelayedListing(t *testing.T) {
	e := newExecEnv(t)
	if err := e.orm.CreateLeasePolicy(managedPolicy(e.acc)); err != nil {
		t.Fatal(err)
	}
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{{NewCommodityID: "c-new"}}}
	e.reader.states = []platform.LiveState{
		{Found: true, SourceComplete: true, Inventory: validInventory()},
		{SourceComplete: true},
		{SourceComplete: true},
		{Found: true, SourceComplete: true, AssetID: "a-9", CommodityID: "c-new", Channel: platform.LeaseChannelNormal, ShortDailyRent: 100, LongDailyRent: int64p(80), Deposit: 280000, MaxDays: 30},
	}
	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run", []PlanEntry{listEntry()}, []model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil || len(actions) != 1 || actions[0].Status != "unknown" || actions[0].ReceiptCommodityID != "c-new" {
		t.Fatalf("first read: %+v %v", actions, err)
	}
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatal(err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "confirmed" || e.writer.calls != 1 {
		t.Fatalf("delayed read: %+v calls=%d", got, e.writer.calls)
	}
}

func TestRecoveryLongOnly(t *testing.T) {
	e := newExecEnv(t)
	a := &model.LeaseAction{ResourceKey: "c9", BeforeJSON: `{"short":100,"long":90}`, DesiredJSON: `{"short":100,"long":89}`}
	e.reader.state = platform.LiveState{Found: true, SourceComplete: true, ShortDailyRent: 100, LongDailyRent: int64p(90)}
	e.exec.reconcileReprice(context.Background(), e.reader, a)
	if a.Status != "unknown" {
		t.Fatalf("unchanged long: %s", a.Status)
	}
	e.reader.state.LongDailyRent = int64p(89)
	e.exec.reconcileReprice(context.Background(), e.reader, a)
	if a.Status != "confirmed" {
		t.Fatalf("updated long: %s", a.Status)
	}
}

func TestSendGuards(t *testing.T) {
	for _, tc := range []string{"disabled", "changed", "expired", "deposit", "untradable", "locked"} {
		t.Run(tc, func(t *testing.T) {
			e := newExecEnv(t)
			p := managedPolicy(e.acc)
			if err := e.orm.CreateLeasePolicy(p); err != nil {
				t.Fatal(err)
			}
			planned := *p
			item := validInventory()
			entry := listEntry()
			switch tc {
			case "disabled", "changed":
				p.Enabled = tc != "disabled"
				if err := e.orm.UpdateLeasePolicyWithRevision(p); err != nil {
					t.Fatal(err)
				}
			case "expired":
				e.advance(6 * time.Minute)
			case "deposit":
				item.MarkPrice++
			case "untradable":
				item.Tradable = false
			case "locked":
				if err := e.orm.CreateLeaseAction(&model.LeaseAction{AccountID: e.acc.ID, ActionID: "o", Operation: "enable_sublet", ResourceKey: "o-1", AssetID: "a-9", Status: "unknown"}); err != nil {
					t.Fatal(err)
				}
			}
			e.reader.states = []platform.LiveState{{Found: true, SourceComplete: true, Inventory: item}, {SourceComplete: true}}
			actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run", []PlanEntry{entry}, []model.LeasePolicy{planned}, 5)
			if err != nil || e.writer.calls != 0 {
				t.Fatalf("unexpected write: %+v %v", actions, err)
			}
			if tc == "locked" && len(actions) != 0 {
				t.Fatalf("overlapping claim: %+v", actions)
			}
		})
	}
}

func TestRecoveryPendingAndPartialOrders(t *testing.T) {
	e := newExecEnv(t)
	for _, status := range []string{"pending", "sending"} {
		if err := e.orm.CreateLeaseAction(&model.LeaseAction{ActionID: status, AccountID: e.acc.ID, ResourceKey: status, Operation: "enable_sublet", Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatal(err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if got[0].Status != "unknown" || got[1].Status != "expired" || e.writer.calls != 0 {
		t.Fatalf("unsafe recovery: %+v", got)
	}
}

func TestOnlySimulationAcceptsMissingKnifeLeaseFlag(t *testing.T) {
	it := validInventory()
	it.Category = "knife"
	it.Leasable = false
	it.LeaseFlagMissing = true
	for _, dryRun := range []bool{false, true} {
		e := newExecEnv(t)
		e.reader.states = []platform.LiveState{
			{Found: true, SourceComplete: true, Inventory: it},
			{SourceComplete: true},
		}
		reason := recheckLeaseEntry(t.Context(), e.reader, listEntry(), dryRun, e.exec.now().UnixMilli())
		if (reason == "") != dryRun {
			t.Fatalf("dryRun=%v, reason=%q", dryRun, reason)
		}
	}
}

func TestExecute_ActionRecordsItemName(t *testing.T) {
	e := newExecEnv(t)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{
		{ResourceKey: "c-1", Status: platform.ReceiptAccepted},
	}}
	e.reader.states = []platform.LiveState{
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 106, SourceComplete: true},
		{Found: true, Kind: "listing", CommodityID: "c-1", ShortDailyRent: 100, SourceComplete: true},
	}
	_ = e.orm.CreateLeasePolicy(managedPolicy(e.acc))
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: e.acc.ID, Kind: "listing", ExternalID: "c-1"})

	entry := repriceEntry("c-1")
	entry.ItemName = "AWP | 二西莫夫 (久经沙场)"
	_, err := e.exec.Execute(context.Background(), e.acc.ID, "run-1",
		[]PlanEntry{entry},
		[]model.LeasePolicy{*managedPolicy(e.acc)}, 5)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got := pendingActions(t, e.orm, e.acc.ID)
	if len(got) != 1 || got[0].ItemName != "AWP | 二西莫夫 (久经沙场)" {
		t.Fatalf("expected item name on action, got %+v", got)
	}
}

func TestRepriceExtendSubletWaitsForDays(t *testing.T) {
	e := newExecEnv(t)
	p := managedPolicy(e.acc)
	p.LongEnabled, p.MaxDays = true, 30
	if err := e.orm.CreateLeasePolicy(p); err != nil {
		t.Fatal(err)
	}
	entry := repriceEntry("c-1")
	entry.MaxDays, entry.desiredMaxDays, entry.SuggestedLongFen = int64p(15), int64p(30), int64p(90)
	e.writer.receipt = platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{{ResourceKey: "c-1", Status: platform.ReceiptAccepted}}}
	before := platform.LiveState{Found: true, SourceComplete: true, ShortDailyRent: 106, MaxDays: 15, Channel: platform.LeaseChannelZeroCD}
	partial := before
	partial.ShortDailyRent, partial.LongDailyRent = 100, int64p(90)
	e.reader.states = []platform.LiveState{before, partial}
	actions, err := e.exec.Execute(context.Background(), e.acc.ID, "run", []PlanEntry{entry}, []model.LeasePolicy{*p}, 5)
	if err != nil || len(actions) != 1 || actions[0].Status != "unknown" || actions[0].Reason != "平台租期尚未生效" {
		t.Fatalf("partial: %+v %v", actions, err)
	}
	req := e.writer.lastReq
	if req.Preserve.MaxDays != 15 || req.DesiredMaxDays == nil || *req.DesiredMaxDays != 30 {
		t.Fatalf("request: %+v", req)
	}
	e.reader.state = partial
	e.reader.state.MaxDays = 30
	if err := e.exec.ReconcilePending(context.Background(), e.acc.ID); err != nil {
		t.Fatal(err)
	}
	if got := pendingActions(t, e.orm, e.acc.ID); got[0].Status != "confirmed" || e.writer.calls != 1 {
		t.Fatalf("recovery: %+v", got)
	}
}
