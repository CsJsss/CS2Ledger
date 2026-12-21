package leaseauto

import (
	"fmt"
	"strings"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

const (
	nowMs      = int64(1736000000000)
	dayStartMs = int64(1735920000000) // policy timezone day start before now
)

func completeSnap() platform.LeaseSnapshot {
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

func listing(id, asset, tpl, name string, ch platform.LeaseChannel, short int64, long *int64) platform.LeaseListing {
	l := platform.LeaseListing{
		CommodityID: id, AssetID: asset, TemplateID: tpl, ItemName: name,
		Channel: ch, ShortDailyRent: short, LongDailyRent: long,
		Deposit: 10000, MaxDays: 30,
	}
	if name == "蝴蝶刀（★） | 虎牙" {
		l.Category = "knife"
	}
	return l
}

func order(asset, tpl, name string, expires int64, subletEnabled *bool) platform.LeaseOrder {
	o := platform.LeaseOrder{OrderID: "o-1", AssetID: asset, TemplateID: tpl, ItemName: name, ExpiresAt: expires, SubletEnabled: subletEnabled}
	if name == "蝴蝶刀（★） | 虎牙" {
		o.Category = "knife"
	}
	return o
}

func candidate(asset string) platform.SubletCandidate {
	return platform.SubletCandidate{OrderID: "o-1", AssetID: asset, TemplateID: "tpl-2", ItemName: "M4A1-S | Guardian"}
}

func invItem(asset, tpl, name string, leasable bool) platform.LeaseInventoryItem {
	it := platform.LeaseInventoryItem{
		AssetID: asset, TemplateID: tpl, ItemName: name,
		Tradable: true, AssetStatus: 0, Leasable: leasable,
		MarkPrice: 200000,
	}
	if name == "蝴蝶刀（★） | 虎牙" {
		it.Category = "knife"
	}
	return it
}

// account policy: enabled, all auth on, terms configured
func accountPolicy(overrides func(*model.LeasePolicy)) *model.LeasePolicy {
	p := &model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, Mode: model.LeaseModePreview,
		AuthListNormal: true, AuthRepriceNormal: true,
		AuthRepriceSublet: true, AuthEnableSublet: true,
		MaxDays: 30, CompensationType: int64p(0),
		DepositPositionBP: int64p(5000),
		MinDailyRentFen:   1, MaxDailyRentFen: 10000,
		CoefficientBP: 10000, PricingMode: model.LeasePricingMedian5,
		LongEnabled: true, Timezone: "Asia/Shanghai",
	}
	if overrides != nil {
		overrides(p)
	}
	return p
}

func itemPolicy(asset string) *model.LeasePolicy {
	p := &model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeItem, ScopeID: asset,
		Enabled:        true,
		AuthListNormal: true, AuthRepriceNormal: true,
		AuthRepriceSublet: true, AuthEnableSublet: true,
		MaxDays: 30, CompensationType: int64p(0),
		DepositPositionBP: int64p(5000),
		LongEnabled:       true,
	}
	return p
}

// quoteStub serves per-template quote groups and counts calls.
type quoteStub struct {
	quotes map[string][]platform.Quote
	calls  map[string]int
	fail   map[string]bool
}

func newQuoteStub() *quoteStub {
	return &quoteStub{quotes: map[string][]platform.Quote{}, calls: map[string]int{}, fail: map[string]bool{}}
}

func (q *quoteStub) set(tpl string, shorts ...int64) *quoteStub {
	qs := quotesWithShorts(shorts...)
	for i := range qs {
		l := qs[i].ShortDailyRent - 2
		qs[i].LongDailyRent = &l
		qs[i].FetchedAt = nowMs
		qs[i].TemplateID = tpl
	}
	q.quotes[tpl] = qs
	return q
}

func (q *quoteStub) closure() func(platform.QuoteKey) ([]platform.Quote, bool) {
	return func(key platform.QuoteKey) ([]platform.Quote, bool) {
		q.calls[key.TemplateID]++
		if q.fail[key.TemplateID] {
			return nil, false
		}
		qs, ok := q.quotes[key.TemplateID]
		return qs, ok
	}
}

func entryBy(t *testing.T, res PlanResult, kind, ext string) PlanEntry {
	t.Helper()
	for _, e := range res.Entries {
		if e.Kind == kind && e.ExternalID == ext {
			return e
		}
	}
	t.Fatalf("no entry %s:%s in %+v", kind, ext, res.Entries)
	return PlanEntry{}
}

func targetBy(t *testing.T, res PlanResult, kind, ext string) model.LeaseTarget {
	t.Helper()
	for _, tg := range res.Targets {
		if tg.Kind == kind && tg.ExternalID == ext {
			return tg
		}
	}
	t.Fatalf("no target %s:%s in %+v", kind, ext, res.Targets)
	return model.LeaseTarget{}
}

func actionsOf(res PlanResult) []string {
	var acts []string
	for _, e := range res.Entries {
		if e.Action != "none" {
			acts = append(acts, e.Kind+":"+e.ExternalID+":"+e.Action)
		}
	}
	return acts
}

func newPlanner() *Planner {
	return &Planner{Now: nowMs, ExpiringWindowMs: 24 * 60 * 60 * 1000}
}

func TestPlan_OnlySubletRepriceAuthorized(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(98)),
	}
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a-2")}
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, nil)}

	policies := []model.LeasePolicy{
		*accountPolicy(func(p *model.LeasePolicy) {
			p.AuthListNormal, p.AuthRepriceNormal, p.AuthEnableSublet = false, false, false
		}),
		*itemPolicy("a-1"), // 历史挂单已选中托管
	}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).set("tpl-2", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	le := entryBy(t, res, "listing", "c-1")
	if le.Action != "reprice" {
		t.Fatalf("expected reprice for managed zero_cd listing, got %v %q", le.Action, le.Reason)
	}
	oe := entryBy(t, res, "order", "o-1")
	if oe.Action != "none" || oe.Reason != "未授权" {
		t.Fatalf("expected order none+未授权, got %v %q", oe.Action, oe.Reason)
	}
	acts := actionsOf(res)
	if len(acts) != 1 || acts[0] != "listing:c-1:reprice" {
		t.Fatalf("expected only listing reprice, got %v", acts)
	}
}

func TestPlan_ExpiringNotQualified(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, nil)}
	// no candidates → not qualified
	pol := accountPolicy(nil)
	q := newQuoteStub().set("tpl-2", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	oe := entryBy(t, res, "order", "o-1")
	if !oe.Expiring {
		t.Fatal("expected expiring flag")
	}
	if oe.Action != "none" || oe.Reason != "未获资格" {
		t.Fatalf("expected none+未获资格, got %v %q", oe.Action, oe.Reason)
	}
	if oe.NextCheckAt == 0 || oe.NextCheckAt > nowMs+5*60*1000 {
		t.Fatalf("expected 5-minute recheck, got %d", oe.NextCheckAt)
	}
	tg := targetBy(t, res, "order", "o-1")
	if tg.Eligible == nil || *tg.Eligible {
		t.Fatalf("expected eligible=false on complete miss, got %v", tg.Eligible)
	}
}

func TestPlan_OpenableOrder(t *testing.T) {
	snap := completeSnap()
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a-2")}
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, nil)}

	// 授权+条款齐 → enable_sublet
	q := newQuoteStub().set("tpl-2", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	oe := entryBy(t, res, "order", "o-1")
	if oe.Action != "enable_sublet" {
		t.Fatalf("expected enable_sublet, got %v %q", oe.Action, oe.Reason)
	}

	// 缺赔付方式 → 条款缺失
	pol2 := accountPolicy(func(p *model.LeasePolicy) { p.CompensationType = nil })
	res2, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol2}, newQuoteStub().set("tpl-2", 90, 98, 100, 102, 105).closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	oe2 := entryBy(t, res2, "order", "o-1")
	if oe2.Action != "none" || oe2.Reason != "条款缺失" {
		t.Fatalf("expected none+条款缺失, got %v %q", oe2.Action, oe2.Reason)
	}
}

func TestPlan_SameCommodityBothChannels(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	count := 0
	for _, e := range res.Entries {
		if e.Kind == "listing" && e.ExternalID == "c-1" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected single entry for same commodity, got %d", count)
	}
}

func TestPlan_TwoItemsSameTemplate(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
		listing("c-2", "a-2", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
	}
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	tg1 := targetBy(t, res, "listing", "c-1")
	tg2 := targetBy(t, res, "listing", "c-2")
	if tg1.ExternalID == tg2.ExternalID || tg1.AssetID == tg2.AssetID {
		t.Fatalf("two items must never merge: %+v %+v", tg1, tg2)
	}
}

func TestPlan_AssetConflict(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
		listing("c-2", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if acts := actionsOf(res); len(acts) != 0 {
		t.Fatalf("expected zero actions on asset conflict, got %v", acts)
	}
	tg := targetBy(t, res, "listing", "c-1")
	if tg.PausedReason != "asset_conflict" {
		t.Fatalf("expected asset_conflict pause, got %q", tg.PausedReason)
	}
}

func TestPlan_IdleAssetScope(t *testing.T) {
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}

	q := newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105)
	// item-scope policy → list_asset
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	ae := entryBy(t, res, "asset", "a-9")
	if ae.Action != "list_asset" {
		t.Fatalf("expected list_asset, got %v %q", ae.Action, ae.Reason)
	}

	// account-level only → 未纳入范围
	res2, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	ae2 := entryBy(t, res2, "asset", "a-9")
	if ae2.Action != "none" || ae2.Reason != "未纳入范围" {
		t.Fatalf("expected 未纳入范围, got %v %q", ae2.Action, ae2.Reason)
	}
}

