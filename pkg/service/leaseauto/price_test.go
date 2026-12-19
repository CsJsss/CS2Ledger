package leaseauto

import (
	"strings"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

func quotesWithShorts(shorts ...int64) []platform.Quote {
	qs := make([]platform.Quote, 0, len(shorts))
	for i, s := range shorts {
		qs = append(qs, platform.Quote{
			CommodityID:    string(rune('a' + i)),
			TemplateID:     "tpl-1",
			ShortDailyRent: s,
			FetchedAt:      1000,
		})
	}
	return qs
}

func quotesWithLongs(shorts []int64, longs []int64) []platform.Quote {
	qs := make([]platform.Quote, 0, len(shorts))
	for i, s := range shorts {
		q := platform.Quote{
			CommodityID:    string(rune('a' + i)),
			TemplateID:     "tpl-1",
			ShortDailyRent: s,
			FetchedAt:      1000,
		}
		if i < len(longs) && longs[i] > 0 {
			l := longs[i]
			q.LongDailyRent = &l
		}
		qs = append(qs, q)
	}
	return qs
}

func TestComputeSuggested_SpecExample(t *testing.T) {
	cfg := DefaultPricingConfig()
	short, long, ok, reason := ComputeSuggested(
		quotesWithShorts(90, 98, 100, 102, 105),
		quotesWithLongs([]int64{80, 81, 82, 83, 84}, []int64{80, 81, 82, 83, 84}),
		cfg)
	if !ok {
		t.Fatalf("expected ok, got reason=%q", reason)
	}
	if short != 100 {
		t.Fatalf("expected short 100, got %d", short)
	}
	if long == nil || *long != 82 {
		t.Fatalf("expected long 82, got %v", long)
	}
}

func TestComputeSuggested_MedianOfLowest5(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.LongEnabled = false
	short, _, ok, _ := ComputeSuggested(quotesWithShorts(10, 20, 30, 40, 50, 60, 70, 80), nil, cfg)
	if !ok {
		t.Fatal("expected ok")
	}
	if short != 30 {
		t.Fatalf("expected median of 5 lowest = 30, got %d", short)
	}
}

func TestComputeSuggested_InsufficientSamples(t *testing.T) {
	cfg := DefaultPricingConfig()
	_, _, ok, reason := ComputeSuggested(quotesWithShorts(10, 20, 30, 40), nil, cfg)
	if ok {
		t.Fatal("expected not ok with 4 samples")
	}
	if reason == "" {
		t.Fatal("expected reason")
	}
}

func TestComputeSuggested_LongMissing(t *testing.T) {
	cfg := DefaultPricingConfig()
	shortQ := quotesWithShorts(90, 98, 100, 102, 105)
	// LongEnabled=true, no long quotes → whole item skipped
	_, _, ok, _ := ComputeSuggested(shortQ, nil, cfg)
	if ok {
		t.Fatal("expected not ok when long enabled but missing")
	}

	cfg.LongEnabled = false
	short, long, ok, _ := ComputeSuggested(shortQ, nil, cfg)
	if !ok {
		t.Fatal("expected ok when long disabled")
	}
	if short != 100 {
		t.Fatalf("expected 100, got %d", short)
	}
	if long != nil {
		t.Fatalf("expected nil long when disabled, got %v", *long)
	}
}

func TestComputeSuggested_ClampStepLongRule(t *testing.T) {
	cfg := DefaultPricingConfig()
	// coefficient 8000: median 100 → 80
	cfg.CoefficientBP = 8000
	cfg.MinDailyRentFen = 90
	cfg.MaxDailyRentFen = 95
	cfg.MinQuotes = 5
	short, _, ok, _ := ComputeSuggested(
		quotesWithShorts(90, 98, 100, 102, 105),
		quotesWithLongs([]int64{90, 98, 100, 102, 105}, []int64{90, 98, 100, 102, 105}),
		cfg)
	if !ok {
		t.Fatal("expected ok after clamp")
	}
	if short != 90 {
		t.Fatalf("expected clamped to 90, got %d", short)
	}

	// step 5 → multiple of 5
	cfg2 := DefaultPricingConfig()
	cfg2.StepFen = 5
	cfg2.MinQuotes = 5
	short2, _, ok, _ := ComputeSuggested(
		quotesWithShorts(90, 98, 100, 102, 105),
		quotesWithLongs([]int64{90, 98, 100, 102, 105}, []int64{90, 98, 100, 102, 105}),
		cfg2)
	if !ok || short2%5 != 0 {
		t.Fatalf("expected multiple of 5, got %d ok=%v", short2, ok)
	}

	// Independent market prices can put long above short; cap it at short.
	cfg3 := DefaultPricingConfig()
	short3, long3, ok, reason := ComputeSuggested(
		quotesWithShorts(85, 86, 87, 88, 89),
		quotesWithLongs([]int64{85, 86, 87, 88, 89}, []int64{90, 91, 92, 93, 94}),
		cfg3)
	if !ok || short3 != 87 || long3 == nil || *long3 != 87 {
		t.Fatalf("expected valid 87/87 quote, got short=%d long=%v ok=%v reason=%q", short3, long3, ok, reason)
	}
}

func TestFilterQuotes(t *testing.T) {
	now := int64(1000)
	cfg := DefaultPricingConfig()
	own := map[string]bool{"own-1": true}
	in := []platform.Quote{
		{CommodityID: "own-1", TemplateID: "tpl-1", ShortDailyRent: 1, FetchedAt: now},                      // 自有 → 排除
		{CommodityID: "a", TemplateID: "tpl-1", ShortDailyRent: 10, FetchedAt: now},                         // 保留
		{CommodityID: "a", TemplateID: "tpl-1", ShortDailyRent: 11, FetchedAt: now},                         // 重复 → 排除
		{CommodityID: "b", TemplateID: "tpl-1", ShortDailyRent: 0, FetchedAt: now},                          // 非正数 → 排除
		{CommodityID: "c", TemplateID: "tpl-1", ShortDailyRent: 10, FetchedAt: now - cfg.QuoteMaxAgeMs - 1}, // 过期 → 排除
		{CommodityID: "d", TemplateID: "tpl-2", ShortDailyRent: 10, FetchedAt: now},                         // 跨市场 → 排除
	}
	got, err := FilterQuotes(platform.QuoteKey{TemplateID: "tpl-1"}, in, own, now, cfg)
	if err != nil {
		t.Fatalf("FilterQuotes: %v", err)
	}
	if len(got) != 1 || got[0].CommodityID != "a" {
		t.Fatalf("expected only quote a, got %+v", got)
	}
}

func TestFilterQuotes_MissingCommodityID(t *testing.T) {
	in := []platform.Quote{
		{CommodityID: "", TemplateID: "tpl-1", ShortDailyRent: 10, FetchedAt: 1000},
	}
	_, err := FilterQuotes(platform.QuoteKey{TemplateID: "tpl-1"}, in, nil, 1000, DefaultPricingConfig())
	if err == nil {
		t.Fatal("expected error when quotes lack commodity id (cannot exclude own listings)")
	}
}

func TestDecideReprice_SpecExample(t *testing.T) {
	cfg := DefaultPricingConfig()
	// 106 → 100 reprice; 101 → skip; 130 → capped downcut to 111
	if d, _, desired := DecideReprice(106, 100, 0, 0, cfg); d != RepriceApply || desired == nil || *desired != 100 {
		t.Fatalf("106→100: expected reprice to 100, got %v desired=%v", d, desired)
	}
	if d, reason, _ := DecideReprice(101, 100, 0, 0, cfg); d != RepriceSkip {
		t.Fatalf("101→100: expected skip, got %v %q", d, reason)
	}
	if d, reason, desired := DecideReprice(130, 100, 0, 0, cfg); d != RepriceApply || desired == nil || *desired != 111 {
		t.Fatalf("130→100: expected capped reprice to 111, got %v %q desired=%v", d, reason, desired)
	}
}

func TestDecideReprice_Cooldown(t *testing.T) {
	cfg := DefaultPricingConfig()
	// last change 10 minutes ago, cooldown 30 minutes
	d, _, _ := DecideReprice(106, 100, 10*60*1000, 10*60*1000, cfg)
	if d != RepriceSkip {
		t.Fatalf("expected skip in cooldown, got %v", d)
	}
}

func TestDecideReprice_FractionalThreshold(t *testing.T) {
	cfg := DefaultPricingConfig()
	// 101→103: delta 2 fen, 2 fen / 101 fen = 1.98% < 2% → skip (比例低于阈值)
	d, _, _ := DecideReprice(101, 103, 0, 0, cfg)
	if d != RepriceSkip {
		t.Fatalf("101→103: expected skip by fractional threshold, got %v", d)
	}
}

func TestDecideReprice_RaiseOneShot(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.PricingMode = LeasePricingLowestMinusOne
	cfg.MinQuotes = 1
	cfg.SkipDeltaFen = 1
	cfg.SkipDeltaBP = 0
	// 71→154: +111% 涨价一步到位，豁免 10%/15%
	if d, reason, desired := DecideReprice(71, 154, 0, 0, cfg); d != RepriceApply || desired == nil || *desired != 154 {
		t.Fatalf("71→154: expected one-shot raise to 154, got %v %q desired=%v", d, reason, desired)
	}

}

func TestDecideReprice_CappedDowncut(t *testing.T) {
	cfg := DefaultPricingConfig()
	d, reason, desired := DecideReprice(130, 100, 0, 0, cfg)
	if d != RepriceApply || desired == nil || *desired != 111 {
		t.Fatalf("130→100: expected capped reprice to 111, got %v %q desired=%v", d, reason, desired)
	}
	if !strings.Contains(reason, "本轮先降至") {
		t.Fatalf("expected capped reason, got %q", reason)
	}
}

func TestDecideReprice_ConsecutiveCuts(t *testing.T) {
	cfg := DefaultPricingConfig()
	for _, tc := range []struct{ current, want int64 }{{10000, 8500}, {8500, 7225}, {957, 814}, {10, 9}} {
		if d, reason, v := DecideReprice(tc.current, 1, 1, cfg.CooldownMs+1, cfg); d != RepriceApply || v == nil || *v != tc.want {
			t.Fatalf("%d expected %d, got %v %s", tc.current, tc.want, v, reason)
		}
	}
	cfg.MaxChangeBP = 500
	if d, _, v := DecideReprice(957, 776, 0, 0, cfg); d != RepriceApply || v == nil || *v != 910 {
		t.Fatal("expected 5% cap")
	}
	if d, _, _ := DecideReprice(10, 3, 0, 0, cfg); d != RepriceSkip {
		t.Fatal("one fen exceeds 5%")
	}
}

func TestDecideReprice_CappedMinClamp(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.MinDailyRentFen = 12
	// 13→5: capAmt 1 → 12，低于底价 12 → 12
	if d, _, desired := DecideReprice(13, 5, 0, 0, cfg); d != RepriceApply || desired == nil || *desired != 12 {
		t.Fatalf("13→5 min 12: expected capped reprice to 12, got %v desired=%v", d, desired)
	}
}

func TestDecideReprice_OverflowSafe(t *testing.T) {
	cfg := DefaultPricingConfig()
	// absurd current price must not overflow: delta*10000 overflows int64,
	// 15% cap remains in effect
	d, _, desired := DecideReprice(1<<60, 1, 0, 0, cfg)
	if d != RepriceApply || desired == nil || *desired != 979983278915819930 {
		t.Fatalf("expected overflow-safe capped decrease, got %v desired=%v", d, desired)
	}
}

func TestLowestMinusOne(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.PricingMode = LeasePricingLowestMinusOne
	cfg.MinQuotes = 1
	cfg.SkipDeltaFen = 1
	cfg.SkipDeltaBP = 0
	cfg.CoefficientBP = 0 // 不乘系数

	// 市场最低 100 → 建议 99
	short, long, ok, _ := ComputeSuggested(
		quotesWithShorts(100, 102, 105),
		quotesWithLongs([]int64{100, 102, 105}, []int64{100, 102, 105}),
		cfg)
	if !ok || short != 99 {
		t.Fatalf("expected 99, got %d ok=%v", short, ok)
	}
	if long == nil || *long != 99 {
		t.Fatalf("expected long 99, got %v", long)
	}

	// 现价 100 允许调 1 分（SkipDeltaFen=1 时 1 分不算小变动）
	if d, _, _ := DecideReprice(100, 99, 0, 0, cfg); d != RepriceApply {
		t.Fatalf("100→99: expected reprice (1 fen allowed), got %v", d)
	}
	// 现价 99 → 建议 99：0 分变动跳过
	if d, _, _ := DecideReprice(99, 99, 0, 0, cfg); d != RepriceSkip {
		t.Fatalf("99→99: expected skip, got %v", d)
	}

	// 仅自有报价 → 无外部报价 → 跳过
	_, _, ok, reason := ComputeSuggested(nil, nil, cfg)
	if ok {
		t.Fatalf("expected not ok without external quotes, reason=%q", reason)
	}
}

func TestLowestMinusOne_FloorProtection(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.PricingMode = LeasePricingLowestMinusOne
	cfg.MinQuotes = 1
	cfg.SkipDeltaFen = 1
	cfg.SkipDeltaBP = 0
	cfg.MinDailyRentFen = 50
	// 市场最低 40 → 39，低于底价 50 → 按合法下限保护 → 50
	short, _, ok, _ := ComputeSuggested(quotesWithShorts(40), quotesWithLongs([]int64{40}, []int64{40}), cfg)
	if !ok || short != 50 {
		t.Fatalf("expected floor-protected 50, got %d ok=%v", short, ok)
	}

	// 最低报价 1 分，减 1 分后非正且无底价 → 跳过
	cfg.MinDailyRentFen = 0
	_, _, ok, reason := ComputeSuggested(quotesWithShorts(1), quotesWithLongs([]int64{1}, []int64{1}), cfg)
	if ok {
		t.Fatalf("expected skip when result non-positive without floor, reason=%q", reason)
	}
}

func TestResolveDeposit(t *testing.T) {
	// 区间 1000.00..5000.00 元，步长 100.00 元，起点 1000.00 元
	r := &platform.DepositRange{MinFen: 100000, MaxFen: 500000, StepFen: 10000, OriginFen: 100000}

	// 中点 50% → 3000.00 元
	v, err := ResolveDeposit(r, 5000)
	if err != nil || v != 300000 {
		t.Fatalf("midpoint: expected 300000, got %d err=%v", v, err)
	}
	// 下限 0% → 100000；上限 10000 → 500000
	if v, _ := ResolveDeposit(r, 0); v != 100000 {
		t.Fatalf("min: expected 100000, got %d", v)
	}
	if v, _ := ResolveDeposit(r, 10000); v != 500000 {
		t.Fatalf("max: expected 500000, got %d", v)
	}
	// 等距取高：目标恰在 150000 与 160000 正中 → 取高 160000
	// target = 100000 + 400000*1550/10000 = 162000? 构造: position 使 target=155000
	// target = min + (max-min)*p/10000 → p = (155000-100000)*10000/400000 = 1375
	if v, _ := ResolveDeposit(r, 1375); v != 160000 {
		t.Fatalf("tie: expected 160000 (higher), got %d", v)
	}
	// 上下限相等 → 唯一合法值
	single := &platform.DepositRange{MinFen: 123400, MaxFen: 123400, StepFen: 100, OriginFen: 123400}
	if v, _ := ResolveDeposit(single, 5000); v != 123400 {
		t.Fatalf("single: expected 123400, got %d", v)
	}
	// 非零步长起点：起点 1050、步长 100 → 合法值 1050,1150,...（1050 不在整百网格）
	odd := &platform.DepositRange{MinFen: 1050, MaxFen: 2050, StepFen: 100, OriginFen: 1050}
	if v, _ := ResolveDeposit(odd, 10000); v != 2050 {
		t.Fatalf("odd origin max: expected 2050, got %d", v)
	}

	// 缺失/倒置/非法
	if _, err := ResolveDeposit(nil, 5000); err == nil {
		t.Fatal("expected error for nil range")
	}
	if _, err := ResolveDeposit(&platform.DepositRange{MinFen: 500, MaxFen: 100, StepFen: 10, OriginFen: 100}, 5000); err == nil {
		t.Fatal("expected error for inverted range")
	}
	if _, err := ResolveDeposit(&platform.DepositRange{MinFen: 100, MaxFen: 500, StepFen: 0, OriginFen: 100}, 5000); err == nil {
		t.Fatal("expected error for zero step")
	}
	if _, err := ResolveDeposit(r, -1); err == nil {
		t.Fatal("expected error for negative position")
	}
	if _, err := ResolveDeposit(r, 10001); err == nil {
		t.Fatal("expected error for position > 10000")
	}
	// 起点与步长组合无合法值
	if _, err := ResolveDeposit(&platform.DepositRange{MinFen: 100, MaxFen: 200, StepFen: 1000, OriginFen: 50}, 5000); err == nil {
		t.Fatal("expected error when no legal value exists")
	}
}

func TestReferencePriceDeposit(t *testing.T) {
	rule := model.LeaseDepositOverride{MinBP: 12000, MaxBP: 16000, PositionBP: 5000}
	for _, tc := range []struct{ price, low, high, deposit int64 }{{93750, 112500, 150000, 131250}, {33000, 39600, 52800, 46200}, {10002, 12002, 16003, 14003}} {
		r, v, err := depositFromPrice(tc.price, rule)
		if err != nil || v != tc.deposit || r.MinFen != tc.low || r.MaxFen != tc.high {
			t.Fatalf("price=%d range=%+v deposit=%d err=%v", tc.price, r, v, err)
		}
	}
	for _, price := range []int64{0, -1, 1 << 62} {
		if _, _, err := depositFromPrice(price, rule); err == nil {
			t.Fatalf("invalid amount %d", price)
		}
	}
}

func TestDecideReprice_MaxCutBoundary(t *testing.T) {
	cfg := DefaultPricingConfig()
	cfg.MaxChangeBP = 5000
	if d, _, v := DecideReprice(957, 100, 0, 0, cfg); d != RepriceApply || v == nil || *v != 479 {
		t.Fatal("50% cut must round the resulting rent up to 479 fen")
	}
	cfg.MaxChangeBP = 5100
	if d, _, v := DecideReprice(957, 100, 0, 0, cfg); d != RepriceSkip || v != nil {
		t.Fatal("must skip a decrease with a saved limit above 50%")
	}
}
