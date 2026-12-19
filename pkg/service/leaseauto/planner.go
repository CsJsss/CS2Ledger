package leaseauto

import (
	"fmt"
	"strings"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// TargetScope identifies the scope keys used for policy resolution.
type TargetScope struct {
	Name       string
	AccountID  uint
	AssetID    string
	TemplateID string
	Category   string
}

// templateScopeMatch reports whether one template scope row matches the
// target. Numeric scope IDs are platform template IDs and match exactly;
// other values are item-name rules (plain substrings or * wildcards), which
// lets template/free-rent rows be authored as e.g. "M4A1消音版 | 渐变之色*".
func templateScopeMatch(scopeID string, s TargetScope) (matched, exact bool) {
	if s.TemplateID != "" && scopeID == s.TemplateID {
		return true, true
	}
	if scopeID == "" || isDigits(scopeID) {
		return false, false
	}
	return matchNames(scopeID, s.Name), false
}

func isDigits(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ResolvePolicy resolves the effective policy: exclude > item > template >
// category > account. An exclude hit returns ok=false with the exclude row.
func ResolvePolicy(policies []model.LeasePolicy, s TargetScope) (model.LeasePolicy, string, bool) {
	var excl, item, tpl, tplName, cat, acc *model.LeasePolicy
	for i := range policies {
		p := &policies[i]
		if p.AccountID != s.AccountID && p.AccountID != 0 {
			continue
		}
		switch p.ScopeType {
		case model.LeaseScopeExclude:
			if (s.AssetID != "" && p.ScopeID == s.AssetID) ||
				(s.TemplateID != "" && p.ScopeID == s.TemplateID) {
				excl = p
			}
		case model.LeaseScopeItem:
			if s.AssetID != "" && p.ScopeID == s.AssetID {
				item = p
			}
		case model.LeaseScopeTemplate:
			if matched, exact := templateScopeMatch(p.ScopeID, s); matched {
				if exact {
					tpl = p
				} else {
					tplName = p
				}
			}
		case model.LeaseScopeCategory:
			if s.Category != "" && p.ScopeID == s.Category {
				cat = p
			}
		case model.LeaseScopeAccount:
			if p.ScopeID == "" {
				acc = p
			}
		}
	}
	if tpl == nil {
		tpl = tplName
	}
	if acc != nil && matchNames(acc.ExcludeNames, s.Name) {
		return *acc, model.LeaseScopeExclude, false
	}
	if excl != nil {
		return *excl, excl.ScopeType, false
	}
	if item != nil {
		return *item, item.ScopeType, true
	}
	if tpl != nil {
		return *tpl, tpl.ScopeType, true
	}
	if cat != nil {
		return *cat, cat.ScopeType, true
	}
	if acc != nil {
		if matchNames(acc.IncludeNames, s.Name) {
			return *acc, "name", true
		}
		return *acc, acc.ScopeType, true
	}
	return model.LeasePolicy{}, "", false
}

func accountPolicyOf(policies []model.LeasePolicy) *model.LeasePolicy {
	for i := range policies {
		if policies[i].ScopeType == model.LeaseScopeAccount && policies[i].ScopeID == "" {
			return &policies[i]
		}
	}
	return nil
}

// PlanEntry is the per-object decision for one round.
type PlanEntry struct {
	EnableZeroCD      bool
	DeliveryState     string // pending: explicit order status, check: missing listing without a matched order
	ReferenceFen      int64
	RentFloorFen      int64
	revision          int64
	Kind              string // listing|order|asset
	ExternalID        string
	ItemName          string
	AssetID           string
	TemplateID        string
	Eligible          *bool // nil 资格未知
	Expiring          bool
	ExpiresAt         int64
	DepositFen        *int64
	MaxDays           *int64
	CanSell           bool
	CompensationType  *int64
	Category          string
	PricingMode       string
	DepositRange      *platform.DepositRange
	MarketLowShortFen *int64
	MarketLowLongFen  *int64
	QuotedAt          int64
	PricingReason     string // 无法报价的原因，独立于动作原因
	Channel           platform.LeaseChannel
	Action            string // reprice|enable_sublet|list_asset|manual_review|none
	Reason            string
	OutOfScope        bool // not included by policy scope (not an error)
	skipFamily        bool // none-action skip caused by cooldown or small delta
	CurrentShortFen   *int64
	CurrentLongFen    *int64
	SuggestedShortFen *int64
	SuggestedLongFen  *int64
	NextCheckAt       int64
	PausedReason      string
}

// PlanResult is one round's entries plus the target upsert set.
type PlanResult struct {
	Entries []PlanEntry
	Targets []model.LeaseTarget
}

// Planner is the pure decision function (design §3 table).
type Planner struct {
	Executing        bool
	Now              int64 // unix ms
	ExpiringWindowMs int64 // 24*60*60*1000
}

// autoPauseReasons are pause reasons the planner sets itself; they are
// released when a complete snapshot proves the cause gone. Any other
// paused_reason is a manual pause and is only released by the user.
var autoPauseReasons = map[string]bool{
	"gone":              true,
	"waiting_commodity": true,
	"asset_conflict":    true,
	"channel_conflict":  true,
}

func isManualPause(reason string) bool {
	return reason != "" && !autoPauseReasons[reason]
}

func targetKey(kind, ext string) string { return kind + ":" + ext }

// optionalSourceComplete treats a missing key (older snapshots/tests) as
// complete, while an explicit false keeps optional-source absence unknown.
func optionalSourceComplete(complete map[platform.LeaseSource]bool, source platform.LeaseSource) bool {
	if complete == nil {
		return true
	}
	if v, ok := complete[source]; ok {
		return v
	}
	return true
}

// Plan produces per-object entries and the target upsert set. quote is the
// per-round quote source; identical QuoteKeys are only fetched once.
func (p *Planner) Plan(snap platform.LeaseSnapshot, prev []model.LeaseTarget, policies []model.LeasePolicy,
	quote func(platform.QuoteKey) ([]platform.Quote, bool)) (PlanResult, error) {

	now := p.Now
	window := p.ExpiringWindowMs
	if window <= 0 {
		window = model.LeaseExpiringWindowMs
	}
	acc := accountPolicyOf(policies)
	enabled := acc != nil && acc.Enabled
	simulation := enabled && acc.Mode == model.LeaseModeSimulation
	complete := snap.Complete

	// per-round quote cache: same market fetched once
	var quoteFn func(platform.QuoteKey) ([]platform.Quote, bool)
	if quote != nil {
		cache := map[platform.QuoteKey][]platform.Quote{}
		okCache := map[platform.QuoteKey]bool{}
		quoteFn = func(k platform.QuoteKey) ([]platform.Quote, bool) {
			if _, hit := okCache[k]; hit {
				return cache[k], okCache[k]
			}
			qs, ok := quote(k)
			cache[k], okCache[k] = qs, ok
			return qs, ok
		}
	}

	// own listings for quote exclusion
	own := map[string]bool{}
	for _, l := range snap.Listings {
		if l.CommodityID != "" {
			own[l.CommodityID] = true
		}
	}

	loc := policyLocation(acc)
	dayStart := dayStartOf(now, loc)
	cfg := pricingConfigOf(acc)
	overrides := map[string]model.LeaseDepositOverride{}
	if acc != nil {
		for _, rule := range acc.DepositOverrides {
			overrides[rule.AssetID] = rule
		}
	}

	prevByKey := map[string]*model.LeaseTarget{}
	for i := range prev {
		prevByKey[targetKey(prev[i].Kind, prev[i].ExternalID)] = &prev[i]
	}

	res := PlanResult{}
	produced := map[string]bool{}

	// ---------------------------------------------------------------
	// listings (dedupe by CommodityID, lease channel first)
	// ---------------------------------------------------------------
	type listingRec struct {
		l               platform.LeaseListing
		channelConflict bool
	}
	recs := []listingRec{}
	idxByCommodity := map[string]int{}
	for _, l := range snap.Listings {
		if l.CommodityID == "" {
			continue
		}
		if i, ok := idxByCommodity[l.CommodityID]; ok {
			if recs[i].l.Channel != l.Channel && !consistentListing(recs[i].l, l) {
				recs[i].channelConflict = true
			}
			continue
		}
		idxByCommodity[l.CommodityID] = len(recs)
		recs = append(recs, listingRec{l: l})
	}
	conflictByIndex := map[int]bool{}
	assetIdx := map[string][]int{}
	for i := range recs {
		if recs[i].l.AssetID != "" {
			assetIdx[recs[i].l.AssetID] = append(assetIdx[recs[i].l.AssetID], i)
		}
	}
	for _, idxs := range assetIdx {
		if len(idxs) > 1 {
			for _, i := range idxs {
				conflictByIndex[i] = true
			}
		}
	}

	// order indexes and asset links
	ordersByID := map[string]platform.LeaseOrder{}
	candByID := map[string]platform.SubletCandidate{}
	orderIDOrder := []string{}
	orderSeen := map[string]bool{}
	for _, o := range snap.LeasedOut {
		if !orderSeen[o.OrderID] {
			orderSeen[o.OrderID] = true
			orderIDOrder = append(orderIDOrder, o.OrderID)
		}
		ordersByID[o.OrderID] = o
	}
	for _, c := range snap.SubletCandidates {
		if !orderSeen[c.OrderID] {
			orderSeen[c.OrderID] = true
			orderIDOrder = append(orderIDOrder, c.OrderID)
		}
		candByID[c.OrderID] = c
	}
	listingByAsset := map[string][]platform.LeaseListing{}
	for _, l := range snap.Listings {
		if l.AssetID != "" {
			listingByAsset[l.AssetID] = append(listingByAsset[l.AssetID], l)
		}
	}
	orderByAsset := map[string][]string{}
	for _, o := range snap.LeasedOut {
		if o.AssetID != "" {
			orderByAsset[o.AssetID] = append(orderByAsset[o.AssetID], o.OrderID)
		}
	}
	// order → commodity link: unique, non-empty asset match
	orderLinkCommodity := map[string]string{}
	for oid, o := range ordersByID {
		if o.AssetID != "" && len(listingByAsset[o.AssetID]) == 1 {
			orderLinkCommodity[oid] = listingByAsset[o.AssetID][0].CommodityID
		}
	}

	// 同模板多件挂单：整组用模板级定价配置（忽略单件覆盖），共享同一建议价，
	// 保证组内价格一致，避免自己压自己。
	groupByTpl := map[string][]int{}
	for i := range recs {
		groupByTpl[recs[i].l.TemplateID] = append(groupByTpl[recs[i].l.TemplateID], i)
	}
	groups := map[string]*listingGroup{}
	for tpl, idxs := range groupByTpl {
		if len(idxs) < 2 {
			continue
		}
		first := recs[idxs[0]].l
		groups[tpl] = &listingGroup{
			cfg: pricingConfigForChain(cfg, policies, TargetScope{Name: first.ItemName, AccountID: accountIDOr(acc), TemplateID: tpl, Category: first.Category}),
		}
	}

	for i := range recs {
		l := recs[i].l
		prevT := prevByKey[targetKey("listing", l.CommodityID)]

		e := PlanEntry{
			Kind: "listing", ExternalID: l.CommodityID, Expiring: l.SoonDue, EnableZeroCD: acc.AuthEnableSublet,
			ItemName: l.ItemName, AssetID: l.AssetID, TemplateID: l.TemplateID,
			Category: l.Category, Channel: l.Channel,
			CurrentShortFen: int64p(l.ShortDailyRent),
			DepositFen:      int64p(l.Deposit), MaxDays: int64p(l.MaxDays),
			CanSell: l.CanSell,
		}
		if l.MissingShortRent {
			e.CurrentShortFen = nil
		}
		if l.MissingDeposit {
			e.DepositFen = nil
		}
		if l.LongDailyRent != nil {
			e.CurrentLongFen = int64p(*l.LongDailyRent)
		}
		if l.Category == "" {
			e.Category = platform.LeaseCategory(l.ItemName)
		}

		pauseReason := ""
		if recs[i].channelConflict {
			pauseReason = "channel_conflict"
		}
		if conflictByIndex[i] {
			pauseReason = "asset_conflict"
		}
		if prevT != nil && isManualPause(prevT.PausedReason) {
			pauseReason = prevT.PausedReason
		}
		e.PausedReason = pauseReason

		_, scope, matched := ResolvePolicy(policies, TargetScope{Name: l.ItemName, AccountID: acc.AccountID, AssetID: l.AssetID, TemplateID: l.TemplateID, Category: e.Category})
		// 范围行可逐字段覆盖定价策略与上下限（免费租等平台限价品类），未设置则继承账号行
		scopeCfg := pricingConfigForChain(cfg, policies, TargetScope{Name: l.ItemName, AccountID: acc.AccountID, AssetID: l.AssetID, TemplateID: l.TemplateID, Category: e.Category})
		if gp, ok := groups[l.TemplateID]; ok {
			scopeCfg = gp.cfg
		}
		// 免费租 tag：强制贴地策略并封顶平台上限（缺省 0.71）
		if l.FreeRent {
			capFen := l.PlatformMaxDailyRentFen
			if capFen <= 0 {
				capFen = model.LeaseFreeRentCapFen
			}
			scopeCfg = applyPricingModeDefaults(scopeCfg, LeasePricingLowestMinusOne)
			if scopeCfg.MaxDailyRentFen == 0 || scopeCfg.MaxDailyRentFen > capFen {
				scopeCfg.MaxDailyRentFen = capFen
			}
			scopeCfg.ScopedMaxCap = true
		}
		itemCfg, pricingErr := itemPricing(scopeCfg, acc, l.ReferencePrice, &e)
		if l.FreeRent && pricingErr == "" && itemCfg.MinDailyRentFen > itemCfg.MaxDailyRentFen {
			pricingErr = "免费租上限低于日租底价"
		}
		e.PricingMode = itemCfg.PricingMode

		// 转租挂单（zero_cd）与临期 0CD 挂单由账号级「转租挂单自动调价」授权托管，
		// 范围命中即可；普通历史挂单仍需单件策略明确选中。
		selected := matched && (scope == model.LeaseScopeItem ||
			(scope != model.LeaseScopeAccount && (l.Channel == platform.LeaseChannelZeroCD || l.SoonDue || (prevT != nil && prevT.AutoListed && l.Channel == platform.LeaseChannelNormal))))
		authorized := l.Channel == platform.LeaseChannelNormal && (acc.AuthRepriceNormal || (l.SoonDue && acc.AuthRepriceSublet)) ||
			l.Channel == platform.LeaseChannelZeroCD && acc.AuthRepriceSublet
		if !l.MissingTerms() && prevT != nil && prevT.LastConfirmedPrice > 0 && pauseReason == "" && (prevT.LastConfirmedPrice != l.ShortDailyRent || !platform.SameOptionalInt64(prevT.LastConfirmedLongPrice, l.LongDailyRent)) {
			pauseReason = manualOverrideReason
			e.PausedReason = pauseReason
		}
		e.Action = "none"
		switch {
		case !enabled:
			e.Reason = "账号未开启"
		case !complete[platform.LeaseSourceListings]:
			e.Reason = "snapshot_incomplete:listings"
		case l.MissingTerms():
			e.Reason = "挂单缺少短租金或押金，跳过调价"
		case pauseReason != "":
			e.Reason = pauseReason
		case scope == model.LeaseScopeExclude:
			e.Reason = "已排除"
		case !selected:
			e.Reason = "未托管"
		case !authorized:
			e.Reason = "未授权"
		case pricingErr != "":
			e.Reason = pricingErr
		case p.Executing && prevT != nil && prevT.LastPriceChangeAt > 0 && now-prevT.LastPriceChangeAt < cfg.CooldownMs:
			e.Reason = "调价冷却中"
		}
		estimateSublet := simulation && l.Channel == platform.LeaseChannelZeroCD && (e.Reason == "未托管" || e.Reason == "未授权")
		if estimateSublet && pricingErr != "" {
			e.PricingReason = pricingErr
		}
		if !l.MissingTerms() && pricingErr == "" && (!p.Executing || e.Reason == "" || estimateSublet) {
			sug, reason := p.groupSuggest(groups[l.TemplateID], itemCfg, l.TemplateID, own, quoteFn)
			if sug.OK {
				e.SuggestedShortFen, e.SuggestedLongFen = &sug.Short, sug.Long
				e.MarketLowShortFen, e.MarketLowLongFen = sug.LowShort, sug.LowLong
				e.QuotedAt = sug.FetchedAt
				if e.Reason == "" {
					e.Action, e.Reason = p.decideListingReprice(&e, l, prevT, sug, itemCfg, dayStart, now)
				}
			} else {
				e.PricingReason = reason
				if e.Reason == "" {
					e.Reason = "报价无效"
				}
			}
		}

		tgt := model.LeaseTarget{
			AccountID: accountIDOr(acc), Kind: "listing", ExternalID: l.CommodityID,
			AssetID: l.AssetID, CommodityID: l.CommodityID, TemplateID: l.TemplateID,
			Category: e.Category, Channel: string(l.Channel),
			ObservedAt: now, Fingerprint: fmt.Sprintf("%d/%v", l.ShortDailyRent, l.LongDailyRent),
			PausedReason: pauseReason,
		}
		if prevT != nil {
			preserveConfirmedState(&tgt, prevT)
		}
		if oid, ok := assetOrderLink(l.AssetID, orderByAsset); ok {
			tgt.OrderID = oid
		}
		res.Entries = append(res.Entries, e)
		res.Targets = append(res.Targets, tgt)
		produced[targetKey("listing", l.CommodityID)] = true
	}

	// 组收敛：任一组员执行调价时，同模板其余「变动过小/冷却」的组员同步跟进，
	// 保持组内同价。
	for tpl, gp := range groups {
		if len(groupByTpl[tpl]) < 2 || !gp.sugComputed || !gp.sugOK {
			continue
		}
		anyApply := false
		for _, i := range groupByTpl[tpl] {
			if res.Entries[i].Action == "reprice" {
				anyApply = true
				break
			}
		}
		if !anyApply {
			continue
		}
		for _, i := range groupByTpl[tpl] {
			e := &res.Entries[i]
			if e.Action != "none" || !e.skipFamily {
				continue
			}
			if e.CurrentShortFen != nil && gp.sug.Short == *e.CurrentShortFen {
				continue // 已在组目标价
			}
			e.Action = "reprice"
			e.Reason = "组内价格对齐"
			e.SuggestedShortFen = &gp.sug.Short
			e.SuggestedLongFen = gp.sug.Long
			e.PricingMode = gp.cfg.PricingMode
		}
	}

	// ---------------------------------------------------------------
	// orders (leased-out merged with sublet candidates)
	// ---------------------------------------------------------------
	inventoryByAsset := map[string]platform.LeaseInventoryItem{}
	for _, it := range snap.Inventory {
		if it.AssetID != "" {
			inventoryByAsset[it.AssetID] = it
		}
	}
	for _, oid := range orderIDOrder {
		o, inLeased := ordersByID[oid]
		c, inCand := candByID[oid]
		asset, tpl, name, category := o.AssetID, o.TemplateID, o.ItemName, o.Category
		if asset == "" {
			asset = c.AssetID
		}
		if tpl == "" {
			tpl = c.TemplateID
		}
		if name == "" {
			name = c.ItemName
		}
		if category == "" {
			category = c.Category
		}
		if category == "" {
			category = platform.LeaseCategory(name)
		}
		reference := o.ReferencePrice
		if reference <= 0 {
			reference = c.ReferencePrice
		}
		it, inInventory := inventoryByAsset[asset]
		if inInventory && (tpl == "" || tpl == it.TemplateID) {
			if tpl == "" {
				tpl = it.TemplateID
			}
			if reference <= 0 {
				reference = it.MarkPrice
			}
		}
		prevT := prevByKey[targetKey("order", oid)]

		var eligible *bool
		if inCand {
			eligible = boolp(true)
		} else if complete[platform.LeaseSourceSublet] && complete[platform.LeaseSourceLeasedOut] {
			eligible = boolp(false)
		}

		e := PlanEntry{
			Kind: "order", ExternalID: oid,
			ItemName: name, AssetID: asset, TemplateID: tpl, Category: category,
			Eligible: eligible, ExpiresAt: o.ExpiresAt, PricingMode: cfg.PricingMode,
			MaxDays: int64pOrNil(acc.MaxDays), CompensationType: acc.CompensationType,
		}
		if inLeased && o.ExpiresAt > now {
			e.Expiring = o.ExpiresAt-now <= window
		}

		pauseReason := ""
		if inLeased && o.SubletEnabled != nil && *o.SubletEnabled {
			linked := orderLinkCommodity[oid]
			if complete[platform.LeaseSourceListings] && asset != "" && linked == "" {
				pauseReason = "waiting_commodity"
			}
		}
		if prevT != nil && isManualPause(prevT.PausedReason) {
			pauseReason = prevT.PausedReason
		}
		e.PausedReason = pauseReason
		if e.Expiring {
			e.NextCheckAt = now + model.LeaseExpiringRecheckMs
		}

		// Estimates never set the platform's opening price. Keep the execution
		// gate independent from read-only market estimates.
		_, scope, _ := ResolvePolicy(policies, TargetScope{Name: name, AccountID: acc.AccountID, AssetID: asset, TemplateID: tpl, Category: category})
		canEstimate := !o.PendingDelivery && inCand && pauseReason == "" && scope != model.LeaseScopeExclude && orderLinkCommodity[oid] == "" && (o.SubletEnabled == nil || !*o.SubletEnabled)
		readOnly := !p.Executing || simulation
		verified := enabled && acc.AuthEnableSublet && termsOK(acc) && inLeased &&
			complete[platform.LeaseSourceSublet] && complete[platform.LeaseSourceLeasedOut] && complete[platform.LeaseSourceListings]
		if canEstimate && (readOnly || verified) {
			orderCfg, pricingErr := itemPricing(cfg, acc, reference, &e)
			sug, sugReason := p.suggest(orderCfg, platform.QuoteKey{TemplateID: tpl}, own, quoteFn)
			if pricingErr != "" {
				e.PricingReason = pricingErr
				if !readOnly || reference > 0 {
					sug.OK = false
				} else {
					e.PricingReason += "，仅展示行情试算"
				}
			}
			if sug.OK {
				e.SuggestedShortFen = &sug.Short
				e.SuggestedLongFen = sug.Long
				e.MarketLowShortFen = sug.LowShort
				e.MarketLowLongFen = sug.LowLong
				e.QuotedAt = sug.FetchedAt
			} else if sugReason != "" {
				e.PricingReason = sugReason
			}
		}

		switch {
		case o.SubletPendingDelivery:
			e.DeliveryState = "sublet_pending"
			e.Eligible = boolp(false)
			eligible = e.Eligible
			switch {
			case !enabled:
				e.Action, e.Reason = "none", "账号未开启"
			case !complete[platform.LeaseSourceLeasedOut]:
				e.Action, e.Reason = "none", "snapshot_incomplete:leased_out"
			case isManualPause(pauseReason):
				e.Action, e.Reason = "none", pauseReason
			case scope == model.LeaseScopeExclude:
				e.Action, e.Reason = "none", "已排除"
			case prevT != nil && prevT.LastUrgeAt > 0 && now-prevT.LastUrgeAt < urgeIntervalOf(acc).Milliseconds():
				e.Action, e.Reason = "none", "距上次催发货未满间隔"
			case simulation:
				e.Action, e.Reason = "urge_delivery", "仅模拟自动催发货"
			default:
				e.Action, e.Reason = "urge_delivery", "自动催发货"
			}
		case o.PendingDelivery:
			e.DeliveryState = "pending"
			e.Eligible = boolp(false)
			eligible = e.Eligible
			e.Action, e.Reason = "none", "已下单，请前往悠悠发货"
		case inInventory && inLeased && !inCand && o.ExpiresAt == 0 && len(listingByAsset[asset]) == 0:
			e.DeliveryState = "check"
			e.Action, e.Reason = "none", "已有出租订单，饰品仍在库存，请到悠悠核对发货状态"
		case !enabled:
			e.Action, e.Reason = "none", "账号未开启"
		case pauseReason != "":
			e.Action, e.Reason = "none", pauseReason
		case inCand && (o.SubletEnabled == nil || !*o.SubletEnabled):
			if !complete[platform.LeaseSourceLeasedOut] {
				e.Action, e.Reason = "none", "snapshot_incomplete:leased_out"
			} else if !complete[platform.LeaseSourceListings] {
				e.Action, e.Reason = "none", "snapshot_incomplete:listings"
			} else if linked := orderLinkCommodity[oid]; linked != "" {
				e.Action, e.Reason = "none", "已有对应挂单"
			} else if asset == "" && tpl == "" && category == "unknown" {
				e.Action, e.Reason = "none", "身份关联不明"
			} else {
				// 自动开启转租为账号级授权，scope 行仅用于排除清单
				switch {
				case scope == model.LeaseScopeExclude:
					e.Action, e.Reason = "none", "已排除"
				case !acc.AuthEnableSublet:
					e.Action, e.Reason = "none", "未授权"
				case simulation && (!inLeased || !complete[platform.LeaseSourceSublet] || (c.AssetID != "" && o.AssetID != "" && c.AssetID != o.AssetID) || (asset != "" && len(listingByAsset[asset]) > 0)):
					e.Action, e.Reason = "none", "订单资格或资产关联不完整"
				case simulation:
					e.Action, e.Reason = "enable_sublet", "仅模拟开启资格"
				case !termsOK(acc):
					e.Action, e.Reason = "none", "条款缺失"
				default:
					// 开通 0CD 只发定价最低比例，不使用本地试算价；缺少行情/模板不阻止开通。
					e.Action = "enable_sublet"
				}
			}
		case eligible != nil && !*eligible && e.Expiring:
			e.Action, e.Reason = "none", "未获资格"
		default:
			e.Action = "none"
		}

		tgt := model.LeaseTarget{
			AccountID: accountIDOr(acc), Kind: "order", ExternalID: oid,
			AssetID: asset, OrderID: oid, TemplateID: tpl, Category: category,
			Eligible: eligible, ExpiresAt: o.ExpiresAt, ObservedAt: now,
			Fingerprint:  fmt.Sprintf("expires=%d", o.ExpiresAt),
			PausedReason: pauseReason, NextCheckAt: e.NextCheckAt,
		}
		if prevT != nil {
			preserveConfirmedState(&tgt, prevT)
		}
		res.Entries = append(res.Entries, e)
		res.Targets = append(res.Targets, tgt)
		produced[targetKey("order", oid)] = true
	}

	// ---------------------------------------------------------------
	// idle inventory assets
	// ---------------------------------------------------------------
	const missingListing = "挂单消失，暂停重新上架" // persisted by earlier versions
	removed := map[string]bool{}
	if complete[platform.LeaseSourceListings] && optionalSourceComplete(complete, platform.LeaseSourceSoonDue) {
		for _, old := range prev {
			if old.Kind == "listing" && old.PausedReason != "gone" && old.AssetID != "" && !produced[targetKey("listing", old.ExternalID)] && len(orderByAsset[old.AssetID]) == 0 && len(listingByAsset[old.AssetID]) == 0 {
				removed[old.AssetID] = true
			}
		}
	}
	for _, it := range snap.Inventory {
		if it.AssetID == "" {
			continue
		}
		prevT := prevByKey[targetKey("asset", it.AssetID)]
		category := it.Category
		if category == "" {
			category = platform.LeaseCategory(it.ItemName)
			it.Category = category
		}
		e := PlanEntry{
			Kind: "asset", EnableZeroCD: acc.AuthEnableSublet, ExternalID: it.AssetID,
			ItemName: it.ItemName, AssetID: it.AssetID, TemplateID: it.TemplateID,
			Category: category, PricingMode: cfg.PricingMode,
			MaxDays: int64pOrNil(acc.MaxDays), CompensationType: acc.CompensationType,
		}

		pauseReason := ""
		if prevT != nil && isManualPause(prevT.PausedReason) {
			pauseReason = prevT.PausedReason
		}
		if removed[it.AssetID] && pauseReason == "" {
			pauseReason = missingListing
		}
		if pauseReason == missingListing {
			if len(orderByAsset[it.AssetID]) > 0 || len(listingByAsset[it.AssetID]) > 0 {
				pauseReason = ""
			} else {
				e.DeliveryState = "check"
			}
		}
		e.PausedReason = pauseReason
		scopeCfg := pricingConfigForChain(cfg, policies, TargetScope{Name: it.ItemName, AccountID: acc.AccountID, AssetID: it.AssetID, TemplateID: it.TemplateID, Category: category})
		itemCfg, pricingErr := itemPricing(scopeCfg, acc, it.MarkPrice, &e)
		occupied := len(listingByAsset[it.AssetID]) > 0 || len(orderByAsset[it.AssetID]) > 0

		if e.DeliveryState == "check" {
			e.Action, e.Reason = "none", "挂单已消失，可能已被下单。请到悠悠核对待发货订单，已暂停重新上架"
		} else if !enabled {
			e.Action, e.Reason = "none", "账号未开启"
		} else if pauseReason != "" {
			e.Action, e.Reason = "none", pauseReason
		} else if !complete[platform.LeaseSourceInventory] {
			e.Action, e.Reason = "none", "snapshot_incomplete:inventory"
		} else if !complete[platform.LeaseSourceLeasedOut] {
			e.Action, e.Reason = "none", "snapshot_incomplete:leased_out"
		} else if !complete[platform.LeaseSourceSublet] {
			e.Action, e.Reason = "none", "snapshot_incomplete:sublet"
		} else if !complete[platform.LeaseSourceListings] {
			e.Action, e.Reason = "none", "snapshot_incomplete:listings"
		} else if !optionalSourceComplete(complete, platform.LeaseSourceSoonDue) {
			e.Action, e.Reason = "none", "snapshot_incomplete:soon_due"
		} else if occupied {
			e.Action, e.Reason = "none", "已占用"
		} else {
			block := inventoryBlock(it, !p.Executing || simulation, now)
			_, scope, matched := ResolvePolicy(policies, TargetScope{Name: it.ItemName, AccountID: acc.AccountID, AssetID: it.AssetID, TemplateID: it.TemplateID, Category: category})
			switch {
			case scope == model.LeaseScopeExclude:
				e.Action, e.Reason = "none", "已排除"
			case !matched || scope == model.LeaseScopeAccount:
				e.Action, e.Reason = "none", "未纳入范围"
				e.OutOfScope = true
			case block != "":
				e.Action, e.Reason = "none", block
			case !acc.AuthListNormal && p.Executing:
				e.Action, e.Reason = "none", "未授权"
			case pricingErr != "":
				e.Action, e.Reason = "none", pricingErr
			case itemCfg.MinDailyRentFen <= 0 && !itemCfg.ScopedMaxCap:
				e.Action, e.Reason = "none", "请设置日租售比或固定底价"
			case !termsOK(acc):
				e.Action, e.Reason = "none", "缺少租期或赔付方式"
			default:
				e.Action = "none"
				rule, custom := overrides[it.AssetID]
				if !custom {
					rule = model.LeaseDepositOverride{MinBP: acc.DepositMinBP, MaxBP: acc.DepositMaxBP, PositionBP: depositPositionOf(acc)}
					if rule.MinBP == 0 && rule.MaxBP == 0 {
						rule.MinBP, rule.MaxBP = model.LeaseDefaultDepositMinBP, model.LeaseDefaultDepositMaxBP
					}
				}
				bounds, deposit, err := depositFromPrice(it.MarkPrice, rule)
				if err != nil {
					e.Reason = err.Error()
					break
				}
				e.DepositRange, e.DepositFen = bounds, &deposit
				sug, reason := p.suggest(itemCfg, platform.QuoteKey{TemplateID: it.TemplateID}, own, quoteFn)
				if !sug.OK {
					e.PricingReason = reason
					if e.Reason == "" {
						e.Reason = "报价无效"
					}
					break
				}
				e.SuggestedShortFen = &sug.Short
				e.SuggestedLongFen = sug.Long
				e.MarketLowShortFen, e.MarketLowLongFen = sug.LowShort, sug.LowLong
				e.QuotedAt = sug.FetchedAt
				if !acc.AuthListNormal {
					e.Reason = "未授权"
				} else {
					e.Action = "list_asset"
					if it.LeaseFlagMissing {
						e.Reason = "类型已匹配，平台未返回可租标记"
					}
				}
			}
		}

		tgt := model.LeaseTarget{
			AccountID: accountIDOr(acc), Kind: "asset", ExternalID: it.AssetID,
			AssetID: it.AssetID, TemplateID: it.TemplateID, Category: category,
			ObservedAt: now, Fingerprint: fmt.Sprintf("status=%d leasable=%v", it.AssetStatus, it.Leasable),
			PausedReason: pauseReason,
		}
		if prevT != nil {
			preserveConfirmedState(&tgt, prevT)
		}
		// A listed asset is not idle inventory. Keep the observation for
		// reconciliation but present only the listing in the preview.
		if !occupied || e.PausedReason != "" {
			res.Entries = append(res.Entries, e)
		}
		res.Targets = append(res.Targets, tgt)
		produced[targetKey("asset", it.AssetID)] = true
	}

	// ---------------------------------------------------------------
	// prev targets absent from the snapshot: gone only on complete sources,
	// never overriding manual pauses
	// ---------------------------------------------------------------
	for _, pt := range prev {
		key := targetKey(pt.Kind, pt.ExternalID)
		if produced[key] {
			continue
		}
		if pt.Kind == "asset" && pt.PausedReason == missingListing && len(orderByAsset[pt.AssetID]) > 0 {
			pt.PausedReason = ""
		}
		if isManualPause(pt.PausedReason) {
			res.Targets = append(res.Targets, pt)
			continue
		}
		switch pt.Kind {
		case "listing":
			if complete[platform.LeaseSourceListings] && optionalSourceComplete(complete, platform.LeaseSourceSoonDue) {
				pt.PausedReason = "gone"
			}
		case "order":
			if complete[platform.LeaseSourceLeasedOut] && complete[platform.LeaseSourceSublet] {
				pt.PausedReason = "gone"
			}
		case "asset":
			if complete[platform.LeaseSourceInventory] {
				pt.PausedReason = "gone"
			}
		}
		res.Targets = append(res.Targets, pt)
	}

	return res, nil
}

// decideListingReprice merges the short/long per-field decisions:
// manual_review wins, then skip (field keeps current value), then apply.
// The merged desired values are written back into the entry's Suggested*
// fields (executor uses them as desired), re-validating long ≤ short
// afterwards. Capped-downcut reasons ride along on the reprice action.
func (p *Planner) decideListingReprice(e *PlanEntry, l platform.LeaseListing, prevT *model.LeaseTarget,
	sug suggestion, cfg PricingConfig, dayStart, now int64) (string, string) {

	var firstShort, firstLong *FirstConfirmed
	var lastChange int64
	if prevT != nil {
		if prevT.FirstConfirmedPrice > 0 {
			firstShort = &FirstConfirmed{Price: prevT.FirstConfirmedPrice, At: prevT.FirstConfirmedAt}
		}
		if prevT.FirstConfirmedLongPrice != nil && *prevT.FirstConfirmedLongPrice > 0 {
			firstLong = &FirstConfirmed{Price: *prevT.FirstConfirmedLongPrice, At: prevT.FirstConfirmedLongAt}
		}
		lastChange = prevT.LastPriceChangeAt
	}

	shortDec, shortReason, shortDesired := DecideReprice(l.ShortDailyRent, sug.Short, firstShort, dayStart, lastChange, now, cfg)
	longDec, longReason := RepriceSkip, ""
	var longDesired *int64
	desiredShort, desiredLong := l.ShortDailyRent, (*int64)(nil)
	if cfg.LongEnabled {
		if l.LongDailyRent == nil {
			if cfg.LongLeaseDays > 0 && l.MaxDays > 0 && l.MaxDays < cfg.LongLeaseDays {
				// 挂单最长租期短于策略的长租天数：该挂单不支持长租，只调短租
				longDec = RepriceSkip
			} else {
				longDec, longReason = RepriceManualReview, "长租启用但缺当前长租价，仅展示建议"
			}
		} else if sug.Long == nil {
			longDec, longReason = RepriceManualReview, "长租建议缺失"
		} else {
			longDec, longReason, longDesired = DecideReprice(*l.LongDailyRent, *sug.Long, firstLong, dayStart, lastChange, now, cfg)
			desiredLong = int64p(*l.LongDailyRent)
		}
	}

	if shortDec == RepriceApply && shortDesired != nil {
		desiredShort = *shortDesired
	}
	if longDec == RepriceApply && longDesired != nil && desiredLong != nil {
		*desiredLong = *longDesired
	}

	switch {
	case shortDec == RepriceManualReview || longDec == RepriceManualReview:
		reason := shortReason
		if reason == "" {
			reason = longReason
		} else if longReason != "" {
			reason += "；" + longReason
		}
		return "manual_review", reason
	case shortDec == RepriceSkip && (longDec == RepriceSkip || !cfg.LongEnabled):
		reason := shortReason
		if reason == "" {
			reason = longReason
		}
		e.skipFamily = true
		return "none", reason
	}

	if desiredShort < cfg.MinDailyRentFen || (desiredLong != nil && *desiredLong < cfg.MinDailyRentFen) {
		return "manual_review", "保留原价后低于日租底价"
	}
	// merged re-validation: long must not exceed short
	if desiredLong != nil && *desiredLong > desiredShort {
		return "manual_review", "合并后长租高于短租"
	}
	e.SuggestedShortFen = &desiredShort
	e.SuggestedLongFen = desiredLong
	// 封顶降价的原因随 reprice 展示（其余 Apply 无原因）
	var parts []string
	if shortDec == RepriceApply && shortReason != "" {
		parts = append(parts, shortReason)
	}
	if longDec == RepriceApply && longReason != "" {
		parts = append(parts, longReason)
	}
	return "reprice", strings.Join(parts, "；")
}

// listingGroup carries shared pricing state for a template with multiple
// listings: the template-level config and the single shared suggestion.
type listingGroup struct {
	cfg         PricingConfig
	sug         suggestion
	sugComputed bool
	sugOK       bool
}

// groupSuggest returns the shared per-template suggestion (computed once)
// when the listing belongs to a multi-member group; otherwise it suggests
// per item as before.
func (p *Planner) groupSuggest(gp *listingGroup, cfg PricingConfig, tpl string,
	own map[string]bool, quoteFn func(platform.QuoteKey) ([]platform.Quote, bool)) (suggestion, string) {

	if gp == nil {
		return p.suggest(cfg, platform.QuoteKey{TemplateID: tpl}, own, quoteFn)
	}
	if !gp.sugComputed {
		gp.sug, _ = p.suggest(gp.cfg, platform.QuoteKey{TemplateID: tpl}, own, quoteFn)
		gp.sugOK = gp.sug.OK
		gp.sugComputed = true
	}
	if !gp.sugOK {
		return suggestion{}, "报价无效"
	}
	return gp.sug, ""
}

// suggestion is the per-market pricing result for one object.
type suggestion struct {
	FetchedAt int64
	Short     int64
	Long      *int64
	LowShort  *int64
	LowLong   *int64
	OK        bool
}

func (p *Planner) suggest(cfg PricingConfig, key platform.QuoteKey, own map[string]bool,
	quoteFn func(platform.QuoteKey) ([]platform.Quote, bool)) (suggestion, string) {

	if quoteFn == nil {
		return suggestion{}, "行情未取"
	}
	if key.LongLeaseDays == 0 && cfg.LongLeaseDays > 0 {
		key.LongLeaseDays = cfg.LongLeaseDays
	}
	if key.TemplateID == "" {
		return suggestion{}, "缺少市场模板 ID"
	}
	qs, ok := quoteFn(key)
	if !ok {
		return suggestion{}, "行情不可用"
	}
	filtered, err := FilterQuotes(key, qs, own, p.Now, cfg)
	if err != nil {
		return suggestion{}, err.Error()
	}
	if len(filtered) == 0 {
		return suggestion{}, "无外部报价"
	}
	var shortQ, longQ []platform.Quote
	for _, q := range filtered {
		shortQ = append(shortQ, q)
		if q.LongDailyRent != nil {
			longQ = append(longQ, q)
		}
	}
	s, l, ok, reason := ComputeSuggested(shortQ, longQ, cfg)
	if !ok {
		return suggestion{}, reason
	}
	lowShort := filtered[0].ShortDailyRent
	for _, q := range filtered[1:] {
		if q.ShortDailyRent < lowShort {
			lowShort = q.ShortDailyRent
		}
	}
	var lowLong *int64
	for _, q := range filtered {
		if q.LongDailyRent != nil {
			if lowLong == nil || *q.LongDailyRent < *lowLong {
				v := *q.LongDailyRent
				lowLong = &v
			}
		}
	}
	oldest := filtered[0].FetchedAt
	for _, q := range filtered[1:] {
		if q.FetchedAt < oldest {
			oldest = q.FetchedAt
		}
	}
	return suggestion{FetchedAt: oldest, Short: s, Long: l, LowShort: &lowShort, LowLong: lowLong, OK: true}, ""
}

func consistentListing(a, b platform.LeaseListing) bool {
	if a.AssetID != b.AssetID || a.TemplateID != b.TemplateID ||
		a.MissingShortRent != b.MissingShortRent || a.MissingDeposit != b.MissingDeposit ||
		a.ShortDailyRent != b.ShortDailyRent || a.Deposit != b.Deposit ||
		a.MaxDays != b.MaxDays {
		return false
	}
	if (a.LongDailyRent == nil) != (b.LongDailyRent == nil) {
		return false
	}
	return a.LongDailyRent == nil || *a.LongDailyRent == *b.LongDailyRent
}

func assetOrderLink(assetID string, orderByAsset map[string][]string) (string, bool) {
	if assetID == "" {
		return "", false
	}
	oids := orderByAsset[assetID]
	if len(oids) != 1 {
		return "", false
	}
	return oids[0], true
}

// A missing inventory flag permits a dry run for a recognized type only.
// A real listing still requires positive permission at both reads.
func inventoryBlock(it platform.LeaseInventoryItem, dryRun bool, nowMs int64) string {
	switch {
	case !it.Tradable:
		if it.TradableAt > 0 {
			if it.TradableAt > nowMs {
				return fmt.Sprintf("库存当前不可交易，约 %s 后可交易", formatRemaining(it.TradableAt-nowMs))
			}
		}
		return "库存当前不可交易"
	case it.AssetStatus != 0:
		return fmt.Sprintf("库存状态不允许上架（状态 %d）", it.AssetStatus)
	case it.LeaseFlagMissing:
		if dryRun && platform.IsLeaseCategory(it.Category) {
			return ""
		}
		return "平台未返回可租资格"
	case !it.Leasable:
		return "平台明确标记不可出租"
	}
	return ""
}

// formatRemaining renders a millisecond duration as "N 天 M 小时" (or
// "M 分钟" below one hour).
func formatRemaining(ms int64) string {
	if ms < 3600*1000 {
		return fmt.Sprintf("%d 分钟", max(int64(1), ms/(60*1000)))
	}
	days := ms / (24 * 3600 * 1000)
	hours := (ms % (24 * 3600 * 1000)) / (3600 * 1000)
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	}
	return fmt.Sprintf("%d 小时", hours)
}

func termsOK(acc *model.LeasePolicy) bool {
	if acc == nil {
		return false
	}
	return acc.MaxDays > 0 && acc.CompensationType != nil
}

func depositPositionOf(acc *model.LeasePolicy) int64 {
	if acc == nil || acc.DepositPositionBP == nil {
		return model.LeaseDefaultDepositPositionBP
	}
	return *acc.DepositPositionBP
}

func pricingConfigOf(acc *model.LeasePolicy) PricingConfig {
	cfg := DefaultPricingConfig()
	if acc == nil {
		return cfg
	}
	cfg = applyPricingModeDefaults(cfg, acc.PricingMode)
	if acc.CoefficientBP > 0 {
		cfg.CoefficientBP = acc.CoefficientBP
	}
	cfg.MinDailyRentFen = acc.MinDailyRentFen
	cfg.MaxDailyRentFen = acc.MaxDailyRentFen
	cfg.LongEnabled = acc.LongEnabled
	if acc.LongLeaseDays > 0 {
		cfg.LongLeaseDays = acc.LongLeaseDays
	}
	return cfg
}

// applyScopePricing layers one scope row's explicitly-set pricing fields
// over cfg. Unset (zero) fields inherit from the lower-priority rows.
func applyScopePricing(cfg PricingConfig, scope *model.LeasePolicy) PricingConfig {
	if scope == nil {
		return cfg
	}
	if scope.PricingMode != "" {
		cfg = applyPricingModeDefaults(cfg, scope.PricingMode)
	}
	if scope.CoefficientBP > 0 {
		cfg.CoefficientBP = scope.CoefficientBP
	}
	if scope.MinDailyRentFen > 0 {
		cfg.MinDailyRentFen = scope.MinDailyRentFen
	}
	if scope.MaxDailyRentFen > 0 {
		cfg.MaxDailyRentFen = scope.MaxDailyRentFen
		cfg.ScopedMaxCap = true
	}
	if scope.LongLeaseDays > 0 {
		cfg.LongLeaseDays = scope.LongLeaseDays
	}
	return cfg
}

// pricingConfigForChain resolves per-object pricing fields across the
// policy hierarchy (item > template > category > account) with per-field
// fall-through: an unset field inherits from the next lower row. This lets
// a template row switch a platform-capped class (e.g. 免费租 →
// lowest_minus_one) while individual items can still override.
func pricingConfigForChain(base PricingConfig, policies []model.LeasePolicy, s TargetScope) PricingConfig {
	var item, tpl, tplName, cat *model.LeasePolicy
	for i := range policies {
		p := &policies[i]
		if p.AccountID != s.AccountID && p.AccountID != 0 {
			continue
		}
		switch p.ScopeType {
		case model.LeaseScopeItem:
			if s.AssetID != "" && p.ScopeID == s.AssetID {
				item = p
			}
		case model.LeaseScopeTemplate:
			if matched, exact := templateScopeMatch(p.ScopeID, s); matched {
				if exact {
					tpl = p
				} else {
					tplName = p
				}
			}
		case model.LeaseScopeCategory:
			if s.Category != "" && p.ScopeID == s.Category {
				cat = p
			}
		}
	}
	if tpl == nil {
		tpl = tplName
	}
	cfg := base
	cfg = applyScopePricing(cfg, cat)
	cfg = applyScopePricing(cfg, tpl)
	cfg = applyScopePricing(cfg, item)
	return cfg
}

func preserveConfirmedState(tgt *model.LeaseTarget, prev *model.LeaseTarget) {
	tgt.AutoListed = prev.AutoListed
	tgt.LastConfirmedPrice = prev.LastConfirmedPrice
	tgt.FirstConfirmedPrice = prev.FirstConfirmedPrice
	tgt.FirstConfirmedAt = prev.FirstConfirmedAt
	tgt.LastConfirmedLongPrice = prev.LastConfirmedLongPrice
	tgt.FirstConfirmedLongPrice = prev.FirstConfirmedLongPrice
	tgt.FirstConfirmedLongAt = prev.FirstConfirmedLongAt
	tgt.LastPriceChangeAt = prev.LastPriceChangeAt
	tgt.LastUrgeAt = prev.LastUrgeAt
}

func urgeIntervalOf(acc *model.LeasePolicy) time.Duration {
	minutes := model.LeaseDefaultUrgeIntervalMin
	if acc != nil && acc.UrgeIntervalMinutes > model.LeaseUrgeCooldownMinutes {
		minutes = acc.UrgeIntervalMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// policyLocation resolves the policy timezone, falling back to the model
// default when unset or invalid.
func policyLocation(acc *model.LeasePolicy) *time.Location {
	tz := model.LeaseDefaultTimezone
	if acc != nil && acc.Timezone != "" {
		tz = acc.Timezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		if fallback, ferr := time.LoadLocation(model.LeaseDefaultTimezone); ferr == nil {
			return fallback
		}
		return time.UTC
	}
	return loc
}

func dayStartOf(nowMs int64, loc *time.Location) int64 {
	t := time.UnixMilli(nowMs).In(loc)
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return start.UnixMilli()
}

func int64pOrNil(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func int64p(v int64) *int64 { return &v }
func boolp(b bool) *bool    { return &b }

// accountIDOr returns the account id, or 0 when there is no account policy.
func accountIDOr(acc *model.LeasePolicy) uint {
	if acc == nil {
		return 0
	}
	return acc.AccountID
}

// Rules are one per line. Plain text matches a substring. A star matches
// any run of characters, including spaces and slashes. Other text is literal.
func matchNames(rules, name string) bool {
	if rules == "" || name == "" {
		return false
	}
	name = strings.ToLower(name)
	for _, line := range strings.Split(strings.ToLower(rules), "\n") {
		pattern := strings.TrimSpace(line)
		if pattern == "" {
			continue
		}
		parts := strings.Split(pattern, "*")
		if len(parts) == 1 {
			if strings.Contains(name, pattern) {
				return true
			}
			continue
		}
		first, last := parts[0], parts[len(parts)-1]
		if !strings.HasPrefix(name, first) || !strings.HasSuffix(name, last) || len(name) < len(first)+len(last) {
			continue
		}
		remaining := name[len(first) : len(name)-len(last)]
		ok := true
		for _, part := range parts[1 : len(parts)-1] {
			_, remaining, ok = strings.Cut(remaining, part)
			if !ok {
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// Round up to the nearest fen so neither term undercuts the daily floor.
func itemPricing(cfg PricingConfig, p *model.LeasePolicy, reference int64, e *PlanEntry) (PricingConfig, string) {
	e.ReferenceFen = reference
	if p != nil && p.MinRentBP != 0 {
		if reference <= 0 {
			return cfg, "缺少平台参考价，无法计算租售比"
		}
		bp := p.MinRentBP
		if bp < 0 || bp > 10000 {
			return cfg, "日租售比无效"
		}
		floor := reference/10000*bp + (reference%10000*bp+9999)/10000
		// A scoped cap (free-rent template or free-rent tag) is a platform
		// ceiling and takes precedence over the account-level ratio floor;
		// otherwise a capped class could never be priced.
		if cfg.ScopedMaxCap && cfg.MaxDailyRentFen > 0 && floor > cfg.MaxDailyRentFen {
			floor = 0
		}
		cfg.MinDailyRentFen = max(cfg.MinDailyRentFen, floor)
	}
	e.RentFloorFen = cfg.MinDailyRentFen
	if cfg.MaxDailyRentFen > 0 && cfg.MinDailyRentFen > cfg.MaxDailyRentFen {
		return cfg, "租售比底价超过固定上限"
	}
	return cfg, ""
}