func TestPlan_IdleAssetConditions(t *testing.T) {
	base := completeSnap()
	base.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}

	// 不可出租 → 阻止
	snap := base
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", false)}
	res, _ := newPlanner().Plan(snap, nil, policies, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if e := entryBy(t, res, "asset", "a-9"); e.Action != "none" || e.Reason != "平台明确标记不可出租" {
		t.Fatalf("expected 不可出租, got %v %q", e.Action, e.Reason)
	}

	// 授权位关闭 → 未授权
	polOff := accountPolicy(func(p *model.LeasePolicy) { p.AuthListNormal = false })
	res2, _ := newPlanner().Plan(base, nil, []model.LeasePolicy{*polOff, *itemPolicy("a-9")}, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if e := entryBy(t, res2, "asset", "a-9"); e.Action != "none" || e.Reason != "未授权" {
		t.Fatalf("expected 未授权, got %v %q", e.Action, e.Reason)
	}

	// 未设租售比或固定底价 → 首次上架阻止
	polNoBounds := accountPolicy(func(p *model.LeasePolicy) { p.MinDailyRentFen, p.MaxDailyRentFen = 0, 0 })
	res3, _ := newPlanner().Plan(base, nil, []model.LeasePolicy{*polNoBounds, *itemPolicy("a-9")}, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if e := entryBy(t, res3, "asset", "a-9"); e.Action != "none" || e.Reason != "请设置日租售比或固定底价" {
		t.Fatalf("expected 请设置日租售比或固定底价, got %v %q", e.Action, e.Reason)
	}

	// 无参考售价时禁止上架
	snap4 := base
	snap4.Inventory = []platform.LeaseInventoryItem{{AssetID: "a-9", TemplateID: "tpl-9", ItemName: "AK-47 | Redline", Tradable: true, Leasable: true}}
	res4, _ := newPlanner().Plan(snap4, nil, policies, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if e := entryBy(t, res4, "asset", "a-9"); e.Action != "none" || e.Reason != "缺少参考售价，无法计算押金" || e.DepositFen != nil {
		t.Fatalf("expected missing reference price, got %v %q", e.Action, e.Reason)
	}

	// 行情失败 → 报价无效
	qf := newQuoteStub()
	qf.fail["tpl-9"] = true
	res5, _ := newPlanner().Plan(base, nil, policies, qf.closure())
	if e := entryBy(t, res5, "asset", "a-9"); e.Action != "none" || e.Reason != "报价无效" {
		t.Fatalf("expected 报价无效, got %v %q", e.Action, e.Reason)
	}
}

func TestPlan_ReturnedAssetRevalidate(t *testing.T) {
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
	prev := []model.LeaseTarget{{AccountID: 1, Kind: "order", ExternalID: "o-1", AssetID: "a-9"}}

	res, err := newPlanner().Plan(snap, prev, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	ot := targetBy(t, res, "order", "o-1")
	if ot.PausedReason != "gone" {
		t.Fatalf("expected old order target gone, got %q", ot.PausedReason)
	}
	ae := entryBy(t, res, "asset", "a-9")
	if ae.Action != "list_asset" {
		t.Fatalf("expected revalidated asset listable, got %v %q", ae.Action, ae.Reason)
	}
}

func TestPlan_OrderListingLinkByAsset(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{order("a-1", "tpl-1", "AK-47 | Redline", nowMs+20*3600*1000, nil)}
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	pol := accountPolicy(nil)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	lt := targetBy(t, res, "listing", "c-1")
	if lt.OrderID != "o-1" {
		t.Fatalf("expected order link by asset, got %q", lt.OrderID)
	}
}

func TestResolvePolicy_Hierarchy(t *testing.T) {
	s := TargetScope{AccountID: 1, AssetID: "a-1", TemplateID: "tpl-1", Category: "knife"}
	policies := make([]model.LeasePolicy, 0, 5)
	policies = append(policies,
		*accountPolicy(nil),
		model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife"},
		model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: "tpl-1"},
		model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeItem, ScopeID: "a-1"},
	)
	p, scope, ok := ResolvePolicy(policies, s)
	if !ok || scope != model.LeaseScopeItem || p.ScopeType != model.LeaseScopeItem {
		t.Fatalf("expected item to win, got %+v %q %v", p, scope, ok)
	}
	// exclude beats item
	policies = append(policies, model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeExclude, ScopeID: "a-1"})
	p, scope, ok = ResolvePolicy(policies, s)
	if ok || scope != model.LeaseScopeExclude {
		t.Fatalf("expected exclude to win, got %+v %q %v", p, scope, ok)
	}
}

func TestPlan_CategoryScope(t *testing.T) {
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{
		invItem("a-1", "tpl-1", "蝴蝶刀（★） | 虎牙", true),     // knife
		invItem("a-2", "tpl-2", "运动手套（★） | 交运", true),    // gloves
		invItem("a-3", "tpl-3", "AK-47 | Redline", true), // unknown
	}
	policies := []model.LeasePolicy{
		*accountPolicy(nil),
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true,
			AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true},
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "gloves", Enabled: true,
			AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true},
	}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).set("tpl-2", 90, 98, 100, 102, 105).set("tpl-3", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	// 新入库的同类饰品自动匹配
	if e := entryBy(t, res, "asset", "a-1"); e.Action != "list_asset" {
		t.Fatalf("knife should list, got %v %q", e.Action, e.Reason)
	}
	if e := entryBy(t, res, "asset", "a-2"); e.Action != "list_asset" {
		t.Fatalf("gloves should list, got %v %q", e.Action, e.Reason)
	}
	if e := entryBy(t, res, "asset", "a-3"); e.Action != "none" || e.Reason != "未纳入范围" {
		t.Fatalf("unknown category must not list, got %v %q", e.Action, e.Reason)
	}
	// 单件排除优先于分类
	withExcl := append(append([]model.LeasePolicy{}, policies...), model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeExclude, ScopeID: "a-1"})
	res2, _ := newPlanner().Plan(snap, nil, withExcl, q.closure())
	if e := entryBy(t, res2, "asset", "a-1"); e.Action != "none" || e.Reason != "已排除" {
		t.Fatalf("exclude should block knife, got %v %q", e.Action, e.Reason)
	}
}

func TestPlan_PreviewWithoutAuth(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
		listing("c-2", "a-2", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	snap.LeasedOut = []platform.LeaseOrder{order("a-3", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, nil)}
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a-3")}
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "蝴蝶刀（★） | 虎牙", true)}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).set("tpl-2", 90, 98, 100, 102, 105).set("tpl-9", 90, 98, 100, 102, 105)

	authBits := []struct {
		name string
		off  func(*model.LeasePolicy)
		want []string // 应为 none 的 (kind:ext)
	}{
		{"list off", func(p *model.LeasePolicy) { p.AuthListNormal = false }, []string{"asset:a-9"}},
		{"reprice normal off", func(p *model.LeasePolicy) { p.AuthRepriceNormal = false }, []string{"listing:c-1"}},
		{"reprice sublet off", func(p *model.LeasePolicy) { p.AuthRepriceSublet = false }, []string{"listing:c-2"}},
		{"enable off", func(p *model.LeasePolicy) { p.AuthEnableSublet = false }, []string{"order:o-1"}},
	}
	for _, tc := range authBits {
		t.Run(tc.name, func(t *testing.T) {
			pol := accountPolicy(tc.off)
			policies := []model.LeasePolicy{*pol, *itemPolicy("a-1"), *itemPolicy("a-2"),
				{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true,
					AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true}}
			res, err := newPlanner().Plan(snap, nil, policies, q.closure())
			if err != nil {
				t.Fatalf("Plan: %v", err)
			}
			for _, want := range tc.want {
				k, ext := split2(want)
				e := entryBy(t, res, k, ext)
				if e.Action != "none" || e.Reason != "未授权" {
					t.Fatalf("%s: expected %s none+未授权, got %v %q", tc.name, want, e.Action, e.Reason)
				}
			}
			// 可比对象仍有建议价
			if e := entryBy(t, res, "listing", "c-1"); e.SuggestedShortFen == nil {
				t.Fatalf("%s: expected suggestions for preview", tc.name)
			}
		})
	}
}

func split2(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

func TestPlan_OrderTransitions(t *testing.T) {
	pol := accountPolicy(nil)
	policies := []model.LeasePolicy{*pol}
	quoteFn := newQuoteStub().set("tpl-2", 90, 98, 100, 102, 105).closure()

	// 1) 临期未获资格
	s1 := completeSnap()
	s1.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, nil)}
	r1, _ := newPlanner().Plan(s1, nil, policies, quoteFn)
	if e := entryBy(t, r1, "order", "o-1"); e.Action != "none" || e.Reason != "未获资格" {
		t.Fatalf("step1: %v %q", e.Action, e.Reason)
	}
	prev := r1.Targets

	// 2) 取得资格 → 可开启
	s2 := completeSnap()
	s2.LeasedOut = s1.LeasedOut
	s2.SubletCandidates = []platform.SubletCandidate{candidate("a-2")}
	r2, _ := newPlanner().Plan(s2, prev, policies, quoteFn)
	if e := entryBy(t, r2, "order", "o-1"); e.Action != "enable_sublet" {
		t.Fatalf("step2: %v %q", e.Action, e.Reason)
	}

	// 3) 平台确认已开启（subletEnabled=true），挂单未出现 → waiting_commodity，不重复开启
	s3 := completeSnap()
	s3.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+20*3600*1000, boolp(true))}
	r3, _ := newPlanner().Plan(s3, r2.Targets, policies, quoteFn)
	if e := entryBy(t, r3, "order", "o-1"); e.Action != "none" {
		t.Fatalf("step3: expected no re-enable, got %v", e.Action)
	}
	if tg := targetBy(t, r3, "order", "o-1"); tg.PausedReason != "waiting_commodity" {
		t.Fatalf("step3: expected waiting_commodity, got %q", tg.PausedReason)
	}

	// 4) 挂单出现（与订单同资产）→ 进入周期调价，订单不再等待
	s4 := completeSnap()
	s4.LeasedOut = s3.LeasedOut
	s4.Listings = []platform.LeaseListing{listing("c-1", "a-2", "tpl-2", "M4A1-S | Guardian", platform.LeaseChannelZeroCD, 106, int64p(80))}
	r4, _ := newPlanner().Plan(s4, r3.Targets, append(append([]model.LeasePolicy{}, policies...), *itemPolicy("a-2")), quoteFn)
	if tg := targetBy(t, r4, "order", "o-1"); tg.PausedReason == "waiting_commodity" {
		t.Fatalf("step4: waiting must clear once listing appears")
	}

	// 5) 续租移出窗口 → 不再临期
	s5 := completeSnap()
	s5.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+48*3600*1000, boolp(true))}
	r5, _ := newPlanner().Plan(s5, r4.Targets, policies, quoteFn)
	if e := entryBy(t, r5, "order", "o-1"); e.Expiring {
		t.Fatalf("step5: renewal must move order out of expiring window")
	}
}

