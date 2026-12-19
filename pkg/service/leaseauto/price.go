package leaseauto

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// LeasePricingMode values alias the canonical model constants.
const (
	LeasePricingMedian5        = model.LeasePricingMedian5
	LeasePricingLowestMinusOne = model.LeasePricingLowestMinusOne
)

// PricingConfig holds the per-policy pricing parameters. All amounts are in
// fen; basis points are 1/10000.
type PricingConfig struct {
	PricingMode                      string // median5 | lowest_minus_one
	CoefficientBP                    int64  // 默认 10000（lowest_minus_one 不乘系数）
	StepFen                          int64  // 默认 1（平台报价步长）
	MinDailyRentFen, MaxDailyRentFen int64  // 0=不限
	ScopedMaxCap                     bool   // MaxDailyRentFen came from a scope row or free-rent cap
	MinQuotes                        int    // 默认 5（lowest_minus_one 为 1）
	QuoteMaxAgeMs                    int64  // 默认 5*60*1000
	LongEnabled                      bool   // 默认 true
	LongLeaseDays                    int64  // 长租报价天数，默认 60（平台有效范围 22–100）
	CooldownMs                       int64  // 默认 30*60*1000
	SkipDeltaFen                     int64  // 默认 2（lowest_minus_one 为 1）
	SkipDeltaBP                      int64  // 默认 200 = 现价 2%（lowest_minus_one 为 0）
	MaxChangeBP                      int64  // 默认 1000（单次 10%）
	MaxDailyCumBP                    int64  // 默认 1500（当日累计 15%）
}

// DefaultPricingConfig returns the trial-run defaults from the design doc.
func DefaultPricingConfig() PricingConfig {
	return PricingConfig{
		PricingMode:   LeasePricingMedian5,
		CoefficientBP: 10000,
		StepFen:       1,
		MinQuotes:     5,
		QuoteMaxAgeMs: 5 * 60 * 1000,
		LongEnabled:   true,
		CooldownMs:    30 * 60 * 1000,
		SkipDeltaFen:  2,
		SkipDeltaBP:   200,
		MaxChangeBP:   1000,
		MaxDailyCumBP: 1500,
	}
}

// applyPricingModeDefaults resets mode-dependent thresholds and applies the
// preset for mode. An empty mode leaves cfg unchanged.
func applyPricingModeDefaults(cfg PricingConfig, mode string) PricingConfig {
	if mode == "" {
		return cfg
	}
	d := DefaultPricingConfig()
	cfg.PricingMode = mode
	cfg.MinQuotes = d.MinQuotes
	cfg.SkipDeltaFen = d.SkipDeltaFen
	cfg.SkipDeltaBP = d.SkipDeltaBP
	if mode == LeasePricingLowestMinusOne {
		cfg.MinQuotes = 1
		cfg.SkipDeltaFen = 1
		cfg.SkipDeltaBP = 0
	}
	return cfg
}

// FilterQuotes keeps only valid, comparable quotes for one market:
// own listings (by CommodityID), duplicate commodities, non-positive short
// rents, stale quotes and other templates are excluded. Quotes without a
// commodity ID make own-listing exclusion impossible — the whole group is
// disabled with an error.
func FilterQuotes(key platform.QuoteKey, quotes []platform.Quote, own map[string]bool, now int64, cfg PricingConfig) ([]platform.Quote, error) {
	out := make([]platform.Quote, 0, len(quotes))
	seen := map[string]bool{}
	for _, q := range quotes {
		if q.TemplateID != key.TemplateID {
			continue
		}
		if q.CommodityID == "" {
			return nil, errors.New("行情缺少商品 ID，无法排除自有挂单")
		}
		if own[q.CommodityID] || seen[q.CommodityID] {
			continue
		}
		seen[q.CommodityID] = true
		if q.ShortDailyRent <= 0 {
			continue
		}
		if now-q.FetchedAt > cfg.QuoteMaxAgeMs {
			continue
		}
		out = append(out, q)
	}
	return out, nil
}