func TestPlan_IncompleteDependencies(t *testing.T) {
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).set("tpl-9", 90, 98, 100, 102, 105)
	mkPolicies := func() []model.LeasePolicy {
		return []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}
	}

	// 在架来源不完整 → 挂单动作强制 none，资产待核对
	t.Run("listings incomplete blocks reprice and listing", func(t *testing.T) {
		snap := completeSnap()
		snap.Complete[platform.LeaseSourceListings] = false
		snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80))}
		snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
		res, _ := newPlanner().Plan(snap, nil, mkPolicies(), q.closure())
		if e := entryBy(t, res, "listing", "c-1"); e.Action != "none" || e.Reason != "snapshot_incomplete:listings" {
			t.Fatalf("listing: %v %q", e.Action, e.Reason)
		}
		if e := entryBy(t, res, "asset", "a-9"); e.Action != "none" || e.Reason != "snapshot_incomplete:listings" {
			t.Fatalf("asset: %v %q", e.Action, e.Reason)
		}
	})

	// 已出租来源不完整 → 上架与失效判断受阻
	t.Run("leased_out incomplete blocks listing", func(t *testing.T) {
		snap := completeSnap()
		snap.Complete[platform.LeaseSourceLeasedOut] = false
		snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
		res, _ := newPlanner().Plan(snap, nil, mkPolicies(), q.closure())
		if e := entryBy(t, res, "asset", "a-9"); e.Action != "none" || e.Reason != "snapshot_incomplete:leased_out" {
			t.Fatalf("asset: %v %q", e.Action, e.Reason)
		}
	})

	// 不完整时不误标 gone；下一轮完整后恢复
	t.Run("no gone on incomplete, recover on complete", func(t *testing.T) {
		prev := []model.LeaseTarget{{AccountID: 1, Kind: "order", ExternalID: "o-1", AssetID: "a-2"}}
		snap := completeSnap()
		snap.Complete[platform.LeaseSourceLeasedOut] = false
		res, _ := newPlanner().Plan(snap, prev, mkPolicies(), q.closure())
		if tg := targetBy(t, res, "order", "o-1"); tg.PausedReason == "gone" {
			t.Fatal("must not mark gone on incomplete source")
		}
		// 完整轮次订单确实消失 → gone
		snap2 := completeSnap()
		res2, _ := newPlanner().Plan(snap2, prev, mkPolicies(), q.closure())
		if tg := targetBy(t, res2, "order", "o-1"); tg.PausedReason != "gone" {
			t.Fatalf("expected gone on complete absence, got %q", tg.PausedReason)
		}
	})
}

func TestPlan_ManualPausePreserved(t *testing.T) {
	manual := "用户手动暂停"
	prev := []model.LeaseTarget{{AccountID: 1, Kind: "listing", ExternalID: "c-1", AssetID: "a-1", PausedReason: manual}}
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80))}
	res, _ := newPlanner().Plan(snap, prev, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	tg := targetBy(t, res, "listing", "c-1")
	if tg.PausedReason != manual {
		t.Fatalf("manual pause must survive, got %q", tg.PausedReason)
	}
	if e := entryBy(t, res, "listing", "c-1"); e.Action != "none" {
		t.Fatalf("paused listing must not reprice, got %v", e.Action)
	}
}

func TestPlan_LongOnly(t *testing.T) {
	pol := accountPolicy(nil)
	item := itemPolicy("a-1")

	// 仅长租变化：短租现价=建议 → skip；长租 80 → 建议 86 → apply long
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 100, int64p(80))}
	q := newQuoteStub()
	qs := quotesWithShorts(90, 98, 100, 102, 105)
	for i := range qs {
		l := qs[i].ShortDailyRent - 14 // 长租样本 76,84,86,88,91 → 中位 86
		qs[i].LongDailyRent = &l
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, *item}, q.closure())
	e := entryBy(t, res, "listing", "c-1")
	if e.Action != "reprice" || e.SuggestedLongFen == nil || *e.SuggestedLongFen != 86 {
		t.Fatalf("expected long-only reprice to 86, got %v %q long=%v", e.Action, e.Reason, e.SuggestedLongFen)
	}

	// 缺当前长租价（列表无 long）且长租启用 → 仅展示建议转人工
	snap2 := completeSnap()
	snap2.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 100, nil)}
	res2, _ := newPlanner().Plan(snap2, nil, []model.LeasePolicy{*pol, *item}, q.closure())
	e2 := entryBy(t, res2, "listing", "c-1")
	if e2.Action != "manual_review" {
		t.Fatalf("expected manual_review when long enabled but current missing, got %v %q", e2.Action, e2.Reason)
	}

	// skip 字段保留原值：短租下调、长租现价与建议一致（0 变动 → skip）→ 合并后长租保留现价
	snap3 := completeSnap()
	snap3.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 100, int64p(88))}
	q3 := newQuoteStub()
	qs3 := quotesWithShorts(80, 82, 90, 92, 94) // 短租建议 90
	for i := range qs3 {
		l := qs3[i].ShortDailyRent - 2 // 长租样本 78,80,88,90,92 → 中位 88（与现价一致 → skip）
		qs3[i].LongDailyRent = &l
		qs3[i].FetchedAt = nowMs
	}
	q3.quotes["tpl-1"] = qs3
	res3, _ := newPlanner().Plan(snap3, nil, []model.LeasePolicy{*pol, *item}, q3.closure())
	e3 := entryBy(t, res3, "listing", "c-1")
	if e3.Action != "reprice" || e3.SuggestedShortFen == nil || *e3.SuggestedShortFen != 90 {
		t.Fatalf("expected reprice with short 90, got %v %q %v", e3.Action, e3.Reason, e3.SuggestedShortFen)
	}
	if e3.SuggestedLongFen == nil || *e3.SuggestedLongFen != 88 {
		t.Fatalf("expected skipped long field to keep current 88, got %v", e3.SuggestedLongFen)
	}
}

func TestPlan_SuggestionsAndSkipReason(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 130, int64p(80))}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e := entryBy(t, res, "listing", "c-1")
	// 短租 130→100 封顶到 111；长租 80→98 一步到位
	if e.Action != "reprice" {
		t.Fatalf("expected reprice for 130→100, got %v %q", e.Action, e.Reason)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 111 {
		t.Fatalf("expected capped short 111 present, got %v", e.SuggestedShortFen)
	}
	if e.SuggestedLongFen == nil || *e.SuggestedLongFen != 98 {
		t.Fatalf("expected raised long 98 present, got %v", e.SuggestedLongFen)
	}
	if !strings.Contains(e.Reason, "本轮先降至") {
		t.Fatalf("expected capped-downcut reason, got %q", e.Reason)
	}
}

func TestPlan_RaiseOneShot(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 71, int64p(60))}
	pol := accountPolicy(func(p *model.LeasePolicy) { p.PricingMode = model.LeasePricingLowestMinusOne })
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 155, 156, 158, 160, 162).closure())
	e := entryBy(t, res, "listing", "c-1")
	// 我是最低（71），贴地目标 = 亚军 155 − 1 = 154 → +117% 一步到位
	if e.Action != "reprice" {
		t.Fatalf("expected one-shot raise reprice, got %v %q", e.Action, e.Reason)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 154 {
		t.Fatalf("expected raised short 154, got %v", e.SuggestedShortFen)
	}
	if e.SuggestedLongFen == nil || *e.SuggestedLongFen != 152 {
		t.Fatalf("expected raised long 152, got %v", e.SuggestedLongFen)
	}
}

func TestPlan_CappedLongConverges(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 130, int64p(120))}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e := entryBy(t, res, "listing", "c-1")
	// 短租 130→111 封顶、长租 120→102 封顶，且 long ≤ short
	if e.Action != "reprice" {
		t.Fatalf("expected reprice, got %v %q", e.Action, e.Reason)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 111 {
		t.Fatalf("expected capped short 111, got %v", e.SuggestedShortFen)
	}
	if e.SuggestedLongFen == nil || *e.SuggestedLongFen != 102 {
		t.Fatalf("expected capped long 102, got %v", e.SuggestedLongFen)
	}
}

func TestPlan_MergedLongAboveShort(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 90, int64p(80))}
	q := newQuoteStub()
	qs := quotesWithShorts(89, 91, 91, 93, 95)
	longs := []int64{87, 89, 91, 93, 95}
	for i := range qs {
		l := longs[i]
		qs[i].LongDailyRent = &l
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}, q.closure())
	e := entryBy(t, res, "listing", "c-1")
	// 短租 90→91 变动 1 分跳过（保留 90）、长租 80→91 一步涨到位 → 合并后长租高于短租 → 转人工
	if e.Action != "manual_review" || !strings.Contains(e.Reason, "合并后长租高于短租") {
		t.Fatalf("expected merged-long-above-short manual review, got %v %q", e.Action, e.Reason)
	}
}

func TestPlan_QuotesSharedWithinRound(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
		listing("c-2", "a-2", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105)
	_, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1"), *itemPolicy("a-2")}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if q.calls["tpl-1"] != 1 {
		t.Fatalf("expected 1 quote fetch for same market, got %d", q.calls["tpl-1"])
	}
}

func TestPlan_QuotesExcludeOwn(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-own", "a-own", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 1, int64p(1)),
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80)),
	}
	q := newQuoteStub()
	qs := quotesWithShorts(90, 98, 100, 102, 105)
	for i := range qs {
		l := qs[i].ShortDailyRent - 2
		qs[i].LongDailyRent = &l
		qs[i].FetchedAt = nowMs
	}
	// 注入自有报价（远低于市场），必须被排除
	own := platform.Quote{CommodityID: "c-own", TemplateID: "tpl-1", ShortDailyRent: 1, FetchedAt: nowMs}
	ownLong := int64(1)
	own.LongDailyRent = &ownLong
	qs = append(qs, own)
	q.quotes["tpl-1"] = qs
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}, q.closure())
	e := entryBy(t, res, "listing", "c-1")
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 100 {
		t.Fatalf("own listing must be excluded from quotes, got %v", e.SuggestedShortFen)
	}
	if e.MarketLowShortFen == nil || *e.MarketLowShortFen != 90 {
		t.Fatalf("expected market low 90, got %v", e.MarketLowShortFen)
	}
}

func TestPlan_AccountDisabled(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80))}
	pol := accountPolicy(func(p *model.LeasePolicy) { p.Enabled = false })
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, *itemPolicy("a-1")}, nil)
	if e := entryBy(t, res, "listing", "c-1"); e.Action != "none" || e.Reason != "账号未开启" {
		t.Fatalf("expected none+账号未开启, got %v %q", e.Action, e.Reason)
	}
}

func TestPlan_HistoricalListingRequiresItemPolicy(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80))}
	// 无 item 级策略 → 历史挂单未托管
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e := entryBy(t, res, "listing", "c-1")
	if e.Action != "none" || e.Reason != "未托管" {
		t.Fatalf("expected 未托管, got %v %q", e.Action, e.Reason)
	}
	// 建议价仍展示（预览）
	if e.SuggestedShortFen == nil {
		t.Fatal("expected suggestions even when unmanaged")
	}
}

func TestPlan_FingerprintAndObserved(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80))}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	tg := targetBy(t, res, "listing", "c-1")
	if tg.ObservedAt != nowMs {
		t.Fatalf("expected observed_at=now, got %d", tg.ObservedAt)
	}
	if tg.Fingerprint == "" {
		t.Fatal("expected fingerprint set")
	}
	if tg.Category != "" && tg.Category != "unknown" && tg.Category != "knife" && tg.Category != "rifle" {
		t.Fatalf("unexpected category %q", tg.Category)
	}
}

func TestPlan_ChannelConflict(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80)),
		listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 107, int64p(81)), // 字段不一致
	}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	e := entryBy(t, res, "listing", "c-1")
	if e.Action != "none" {
		t.Fatalf("channel conflict must disable reprice, got %v", e.Action)
	}
	tg := targetBy(t, res, "listing", "c-1")
	if tg.PausedReason != "channel_conflict" {
		t.Fatalf("expected channel_conflict, got %q", tg.PausedReason)
	}
}

func TestPlan_ExpiringOpenableOrderKept(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+2*3600*1000, nil)}
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a-2")}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, newQuoteStub().set("tpl-2", 90, 98, 100, 102, 105).closure())
	e := entryBy(t, res, "order", "o-1")
	if !e.Expiring || e.Action != "enable_sublet" {
		t.Fatalf("expiring openable order should enable, got expiring=%v action=%v %q", e.Expiring, e.Action, e.Reason)
	}
}

func TestPlan_NonExpiringNoQualificationNoAction(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "M4A1-S | Guardian", nowMs+48*3600*1000, nil)}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	e := entryBy(t, res, "order", "o-1")
	if e.Action != "none" || e.Expiring {
		t.Fatalf("non-expiring unqualified order: %v expiring=%v", e.Action, e.Expiring)
	}
	if e.Eligible == nil || *e.Eligible {
		t.Fatalf("expected eligible=false, got %v", e.Eligible)
	}
}

func TestPlan_AssetOccupiedByListing(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-9", "tpl-9", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(80))}
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
	res, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}, nil)
	if len(res.Entries) != 1 || res.Entries[0].Kind != "listing" {
		t.Fatalf("expected only listing in preview: %+v", res.Entries)
	}
	targetBy(t, res, "asset", "a-9")
	snap.Inventory = append(snap.Inventory, invItem("another", "tpl-9", "AK-47 | Redline", true))
	res, _ = newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	if len(res.Entries) != 2 || res.Entries[1].AssetID != "another" {
		t.Fatalf("distinct same-name item disappeared: %+v", res.Entries)
	}
}

func TestPlan_DepositPositionAppliesToCategory(t *testing.T) {
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-1", "tpl-1", "蝴蝶刀（★） | 虎牙", true)}
	policies := []model.LeasePolicy{
		*accountPolicy(nil),
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true,
			AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true},
	}
	res, _ := newPlanner().Plan(snap, nil, policies, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e := entryBy(t, res, "asset", "a-1")
	// 参考售价 2000 元，默认 1.2..1.6 倍，中点 2800 元
	if e.DepositFen == nil || *e.DepositFen != 280000 {
		t.Fatalf("expected suggested deposit 280000 fen, got %v", e.DepositFen)
	}
	// 修改账号押金位置后所有类型随之更新
	pol2 := accountPolicy(func(p *model.LeasePolicy) { p.DepositPositionBP = int64p(0) })
	res2, _ := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol2,
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true,
			AuthListNormal: true, AuthRepriceNormal: true, AuthRepriceSublet: true, AuthEnableSublet: true}},
		newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e2 := entryBy(t, res2, "asset", "a-1")
	if e2.DepositFen == nil || *e2.DepositFen != 240000 {
		t.Fatalf("expected updated deposit 240000 fen, got %v", e2.DepositFen)
	}
	// 现有挂单押金不变
	snap3 := completeSnap()
	snap3.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "蝴蝶刀（★） | 虎牙", platform.LeaseChannelNormal, 106, int64p(80))}
	res3, _ := newPlanner().Plan(snap3, nil, []model.LeasePolicy{*pol2, *itemPolicy("a-1")}, newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).closure())
	e3 := entryBy(t, res3, "listing", "c-1")
	if e3.DepositFen == nil || *e3.DepositFen != 10000 {
		t.Fatalf("existing listing deposit must stay 10000, got %v", e3.DepositFen)
	}
}

func TestPlan_SnapshotErrorsRecorded(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(80))}
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*accountPolicy(nil)}, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	_ = fmt.Sprintf("%v", res)
}

func TestManagedQuotesAndAutoListing(t *testing.T) {
	p := newPlanner()
	p.Executing = true
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{listing("own-commodity", "a", "tpl-1", "蝴蝶刀（★） | 虎牙", platform.LeaseChannelNormal, 106, int64p(98))}
	policies := []model.LeasePolicy{*accountPolicy(nil), {AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true}}
	for _, prev := range []model.LeaseTarget{{}, {AutoListed: true, PausedReason: "暂停"}, {AutoListed: true, LastPriceChangeAt: nowMs}} {
		prev.Kind, prev.ExternalID = "listing", "own-commodity"
		_, err := p.Plan(snap, []model.LeaseTarget{prev}, policies, func(platform.QuoteKey) ([]platform.Quote, bool) {
			t.Fatal("ineligible listing queried market")
			return nil, false
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	prev := []model.LeaseTarget{{Kind: "listing", ExternalID: "own-commodity", AssetID: "a", AutoListed: true}}
	res, err := p.Plan(snap, prev, policies, func(platform.QuoteKey) ([]platform.Quote, bool) { return mockQuotes(90, 98, 100, 102, 105), true })
	if err != nil || res.Entries[0].Action != "reprice" {
		t.Fatalf("automatic listing: %+v %v", res, err)
	}
	snap.Listings = nil
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a", "tpl-1", "蝴蝶刀（★） | 虎牙", true)}
	res, err = p.Plan(snap, prev, policies, nil)
	if err != nil || res.Entries[0].PausedReason == "" {
		t.Fatalf("manual delisting lost: %+v %v", res, err)
	}
}

func TestRatioFloorAndNameRules(t *testing.T) {
	snap := completeSnap()
	p := accountPolicy(func(p *model.LeasePolicy) {
		p.MinDailyRentFen, p.MaxDailyRentFen = 0, 0
		p.MinRentBP = 10
		p.PricingMode = model.LeasePricingLowestMinusOne
		p.IncludeNames = "AWP*\nM4A1-S*印花集*"
		p.ExcludeNames = "二西莫夫\n*红线*"
	})
	for i, name := range []string{"AWP | 渐变之色", "AWP | 渐变之色", "AWP | 二西莫夫", "AWP | 红线", "M4A1-S | 印花集 (崭新出厂)", "AK-47 | 狩猎网格", "AWP | 无价格"} {
		it := invItem(fmt.Sprint(i), "tpl", name, true)
		it.MarkPrice = []int64{200000, 300001, 200000, 200000, 100000, 100000, 0}[i]
		snap.Inventory = append(snap.Inventory, it)
	}
	q := newQuoteStub().set("tpl", 150)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*p, *itemPolicy("2")}, q.closure())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{200, 301, 0, 0, 149, 0, 0} {
		e := entryBy(t, res, "asset", fmt.Sprint(i))
		if want == 0 {
			if e.Action != "none" || e.Reason == "" {
				t.Errorf("should skip: %+v", e)
			}
		} else if e.Action != "list_asset" || e.SuggestedShortFen == nil || *e.SuggestedShortFen != want || e.SuggestedLongFen == nil || *e.SuggestedLongFen < e.RentFloorFen {
			t.Errorf("want %d: %+v", want, e)
		}
	}
	if q.calls["tpl"] != 1 {
		t.Fatal("same market fetched twice")
	}
}

func TestListingRatioOverridesLowQuote(t *testing.T) {
	snap := completeSnap()
	l := listing("own", "a1", "tpl", "AWP", platform.LeaseChannelNormal, 210, int64p(205))
	l.ReferencePrice = 200000
	snap.Listings = []platform.LeaseListing{l}
	p := accountPolicy(func(p *model.LeasePolicy) { p.MinRentBP = 10; p.PricingMode = model.LeasePricingLowestMinusOne })
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*p, *itemPolicy("a1")}, newQuoteStub().set("tpl", 175).closure())
	if err != nil {
		t.Fatal(err)
	}
	e := res.Entries[0]
	if e.Action != "reprice" || e.RentFloorFen != 200 || *e.SuggestedShortFen != 200 || *e.SuggestedLongFen != 200 {
		t.Fatalf("wrong floor: %+v", e)
	}
}