// pctExceeds reports whether |delta| > base*bp/10000 without int64
// overflow (never divide first). An overflow in either product means the
// delta exceeds the threshold.
func pctExceeds(delta, base, bp int64) bool {
	if bp == 0 {
		return false
	}
	if delta < 0 {
		delta = -delta
	}
	if base < 0 {
		base = -base
	}
	if base > math.MaxInt64/bp {
		return delta != 0
	}
	if delta > math.MaxInt64/10000 {
		return true
	}
	return delta*10000 > base*bp
}

// ComputeSuggested computes suggested short and long daily rents from the
// filtered quote groups. median5 takes the median of the MinQuotes lowest
// short rents × coefficient; lowest_minus_one takes the lowest external
// short rent minus 1 fen (no coefficient). Both round to the platform step,
// clamp into [Min,Max], and cap long at short to keep the quote valid.
// Any missing required category (below MinQuotes) skips the whole item.
func ComputeSuggested(short, long []platform.Quote, cfg PricingConfig) (shortFen int64, longFen *int64, ok bool, reason string) {
	if cfg.PricingMode == "" || cfg.PricingMode == LeasePricingMedian5 {
		cfg.PricingMode = LeasePricingMedian5
	}
	if cfg.StepFen <= 0 {
		cfg.StepFen = 1
	}

	validShort := make([]int64, 0, len(short))
	for _, q := range short {
		if q.ShortDailyRent > 0 {
			validShort = append(validShort, q.ShortDailyRent)
		}
	}
	validLong := make([]int64, 0, len(long))
	for _, q := range long {
		if q.LongDailyRent != nil && *q.LongDailyRent > 0 {
			validLong = append(validLong, *q.LongDailyRent)
		}
	}

	shortFen, ok, reason = suggestOne(validShort, cfg)
	if !ok {
		return 0, nil, false, "短租" + reason
	}
	if cfg.LongEnabled {
		if len(validLong) < cfg.MinQuotes {
			return 0, nil, false, fmt.Sprintf("长租有效报价不足 %d 个", cfg.MinQuotes)
		}
		l, lok, lreason := suggestOne(validLong, cfg)
		if !lok {
			return 0, nil, false, "长租" + lreason
		}
		if l > shortFen {
			l = shortFen
		}
		longFen = &l
	}
	return shortFen, longFen, true, ""
}

func suggestOne(values []int64, cfg PricingConfig) (int64, bool, string) {
	minQuotes := cfg.MinQuotes
	if cfg.PricingMode == LeasePricingLowestMinusOne {
		minQuotes = 1
	}
	if len(values) < minQuotes {
		return 0, false, fmt.Sprintf("有效报价不足 %d 个", minQuotes)
	}

	var raw int64
	if cfg.PricingMode == LeasePricingLowestMinusOne {
		lowest := values[0]
		for _, v := range values[1:] {
			if v < lowest {
				lowest = v
			}
		}
		raw = lowest - 1
		if raw <= 0 {
			// 非正数结果：有合法下限则按底价保护，否则跳过
			if cfg.MinDailyRentFen > 0 {
				raw = cfg.MinDailyRentFen
			} else {
				return 0, false, "最低价减 1 分后非正数且无底价"
			}
		}
	} else {
		sortedVals := append([]int64(nil), values...)
		sort.Slice(sortedVals, func(i, j int) bool { return sortedVals[i] < sortedVals[j] })
		lowest := sortedVals[:minQuotes]
		median := lowest[len(lowest)/2]
		raw = roundDiv(median*cfg.CoefficientBP, 10000)
		if raw <= 0 {
			return 0, false, "中位数定价结果非正数"
		}
	}

	// 步长取整（四舍五入）
	stepped := roundToStep(raw, cfg.StepFen)
	if stepped <= 0 {
		return 0, false, "取整后非正数"
	}
	// 上下限
	if cfg.MinDailyRentFen > 0 && stepped < cfg.MinDailyRentFen {
		stepped = cfg.MinDailyRentFen
	}
	if cfg.MaxDailyRentFen > 0 && stepped > cfg.MaxDailyRentFen {
		stepped = cfg.MaxDailyRentFen
	}
	// clamp 后重新校验步长与上下限
	if cfg.StepFen > 1 && stepped%cfg.StepFen != 0 {
		aligned := stepped / cfg.StepFen * cfg.StepFen
		if aligned < cfg.MinDailyRentFen || aligned <= 0 {
			return 0, false, fmt.Sprintf("无法满足 %d 分报价步长", cfg.StepFen)
		}
		stepped = aligned
	}
	if cfg.MinDailyRentFen > 0 && stepped < cfg.MinDailyRentFen {
		return 0, false, "低于用户底价且无法按步长对齐"
	}
	if cfg.MaxDailyRentFen > 0 && stepped > cfg.MaxDailyRentFen {
		return 0, false, "高于用户上限"
	}
	return stepped, true, ""
}