func TestListingFloorAndIncompleteTerms(t *testing.T) {
	snap := completeSnap()
	l := listing("c", "a", "t", "爪子刀", platform.LeaseChannelNormal, 424, int64p(399))
	l.ReferencePrice = 344900
	snap.Listings = []platform.LeaseListing{l}
	p := accountPolicy(nil)
	for _, tc := range []struct{ bp, fixed, want int64 }{{1, 0, 35}, {10, 0, 345}, {10, 400, 400}} {
		p.MinRentBP, p.MinDailyRentFen = tc.bp, tc.fixed
		result, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*p}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := entryBy(t, result, "listing", "c").RentFloorFen; got != tc.want {
			t.Fatalf("bp=%d fixed=%d got %d", tc.bp, tc.fixed, got)
		}
	}
	snap.Listings[0].MissingDeposit = true
	result, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*p, *itemPolicy("a")}, newQuoteStub().set("t", 390, 391, 392, 393, 394).closure())
	if err != nil {
		t.Fatal(err)
	}
	e := entryBy(t, result, "listing", "c")
	if e.Action != "none" || e.DepositFen != nil || e.CurrentShortFen == nil || e.SuggestedShortFen != nil || e.Reason == "" {
		t.Fatalf("incomplete terms %+v", e)
	}
}

func TestKnifeCategoryWithoutPlatformLeaseFlag(t *testing.T) {
	snap := completeSnap()
	for i, name := range []string{"骷髅匕首（★） | 人工染色", "蝴蝶刀（★） | 自动化"} {
		it := invItem(fmt.Sprint(i), "tpl", name, false)
		it.LeaseFlagMissing = true
		snap.Inventory = append(snap.Inventory, it)
	}
	policies := []model.LeasePolicy{*accountPolicy(nil), {AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true}}
	for _, mode := range []string{model.LeaseModePreview, model.LeaseModeSimulation, model.LeaseModeManaged} {
		policies[0].Mode = mode
		planner := newPlanner()
		planner.Executing = mode != model.LeaseModePreview
		result, err := planner.Plan(snap, nil, policies, newQuoteStub().set("tpl", 90, 98, 100, 102, 105).closure())
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range snap.Inventory {
			e := entryBy(t, result, "asset", it.AssetID)
			if mode == model.LeaseModeManaged {
				if e.Action != "none" || e.Reason != "平台未返回可租资格" {
					t.Errorf("unexpected live action: %+v", e)
				}
			} else if e.Category != "knife" || e.Action != "list_asset" || e.SuggestedShortFen == nil {
				t.Errorf("%s: %+v", mode, e)
			}
		}
	}
	it := snap.Inventory[0]
	it.Category = "knife"
	it.AssetStatus = 2
	if inventoryBlock(it, true, nowMs) == "" {
		t.Fatal("ignored occupied status")
	}
	it.AssetStatus = 0
	it.Tradable = false
	if inventoryBlock(it, true, nowMs) == "" {
		t.Fatal("ignored trade restriction")
	}
	it.Tradable = true
	it.LeaseFlagMissing = false
	if inventoryBlock(it, true, nowMs) == "" {
		t.Fatal("ignored explicit denial")
	}
}

func TestSubletSimulationEstimateAndDepositBounds(t *testing.T) {
	snap := completeSnap()
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a-2")}
	snap.SubletCandidates[0].ReferencePrice = 93750
	snap.LeasedOut = []platform.LeaseOrder{order("a-2", "tpl-2", "test", nowMs+3600000, nil)}
	p := accountPolicy(nil)
	p.Mode = model.LeaseModeSimulation
	p.MinRentBP = 10
	p.PricingMode = model.LeasePricingLowestMinusOne
	plan := newPlanner()
	plan.Executing = true
	items := []model.LeasePolicy{*p, *itemPolicy("a-9")}
	it := invItem("a-9", "tpl-2", "test", true)
	it.MarkPrice = 93750
	it.DepositRange = &platform.DepositRange{MinFen: 522360, MaxFen: 696000, OriginFen: 522360}
	snap.Inventory = []platform.LeaseInventoryItem{it}
	q := newQuoteStub().set("tpl-2", 113)
	res, err := plan.Plan(snap, nil, items, q.closure())
	if err != nil {
		t.Fatal(err)
	}
	e := entryBy(t, res, "order", "o-1")
	if e.Action != "enable_sublet" || e.RentFloorFen != 94 || e.SuggestedShortFen == nil || *e.SuggestedShortFen != 112 || e.SuggestedLongFen == nil || *e.SuggestedLongFen != 110 || q.calls["tpl-2"] != 1 {
		t.Fatalf("sublet %+v, calls %v", e, q.calls)
	}
	a := entryBy(t, res, "asset", "a-9")
	if a.Action != "list_asset" || a.DepositFen == nil || *a.DepositFen != 131250 || a.SuggestedShortFen == nil {
		t.Fatalf("unguarded listing %+v", a)
	}
	it.DepositRange.StepFen = 10
	items[0].DepositOverrides = []model.LeaseDepositOverride{{AssetID: "a-9", MinBP: 15000, MaxBP: 20000, PositionBP: 10000}}
	res, err = plan.Plan(snap, nil, items, q.closure())
	if err != nil {
		t.Fatal(err)
	}
	a = entryBy(t, res, "asset", "a-9")
	if a.Action != "list_asset" || a.DepositFen == nil || *a.DepositFen != 187500 {
		t.Fatalf("unexpected deposit %+v", a)
	}
}

func TestMissingListingThenPendingDelivery(t *testing.T) {
	snap := completeSnap()
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a", "tpl-2", "爪子刀（★） | 自动化", true)}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a")}
	prev := []model.LeaseTarget{{Kind: "listing", ExternalID: "c", AssetID: "a"}}
	first, err := newPlanner().Plan(snap, prev, policies, nil)
	if err != nil || len(first.Entries) != 1 || first.Entries[0].DeliveryState != "" || first.Entries[0].PausedReason != "挂单消失，暂停重新上架" || first.Entries[0].Action != "none" {
		t.Fatalf("inventory only: %+v %v", first, err)
	}
	o := order("a", "tpl-2", "爪子刀（★） | 自动化", 0, nil)
	o.PendingDelivery = true
	snap.LeasedOut = []platform.LeaseOrder{o}
	snap.SubletCandidates = []platform.SubletCandidate{candidate("a")}
	second, err := newPlanner().Plan(snap, first.Targets, policies, nil)
	if err != nil || len(second.Entries) != 1 || second.Entries[0].DeliveryState != "" || second.Entries[0].Action != "none" || targetBy(t, second, "asset", "a").PausedReason != "" {
		t.Fatalf("pending: %+v %v", second, err)
	}
	snap.SubletCandidates = nil
	snap.LeasedOut[0].PendingDelivery = false
	uncertain, err := newPlanner().Plan(snap, first.Targets, policies, nil)
	if err != nil || len(uncertain.Entries) != 1 || uncertain.Entries[0].DeliveryState != "" {
		t.Fatalf("uncertain: %+v %v", uncertain, err)
	}
}

// ---------------------------------------------------------------------------
// 按范围定价策略覆盖（免费租/平台限价品类用最低价减一分）
// ---------------------------------------------------------------------------

func templatePricingPolicy(tpl string, overrides func(*model.LeasePolicy)) *model.LeasePolicy {
	p := &model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: tpl,
		Enabled:        true,
		AuthListNormal: true, AuthRepriceNormal: true,
		AuthRepriceSublet: true, AuthEnableSublet: true,
		CoefficientBP: 10000, PricingMode: model.LeasePricingMedian5,
		LongEnabled: true,
	}
	if overrides != nil {
		overrides(p)
	}
	return p
}

func TestPlan_ScopePricingOverride(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "M4A4 | 二西莫夫", platform.LeaseChannelZeroCD, 71, int64p(71)),
		listing("c-2", "a-2", "tpl-2", "AK-47 | 红线", platform.LeaseChannelZeroCD, 106, int64p(98)),
	}
	// tpl-1（免费租品类）用 lowest_minus_one；tpl-2 走账号级 median5
	// 单品行不设置定价字段 → 逐字段继承模板行
	inheritItem := func(asset string) *model.LeasePolicy {
		p := itemPolicy(asset)
		p.PricingMode = ""
		p.CoefficientBP = 0
		return p
	}
	policies := []model.LeasePolicy{
		*accountPolicy(nil),
		*inheritItem("a-1"),
		*itemPolicy("a-2"),
		*templatePricingPolicy("tpl-1", func(p *model.LeasePolicy) {
			p.PricingMode = model.LeasePricingLowestMinusOne
		}),
	}
	q := newQuoteStub()
	// tpl-1 市场：免费租报价 0.69/0.71 + 正常报价 1.50/1.56/1.60
	qs1 := quotesWithShorts(69, 71, 150, 156, 160)
	for i := range qs1 {
		l := qs1[i].ShortDailyRent - 1
		qs1[i].LongDailyRent = &l
		qs1[i].TemplateID = "tpl-1"
		qs1[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs1
	// tpl-2 市场：median5 样本
	qs2 := quotesWithShorts(90, 98, 100, 102, 105)
	for i := range qs2 {
		l := qs2[i].ShortDailyRent - 2
		qs2[i].LongDailyRent = &l
		qs2[i].TemplateID = "tpl-2"
		qs2[i].FetchedAt = nowMs
	}
	q.quotes["tpl-2"] = qs2

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}

	e1 := entryBy(t, res, "listing", "c-1")
	if e1.PricingMode != model.LeasePricingLowestMinusOne {
		t.Fatalf("tpl-1 must use lowest_minus_one, got %q", e1.PricingMode)
	}
	if e1.SuggestedShortFen == nil || *e1.SuggestedShortFen != 68 {
		t.Fatalf("expected 68 (market low 69 minus 1), got %v", e1.SuggestedShortFen)
	}
	if e1.Action != "reprice" {
		t.Fatalf("expected reprice within cap, got %v %q", e1.Action, e1.Reason)
	}

	e2 := entryBy(t, res, "listing", "c-2")
	if e2.PricingMode != model.LeasePricingMedian5 {
		t.Fatalf("tpl-2 must inherit account median5, got %q", e2.PricingMode)
	}
	if e2.SuggestedShortFen == nil || *e2.SuggestedShortFen != 100 {
		t.Fatalf("expected median5 suggestion 100, got %v", e2.SuggestedShortFen)
	}
}

func TestPlan_ScopePricingBoundsOverride(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "M4A4 | 二西莫夫", platform.LeaseChannelZeroCD, 71, nil),
	}
	inheritItem := func(asset string) *model.LeasePolicy {
		p := itemPolicy(asset)
		p.PricingMode = ""
		p.CoefficientBP = 0
		return p
	}
	policies := []model.LeasePolicy{
		*accountPolicy(nil),
		*inheritItem("a-1"),
		*templatePricingPolicy("tpl-1", func(p *model.LeasePolicy) {
			p.PricingMode = model.LeasePricingMedian5
			p.MaxDailyRentFen = 50 // 平台免费租上限 0.50 的等价示例
		}),
	}
	q := newQuoteStub()
	qs := quotesWithShorts(69, 71, 150, 156, 160)
	for i := range qs {
		l := qs[i].ShortDailyRent - 1
		qs[i].LongDailyRent = &l
		qs[i].TemplateID = "tpl-1"
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-1")
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen > 50 {
		t.Fatalf("template max bound must clamp suggestion, got %v", e.SuggestedShortFen)
	}
}

// ---------------------------------------------------------------------------
// 同模板一致定价（避免自己压自己）+ 可交易时间
// ---------------------------------------------------------------------------

func TestPlan_TemplateConsistentPricing(t *testing.T) {
	snap := completeSnap()
	// 同模板两件：64/63 分，组目标 62；63 分那件单独判断会因「变动过小」跳过，
	// 组收敛必须把它一起调下去
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | 红线", platform.LeaseChannelZeroCD, 64, int64p(63)),
		listing("c-2", "a-2", "tpl-1", "AK-47 | 红线", platform.LeaseChannelZeroCD, 63, int64p(62)),
	}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1"), *itemPolicy("a-2")}
	q := newQuoteStub()
	qs := quotesWithShorts(60, 61, 62, 63, 64)
	for i := range qs {
		l := qs[i].ShortDailyRent - 1
		qs[i].LongDailyRent = &l
		qs[i].TemplateID = "tpl-1"
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e1 := entryBy(t, res, "listing", "c-1")
	e2 := entryBy(t, res, "listing", "c-2")
	if e1.Action != "reprice" || e2.Action != "reprice" {
		t.Fatalf("both group members must converge: %v %q / %v %q", e1.Action, e1.Reason, e2.Action, e2.Reason)
	}
	if e1.SuggestedShortFen == nil || e2.SuggestedShortFen == nil ||
		*e1.SuggestedShortFen != 62 || *e2.SuggestedShortFen != 62 {
		t.Fatalf("group members must share the same target price, got %v / %v", e1.SuggestedShortFen, e2.SuggestedShortFen)
	}
}

func TestPlan_TemplateConsistentIgnoresItemPricing(t *testing.T) {
	snap := completeSnap()
	snap.Listings = []platform.LeaseListing{
		listing("c-1", "a-1", "tpl-1", "AK-47 | 红线", platform.LeaseChannelZeroCD, 64, int64p(63)),
		listing("c-2", "a-2", "tpl-1", "AK-47 | 红线", platform.LeaseChannelZeroCD, 64, int64p(63)),
	}
	// a-1 单件覆盖 lowest_minus_one；组内两件时必须忽略单件覆盖，统一账号策略
	itemOverride := itemPolicy("a-1")
	itemOverride.PricingMode = model.LeasePricingLowestMinusOne
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemOverride, *itemPolicy("a-2")}
	q := newQuoteStub()
	qs := quotesWithShorts(60, 61, 62, 63, 64)
	for i := range qs {
		l := qs[i].ShortDailyRent - 1
		qs[i].LongDailyRent = &l
		qs[i].TemplateID = "tpl-1"
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e1 := entryBy(t, res, "listing", "c-1")
	e2 := entryBy(t, res, "listing", "c-2")
	if e1.PricingMode != model.LeasePricingMedian5 || e2.PricingMode != model.LeasePricingMedian5 {
		t.Fatalf("group must ignore item-level pricing override, got %q / %q", e1.PricingMode, e2.PricingMode)
	}
	if e1.SuggestedShortFen == nil || e2.SuggestedShortFen == nil || *e1.SuggestedShortFen != *e2.SuggestedShortFen {
		t.Fatalf("group members must share one target, got %v / %v", e1.SuggestedShortFen, e2.SuggestedShortFen)
	}
}

func TestPlan_TradableCooldownReason(t *testing.T) {
	snap := completeSnap()
	it := invItem("a-9", "tpl-9", "AK-47 | 红线", true)
	it.Tradable = false
	it.TradableAt = nowMs + 36*3600*1000 // 36 小时后可交易
	snap.Inventory = []platform.LeaseInventoryItem{it}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}
	res, err := newPlanner().Plan(snap, nil, policies, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "asset", "a-9")
	if e.Action != "none" || !strings.Contains(e.Reason, "1 天 12 小时") {
		t.Fatalf("expected tradable-cooldown reason with remaining time, got %v %q", e.Action, e.Reason)
	}
	// 未知解锁时间 → 保持原文案
	it2 := it
	it2.TradableAt = 0
	snap2 := completeSnap()
	snap2.Inventory = []platform.LeaseInventoryItem{it2}
	res2, _ := newPlanner().Plan(snap2, nil, policies, nil)
	e2 := entryBy(t, res2, "asset", "a-9")
	if e2.Reason != "库存当前不可交易" {
		t.Fatalf("expected plain reason when unlock time unknown, got %q", e2.Reason)
	}
}

// ---------------------------------------------------------------------------
// 免费租 tag：贴地策略 + 平台封顶
// ---------------------------------------------------------------------------

func TestPlan_FreeRentTagCap(t *testing.T) {
	snap := completeSnap()
	l := listing("c-1", "a-1", "tpl-1", "M4A4 | 二西莫夫", platform.LeaseChannelZeroCD, 71, int64p(71))
	l.FreeRent = true // 平台未给显式上限字段 → 默认封顶 71
	snap.Listings = []platform.LeaseListing{l}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}
	q := newQuoteStub()
	qs := quotesWithShorts(69, 71, 150, 156, 160)
	for i := range qs {
		lv := qs[i].ShortDailyRent - 1
		qs[i].LongDailyRent = &lv
		qs[i].TemplateID = "tpl-1"
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-1")
	if e.PricingMode != model.LeasePricingLowestMinusOne {
		t.Fatalf("free-rent tag must force lowest_minus_one, got %q", e.PricingMode)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen > 71 {
		t.Fatalf("free-rent suggestion must respect 71-fen cap, got %v", e.SuggestedShortFen)
	}
	if *e.SuggestedShortFen != 68 {
		t.Fatalf("expected 68 (market low 69 minus 1), got %v", e.SuggestedShortFen)
	}
}

func TestPlan_FreeRentTagExplicitCapField(t *testing.T) {
	snap := completeSnap()
	l := listing("c-1", "a-1", "tpl-1", "M4A4 | 二西莫夫", platform.LeaseChannelZeroCD, 60, int64p(60))
	l.FreeRent = true
	l.PlatformMaxDailyRentFen = 50 // 平台显式上限 0.50
	snap.Listings = []platform.LeaseListing{l}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1")}
	q := newQuoteStub()
	qs := quotesWithShorts(69, 71, 150, 156, 160)
	for i := range qs {
		lv := qs[i].ShortDailyRent - 1
		qs[i].LongDailyRent = &lv
		qs[i].TemplateID = "tpl-1"
		qs[i].FetchedAt = nowMs
	}
	q.quotes["tpl-1"] = qs

	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-1")
	// 60→50 降幅 16.7% 超 15% → 本轮封顶降至 51（逐步收敛，下一轮再降）；目标仍受平台封顶 50
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 51 {
		t.Fatalf("expected capped step to 51 under platform cap, got %v", e.SuggestedShortFen)
	}
	if !strings.Contains(e.Reason, "本轮先降至") {
		t.Fatalf("expected capped-downcut reason, got %q", e.Reason)
	}
}

func TestPlan_FreeRentTemplateNamePattern(t *testing.T) {
	snap := completeSnap()
	l := listing("c-1", "a-1", "109804", "M4A1消音版 | 渐变之色 (崭新出厂)", platform.LeaseChannelZeroCD, 71, nil)
	l.ReferencePrice = 99450
	l.MaxDays = 8
	snap.Listings = []platform.LeaseListing{l}
	pol := accountPolicy(func(p *model.LeasePolicy) {
		p.MinRentBP = 10
		p.MinDailyRentFen, p.MaxDailyRentFen = 0, 0
		p.LongLeaseDays = 30
		p.IncludeNames = "M4A1消音版 | 渐变之色*"
		p.PricingMode = model.LeasePricingMedian5
	})
	tpl := model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: "M4A1消音版 | 渐变之色*",
		Enabled: true, PricingMode: model.LeasePricingLowestMinusOne, MaxDailyRentFen: 71,
	}
	// Market low 1.01 -> lowest_minus_one 1.00; account ratio floor 1.00
	// (10bp of 994.50) must yield to the scoped free-rent cap 0.71.
	q := newQuoteStub().set("109804", 101)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, tpl}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-1")
	if e.PricingMode != model.LeasePricingLowestMinusOne {
		t.Fatalf("name-pattern template row must apply lowest_minus_one, got %q", e.PricingMode)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 71 {
		t.Fatalf("free-rent cap must produce target 71, got %v (%q; pricing %q)", e.SuggestedShortFen, e.Reason, e.PricingReason)
	}
	if e.Action != "reprice" || e.desiredMaxDays == nil || *e.desiredMaxDays != 30 || e.SuggestedLongFen == nil || *e.SuggestedLongFen != 71 {
		t.Fatalf("extend even at unchanged capped price: %+v", e)
	}
}