func roundDiv(v, d int64) int64 {
	if v >= 0 {
		return (v + d/2) / d
	}
	return -((-v + d/2) / d)
}

func roundToStep(v, step int64) int64 {
	if step <= 1 {
		return v
	}
	return roundDiv(v, step) * step
}

// RepriceDecision is the per-field reprice verdict.
type RepriceDecision string

const (
	RepriceApply        RepriceDecision = "reprice"       // 可调价（期望价见第三个返回值）
	RepriceSkip         RepriceDecision = "skip"          // 冷却/变动过小
	RepriceManualReview RepriceDecision = "manual_review" // 当日累计偏离超限，转人工
)

// FirstConfirmed is the day's first confirmed price for one field.
type FirstConfirmed struct {
	Price int64 // 分
	At    int64 // unix ms
}

// DecideReprice applies protection rules to one field (short or long) and
// returns the price to apply on RepriceApply (nil otherwise).
// Order: cooldown → skip-delta (fen) → skip-rate (bp) → direction split:
// raises apply in one shot (exempt from the 10%/15% caps); downcuts check
// the cumulative-day drift against the first confirmed price (manual
// review) first, then the single-change cap: moves within MaxChangeBP
// apply directly, larger moves apply a capped step of at most MaxChangeBP
// of the current price, floored at the platform step and the skip-delta
// so convergence keeps progressing. Percentages are compared as
// |delta|*10000 vs base*bp with overflow checks (never divide first).
// dayStartAt is the policy-timezone start of the current day.
func DecideReprice(current, suggested int64, first *FirstConfirmed, dayStartAt, lastChangeAt, now int64, cfg PricingConfig) (RepriceDecision, string, *int64) {
	if cfg.CooldownMs > 0 && lastChangeAt > 0 && now-lastChangeAt < cfg.CooldownMs {
		return RepriceSkip, "冷却中", nil
	}
	delta := suggested - current
	absDelta := delta
	if absDelta < 0 {
		absDelta = -absDelta
	}
	if absDelta < cfg.SkipDeltaFen {
		return RepriceSkip, fmt.Sprintf("变动 %d 分低于 %d 分", absDelta, cfg.SkipDeltaFen), nil
	}
	if cfg.SkipDeltaBP > 0 && !pctExceeds(absDelta, current, cfg.SkipDeltaBP) &&
		absDelta*10000 < current*cfg.SkipDeltaBP {
		return RepriceSkip, fmt.Sprintf("变动低于现价 %d%%", cfg.SkipDeltaBP/100), nil
	}
	if delta > 0 {
		// 涨价一步到位：豁免单次 10% 与当日累计 15%
		return RepriceApply, "", &suggested
	}
	// 降价：先查当日累计（转人工），再按单次上限封顶
	if first != nil && first.Price > 0 && first.At >= dayStartAt {
		if pctExceeds(suggested-first.Price, first.Price, cfg.MaxDailyCumBP) {
			return RepriceManualReview, fmt.Sprintf("相对当日首次确认价累计偏离超过 %d%%", cfg.MaxDailyCumBP/100), nil
		}
	}
	if !pctExceeds(absDelta, current, cfg.MaxChangeBP) {
		return RepriceApply, "", &suggested
	}
	var capAmt int64
	if cfg.MaxChangeBP > 0 && current > math.MaxInt64/cfg.MaxChangeBP {
		capAmt = absDelta // 溢出安全退化：全量移动
	} else {
		capAmt = current * cfg.MaxChangeBP / 10000
	}
	step := cfg.StepFen
	if step <= 0 {
		step = 1
	}
	if capAmt < step {
		capAmt = step
	}
	if capAmt < cfg.SkipDeltaFen {
		capAmt = cfg.SkipDeltaFen
	}
	capped := current - capAmt
	capped = roundToStep(capped, step)
	if capped < suggested {
		capped = suggested
	}
	if cfg.MinDailyRentFen > 0 && capped < cfg.MinDailyRentFen {
		capped = cfg.MinDailyRentFen
	}
	return RepriceApply, fmt.Sprintf("单次降幅超过 %d%%，本轮先降至 %d 分", cfg.MaxChangeBP/100, capped), &capped
}