func TestPlan_FreeRentTemplateNamePatternOnAssetListing(t *testing.T) {
	snap := completeSnap()
	it := invItem("a-1", "109804", "M4A1消音版 | 渐变之色 (崭新出厂)", true)
	it.MarkPrice = 99450
	snap.Inventory = []platform.LeaseInventoryItem{it}
	pol := accountPolicy(func(p *model.LeasePolicy) {
		p.MinRentBP = 10
		p.MinDailyRentFen, p.MaxDailyRentFen = 0, 0
		p.LongLeaseDays = 30
		p.IncludeNames = "M4A1消音版 | 渐变之色*"
		p.PricingMode = model.LeasePricingMedian5
	})
	tpl := model.LeasePolicy{
		AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: "M4A1消音版 | 渐变之色*",
		Enabled: true, PricingMode: model.LeasePricingLowestMinusOne, MaxDailyRentFen: 71,
	}
	q := newQuoteStub().set("109804", 101)
	res, err := newPlanner().Plan(snap, nil, []model.LeasePolicy{*pol, tpl}, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "asset", "a-1")
	if e.Action != "list_asset" {
		t.Fatalf("asset listing must use free-rent template, got %v %q (pricing %q)", e.Action, e.Reason, e.PricingReason)
	}
	if e.SuggestedShortFen == nil || *e.SuggestedShortFen != 71 {
		t.Fatalf("asset listing must be capped at 71, got %v", e.SuggestedShortFen)
	}
	if e.RentFloorFen != 0 {
		t.Fatalf("ratio floor must yield to scoped cap, got %d", e.RentFloorFen)
	}
}

func TestResolvePolicy_TemplateNamePatternAndExactPriority(t *testing.T) {
	s := TargetScope{AccountID: 1, TemplateID: "109804", Name: "M4A1消音版 | 渐变之色 (崭新出厂)"}
	policies := make([]model.LeasePolicy, 0, 3)
	policies = append(policies,
		*accountPolicy(nil),
		model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: "M4A1消音版 | 渐变之色*", PricingMode: model.LeasePricingLowestMinusOne, MaxDailyRentFen: 71},
	)
	_, scope, matched := ResolvePolicy(policies, s)
	if !matched || scope != model.LeaseScopeTemplate {
		t.Fatalf("name-pattern template row must match, got %q %v", scope, matched)
	}
	cfg := pricingConfigForChain(pricingConfigOf(&policies[0]), policies, s)
	if cfg.PricingMode != model.LeasePricingLowestMinusOne || cfg.MaxDailyRentFen != 71 {
		t.Fatalf("name-pattern template pricing must apply, got %+v", cfg)
	}
	// An exact template ID row wins over a name-pattern row.
	exact := model.LeasePolicy{AccountID: 1, ScopeType: model.LeaseScopeTemplate, ScopeID: "109804", PricingMode: model.LeasePricingMedian5, MaxDailyRentFen: 200}
	policies = append(policies, exact)
	cfg = pricingConfigForChain(pricingConfigOf(&policies[0]), policies, s)
	if cfg.PricingMode != model.LeasePricingMedian5 || cfg.MaxDailyRentFen != 200 {
		t.Fatalf("exact template row must take precedence, got %+v", cfg)
	}
}

func TestPlan_ZeroCDListingManagedByCategoryScope(t *testing.T) {
	snap := completeSnap()
	l := listing("c-zc", "a-zc", "tpl-zc", "M9 刺刀（★） | 致命紫罗兰 (久经沙场)", platform.LeaseChannelZeroCD, 220, nil)
	l.MaxDays = 15
	l.ReferencePrice = 173800
	snap.Listings = []platform.LeaseListing{l}
	policies := []model.LeasePolicy{
		*accountPolicy(func(p *model.LeasePolicy) {
			p.PricingMode = model.LeasePricingLowestMinusOne
			p.LongLeaseDays = 30
		}),
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true},
	}
	q := newQuoteStub().set("tpl-zc", 170, 172, 174, 176, 178)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-zc")
	if e.Action != "reprice" {
		t.Fatalf("zero_cd listing in category scope must be managed, got %v %q (pricing %q)", e.Action, e.Reason, e.PricingReason)
	}
}

func TestPlan_OpenableOrderWithoutTemplateOrQuote(t *testing.T) {
	snap := completeSnap()
	cand := platform.SubletCandidate{OrderID: "o-1", ItemName: "驾驶手套（★） | 王蛇 (久经沙场)"}
	snap.SubletCandidates = []platform.SubletCandidate{cand}
	snap.LeasedOut = []platform.LeaseOrder{
		{OrderID: "o-1", ItemName: "驾驶手套（★） | 王蛇 (久经沙场)", SubletEnabled: boolp(false)},
	}
	policies := []model.LeasePolicy{
		*accountPolicy(nil),
		{AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "gloves", Enabled: true},
	}
	pl := newPlanner()
	pl.Executing = true
	res, err := pl.Plan(snap, nil, policies, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "order", "o-1")
	if e.Action != "enable_sublet" {
		t.Fatalf("eligible order without template/quote must still enable 0CD, got %v %q pricing=%q", e.Action, e.Reason, e.PricingReason)
	}
}

func TestPlan_OpenableOrderSimulationWithoutAssetID(t *testing.T) {
	snap := completeSnap()
	cand := platform.SubletCandidate{OrderID: "o-1", ItemName: "驾驶手套（★） | 王蛇 (久经沙场)"}
	snap.SubletCandidates = []platform.SubletCandidate{cand}
	snap.LeasedOut = []platform.LeaseOrder{
		{OrderID: "o-1", ItemName: "驾驶手套（★） | 王蛇 (久经沙场)", SubletEnabled: boolp(false)},
	}
	pol := accountPolicy(func(p *model.LeasePolicy) { p.Mode = model.LeaseModeSimulation })
	policies := []model.LeasePolicy{*pol, {AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "gloves", Enabled: true}}
	pl := newPlanner()
	pl.Executing = true
	res, err := pl.Plan(snap, nil, policies, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "order", "o-1")
	if e.Action != "enable_sublet" {
		t.Fatalf("simulation without asset id must still mark enable_sublet, got %v %q", e.Action, e.Reason)
	}
}

func TestPlan_ZeroCDExtendAndSetMissingLongRent(t *testing.T) {
	snap := completeSnap()
	l := listing("c-zc", "a-zc", "tpl-zc", "M9 刺刀（★） | 致命紫罗兰 (久经沙场)", platform.LeaseChannelZeroCD, 220, nil)
	l.MaxDays = 15
	l.ReferencePrice = 173800
	snap.Listings = []platform.LeaseListing{l}
	pol := accountPolicy(func(p *model.LeasePolicy) {
		p.PricingMode = model.LeasePricingLowestMinusOne
		p.LongLeaseDays = 30
	})
	policies := []model.LeasePolicy{*pol, {AccountID: 1, ScopeType: model.LeaseScopeCategory, ScopeID: "knife", Enabled: true}}
	q := newQuoteStub().set("tpl-zc", 170, 172, 174, 176, 178)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	e := entryBy(t, res, "listing", "c-zc")
	if e.Action != "reprice" || *e.MaxDays != 15 || e.desiredMaxDays == nil || *e.desiredMaxDays != 30 ||
		e.SuggestedLongFen == nil || *e.SuggestedLongFen != 167 || *e.SuggestedShortFen != 187 {
		t.Fatalf("extend and set long rent while retaining short rent cut limit: %+v", e)
	}
}

func TestPlan_ExpiringZeroCDListingAndInlineOption(t *testing.T) {
	snap := completeSnap()
	listing := listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelZeroCD, 106, int64p(98))
	listing.SoonDue = true
	snap.Listings = []platform.LeaseListing{listing}
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-1"), *itemPolicy("a-9")}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105).set("tpl-9", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	le := entryBy(t, res, "listing", "c-1")
	if le.Action != "reprice" || !le.Expiring || !le.EnableZeroCD {
		t.Fatalf("expiring 0CD listing: %+v", le)
	}
	ae := entryBy(t, res, "asset", "a-9")
	if ae.Action != "list_asset" || !ae.EnableZeroCD {
		t.Fatalf("asset listing should carry inline 0CD: %+v", ae)
	}
	off := *accountPolicy(func(p *model.LeasePolicy) { p.AuthEnableSublet = false })
	policies[0] = off
	res, err = newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan with 0CD off: %v", err)
	}
	if entryBy(t, res, "listing", "c-1").EnableZeroCD || entryBy(t, res, "asset", "a-9").EnableZeroCD {
		t.Fatal("0CD must stay off when the account switch is disabled")
	}
}

func TestPlan_ExpiringNormalChannelUsesSubletAuth(t *testing.T) {
	snap := completeSnap()
	listing := listing("c-1", "a-1", "tpl-1", "AK-47 | Redline", platform.LeaseChannelNormal, 106, int64p(98))
	listing.SoonDue = true
	snap.Listings = []platform.LeaseListing{listing}
	pol := accountPolicy(func(p *model.LeasePolicy) {
		p.AuthRepriceNormal = false
		p.AuthRepriceSublet = true
		p.AuthEnableSublet = false
	})
	policies := []model.LeasePolicy{*pol, *itemPolicy("a-1")}
	q := newQuoteStub().set("tpl-1", 90, 98, 100, 102, 105)
	res, err := newPlanner().Plan(snap, nil, policies, q.closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	le := entryBy(t, res, "listing", "c-1")
	if le.Action != "reprice" || !le.Expiring || le.EnableZeroCD {
		t.Fatalf("expiring normal listing with sublet auth: %+v", le)
	}
}

func TestPlan_SubletPendingDelivery(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", SubletPendingDelivery: true, PendingDelivery: true}}
	policies := []model.LeasePolicy{*accountPolicy(nil)}
	res, err := newPlanner().Plan(snap, nil, policies, nil)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	oe := entryBy(t, res, "order", "o-1")
	if oe.DeliveryState != "sublet_pending" || oe.Action != "urge_delivery" || !strings.Contains(oe.Reason, "自动催发货") {
		t.Fatalf("sublet pending order: %+v", oe)
	}
}

func TestPlan_SubletPendingUrgeInterval(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{{OrderID: "o-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", SubletPendingDelivery: true, PendingDelivery: true}}
	pol := *accountPolicy(nil)
	pol.UrgeIntervalMinutes = 60
	for _, tc := range []struct {
		name        string
		lastUrgeAt  int64
		intervalMin int64
		wantAction  string
	}{
		{"never urged", 0, 60, "urge_delivery"},
		{"within default interval", nowMs - 30*60*1000, 60, "none"},
		{"after default interval", nowMs - 61*60*1000, 60, "urge_delivery"},
		{"custom 31m boundary blocks at 30m", nowMs - 30*60*1000, 31, "none"},
		{"custom 31m allows at 31m", nowMs - 31*60*1000, 31, "urge_delivery"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pol.UrgeIntervalMinutes = tc.intervalMin
			prev := []model.LeaseTarget{{AccountID: 1, Kind: "order", ExternalID: "o-1", LastUrgeAt: tc.lastUrgeAt}}
			res, err := newPlanner().Plan(snap, prev, []model.LeasePolicy{pol}, nil)
			if err != nil {
				t.Fatalf("Plan: %v", err)
			}
			oe := entryBy(t, res, "order", "o-1")
			if oe.Action != tc.wantAction {
				t.Fatalf("action=%s reason=%s, want %s", oe.Action, oe.Reason, tc.wantAction)
			}
		})
	}
	t.Run("manual pause blocks auto urge", func(t *testing.T) {
		prev := []model.LeaseTarget{{AccountID: 1, Kind: "order", ExternalID: "o-1", PausedReason: "用户手动暂停"}}
		res, err := newPlanner().Plan(snap, prev, []model.LeasePolicy{pol}, nil)
		if err != nil {
			t.Fatalf("Plan: %v", err)
		}
		oe := entryBy(t, res, "order", "o-1")
		if oe.Action != "none" || oe.Reason != "用户手动暂停" {
			t.Fatalf("manually paused order must not auto urge: %+v", oe)
		}
	})
}

func TestPlan_SoonDueIncompleteBlocksNewListingAndKeepsTarget(t *testing.T) {
	snap := completeSnap()
	snap.Complete[platform.LeaseSourceSoonDue] = false
	snap.Inventory = []platform.LeaseInventoryItem{invItem("a-9", "tpl-9", "AK-47 | Redline", true)}
	policies := []model.LeasePolicy{*accountPolicy(nil), *itemPolicy("a-9")}
	prev := []model.LeaseTarget{{AccountID: 1, Kind: "listing", ExternalID: "c-due", AssetID: "a-due", TemplateID: "tpl-due"}}
	res, err := newPlanner().Plan(snap, prev, policies, newQuoteStub().set("tpl-9", 90, 98, 100, 102, 105).closure())
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	ae := entryBy(t, res, "asset", "a-9")
	if ae.Action != "none" || ae.Reason != "snapshot_incomplete:soon_due" {
		t.Fatalf("soon-due incomplete must block new listing: %+v", ae)
	}
	if targetBy(t, res, "listing", "c-due").PausedReason == "gone" {
		t.Fatal("listing target must not be marked gone while soon-due source is incomplete")
	}
}

func TestLeaseTrendMatchedOrders(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{
		{OrderID: "1", ReferencePrice: 100000, DailyRentFen: int64p(120)},
		{OrderID: "2", ReferencePrice: 50000},
		{OrderID: "3", DailyRentFen: int64p(40)},
		{OrderID: "4", PendingDelivery: true, DailyRentFen: int64p(200)},
	}
	p := leaseTrendPoint(1, snap)
	if p.Orders != 3 || p.RentFen != 160 || p.ValueFen != 150000 || p.MatchedCount != 1 || p.Permille == nil || *p.Permille != 1.2 {
		t.Fatalf("%+v", p)
	}
}

func TestLeaseTrendUsesPlatformSummary(t *testing.T) {
	snap := completeSnap()
	snap.LeasedOut = []platform.LeaseOrder{{OrderID: "1", DailyRentFen: int64p(1)}}
	snap.LeasedOutSummary = &platform.LeaseOrderSummary{Orders: 2, RentFen: 120, ValueFen: 12345}
	p := leaseTrendPoint(1, snap)
	if p.Orders != 2 || p.RentCount != 2 || p.ValueCount != 2 || p.MatchedCount != 2 ||
		p.RentFen != 120 || p.ValueFen != 12345 ||
		p.Permille == nil || *p.Permille != 1000*float64(120)/float64(12345) {
		t.Fatalf("%+v", p)
	}
}

func TestPlan_SameTemplateAssetRatiosAndRepeatedCuts(t *testing.T) {
	snap := completeSnap()
	for _, id := range []string{"a", "b"} {
		l := listing("own-"+id, id, "tpl", "蝴蝶刀", platform.LeaseChannelZeroCD, 957, int64p(957))
		l.ReferencePrice = 970000
		snap.Listings = append(snap.Listings, l)
	}
	p := accountPolicy(nil)
	p.MinRentBP = 8
	p.RentRatioOverrides = map[string]int64{"a": 5}
	q := newQuoteStub().set("tpl", 400, 401, 402, 403, 404)
	policies := []model.LeasePolicy{*p, *itemPolicy("a"), *itemPolicy("b")}
	prev := []model.LeaseTarget{{Kind: "listing", ExternalID: "own-a", FirstConfirmedPrice: 957, FirstConfirmedAt: nowMs - 1}}
	for _, tc := range []struct{ current, limit, a, b int64 }{{957, 0, 814, 814}, {814, 1500, 692, 776}, {814, 500, 774, 776}, {500, 1500, 485, 776}} {
		policies[0].MaxChangeBP = tc.limit
		for i := range snap.Listings {
			snap.Listings[i].ShortDailyRent = tc.current
			snap.Listings[i].LongDailyRent = int64p(tc.current)
		}
		q.calls["tpl"] = 0
		result, err := newPlanner().Plan(snap, prev, policies, q.closure())
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []struct {
			id           string
			floor, price int64
		}{{"a", 485, tc.a}, {"b", 776, tc.b}} {
			e := entryBy(t, result, "listing", "own-"+want.id)
			if e.RentFloorFen != want.floor || e.Action != "reprice" || *e.SuggestedShortFen != want.price || *e.SuggestedLongFen != want.price {
				t.Fatalf("%+v want %+v got %+v", tc, want, e)
			}
		}
		if q.calls["tpl"] != 1 {
			t.Fatal("expected a single market fetch")
		}
	}
}

func TestSubletTermExtensionGuards(t *testing.T) {
	for _, tc := range []struct {
		name          string
		channel       platform.LeaseChannel
		enabled       bool
		days, maxDays int64
		cooling       bool
	}{
		{"normal", platform.LeaseChannelNormal, true, 15, 30, false},
		{"disabled", platform.LeaseChannelZeroCD, false, 15, 30, false},
		{"longer", platform.LeaseChannelZeroCD, true, 60, 30, false},
		{"short policy", platform.LeaseChannelZeroCD, true, 8, 15, false},
		{"unknown days", platform.LeaseChannelZeroCD, true, 0, 30, false},
		{"cooldown", platform.LeaseChannelZeroCD, true, 15, 30, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultPricingConfig()
			cfg.LongEnabled, cfg.LongLeaseDays = tc.enabled, 30
			l := listing("c", "a", "tpl", "knife", tc.channel, 100, nil)
			l.MaxDays = tc.days
			prev := &model.LeaseTarget{}
			if tc.cooling {
				prev.LastPriceChangeAt = nowMs - 100
			}
			entry := PlanEntry{}
			action, _ := newPlanner().decideListingReprice(&entry, l, prev, suggestion{Short: 110, Long: int64p(90)}, cfg, nowMs, tc.maxDays)
			if entry.desiredMaxDays != nil || (tc.cooling && action != "none") {
				t.Fatalf("unexpected extension: %s %+v", action, entry)
			}
		})
	}
}