// ResolveDeposit picks the deposit from the platform-allowed range at the
// policy position (basis points 0..10000, 5000 = midpoint). Values are
// chosen on the legal lattice origin + k*step within [min,max], nearest to
// the target with ties going higher. Missing/inverted/unknown rules or an
// empty lattice are errors — never guess.
func ResolveDeposit(r *platform.DepositRange, positionBP int64) (int64, error) {
	if r == nil {
		return 0, errors.New("平台押金规则未知")
	}
	if r.MinFen < 0 || r.MaxFen < r.MinFen {
		return 0, errors.New("平台押金区间缺失或倒置")
	}
	if r.StepFen <= 0 {
		return 0, errors.New("平台押金步长未知")
	}
	if positionBP < 0 || positionBP > 10000 {
		return 0, fmt.Errorf("押金位置 %d 超出 0..10000", positionBP)
	}
	if r.OriginFen > r.MaxFen {
		return 0, errors.New("平台押金起点超出区间")
	}
	// 合法值 = origin + k*step, k ∈ [kMin, kMax] 且值 ∈ [min, max]
	var kMin int64
	if r.OriginFen < r.MinFen {
		kMin = (r.MinFen - r.OriginFen + r.StepFen - 1) / r.StepFen
	} else {
		kMin = 0
	}
	kMax := (r.MaxFen - r.OriginFen) / r.StepFen
	if kMin > kMax {
		return 0, errors.New("平台押金区间内无合法值")
	}

	target := r.MinFen + (r.MaxFen-r.MinFen)*positionBP/10000
	// 最近合法 k（等距取高）
	k := roundDiv(target-r.OriginFen, r.StepFen)
	if k < kMin {
		k = kMin
	}
	if k > kMax {
		k = kMax
	}
	return r.OriginFen + k*r.StepFen, nil
}

// depositFromPrice interpolates the two multipliers before rounding to fen.
// Positions and multipliers are stored as basis points, so the denominator
// is 10,000². Keep intermediates exact even for large reference prices.
func depositFromPrice(price int64, rule model.LeaseDepositOverride) (*platform.DepositRange, int64, error) {
	if price <= 0 {
		return nil, 0, errors.New("缺少参考售价，无法计算押金")
	}
	if rule.MinBP <= 0 || rule.MaxBP < rule.MinBP || rule.PositionBP < 0 || rule.PositionBP > 10000 {
		return nil, 0, errors.New("押金倍数或区间位置无效")
	}
	at := func(pos int64) *big.Int {
		v := new(big.Int).Mul(big.NewInt(rule.MinBP), big.NewInt(10000-pos))
		v.Add(v, new(big.Int).Mul(big.NewInt(rule.MaxBP), big.NewInt(pos)))
		v.Mul(v, big.NewInt(price))
		v.Add(v, big.NewInt(50000000))
		return v.Quo(v, big.NewInt(100000000))
	}
	low, high := at(0), at(10000)
	if low.Sign() <= 0 || !high.IsInt64() || high.Int64() > 1<<53-1 {
		return nil, 0, errors.New("押金金额超出有效范围")
	}
	return &platform.DepositRange{MinFen: low.Int64(), MaxFen: high.Int64(), OriginFen: low.Int64(), StepFen: 1}, at(rule.PositionBP).Int64(), nil
}
