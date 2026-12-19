package youpin

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

const quotePath = "/api/homepage/v3/detail/commodity/list/lease"

func quoteRow(id string, short, long string, extra map[string]any) map[string]any {
	m := map[string]any{
		"id":                 id,
		"marketId":           "mkt-1",
		"CommodityName":      "AK-47 | Redline",
		"LeaseUnitPrice":     short,
		"LongLeaseUnitPrice": long,
		"LeaseDeposit":       "100.00",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestQuotes_RequestAndMapping(t *testing.T) {
	var calls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: quotePath, handler: func(w http.ResponseWriter, r *http.Request) {
			calls++
			b := readBody(r)
			rows := []any{}
			switch toI64(b["pageIndex"]) {
			case 1:
				rows = append(rows,
					quoteRow("1", "0.10", "0.08", nil),
					quoteRow("2", "0.11", "0", map[string]any{"abrade": "0.15", "stickerInfo": []any{"s"}}),
				)
				for i := 3; i <= 50; i++ {
					rows = append(rows, quoteRow(fmt.Sprintf("%d", i), "0.12", "0.09", nil))
				}
			case 2:
				// 更低的长租价在第二页
				rows = append(rows, quoteRow("51", "0.13", "0.02", nil))
			}
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"CommodityList": rows}})
		}},
	))

	quotes, err := f.client().Quotes(context.Background(), platform.QuoteKey{TemplateID: "tpl-1"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected full pagination over 2 pages, got %d calls", calls)
	}
	if len(quotes) != 51 {
		t.Fatalf("expected 51 quotes, got %d", len(quotes))
	}
	q0 := quotes[0]
	if q0.CommodityID != "1" || q0.TemplateID != "tpl-1" {
		t.Fatalf("unexpected identity mapping: %+v", q0)
	}
	if q0.ShortDailyRent != 10 || q0.Deposit != 10000 {
		t.Fatalf("unexpected money mapping: %+v", q0)
	}
	if q0.LongDailyRent == nil || *q0.LongDailyRent != 8 {
		t.Fatalf("unexpected long rent: %+v", q0.LongDailyRent)
	}
	// 长租 0 → nil
	if quotes[1].LongDailyRent != nil {
		t.Fatalf("expected nil long rent for 0, got %v", *quotes[1].LongDailyRent)
	}
	// 第二页的长租最低价必须包含
	foundLow := false
	for _, q := range quotes {
		if q.LongDailyRent != nil && *q.LongDailyRent == 2 {
			foundLow = true
		}
	}
	if !foundLow {
		t.Fatal("expected second-page low long rent to be included")
	}
	// 请求以 templateId 定位，无押金区间过滤参数
	body := f.bodyFor(quotePath, 0)
	if body == nil {
		t.Fatal("expected quote request recorded")
	}
	if body["templateId"] != "tpl-1" {
		t.Fatalf("expected templateId in payload, got %v", body["templateId"])
	}
	if _, has := body["minPrice"]; has {
		t.Fatalf("must not send deposit band params, got %v", body)
	}
	if body["pageSize"] != float64(50) {
		t.Fatalf("expected pageSize 50, got %v", body["pageSize"])
	}
}

func TestQuotes_PageFailNoPartial(t *testing.T) {
	var calls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: quotePath, handler: func(w http.ResponseWriter, r *http.Request) {
			calls++
			b := readBody(r)
			if toI64(b["pageIndex"]) == 2 {
				http.Error(w, "boom", 400)
				return
			}
			rows := []any{}
			for i := 1; i <= 50; i++ {
				rows = append(rows, quoteRow(fmt.Sprintf("%d", i), "0.10", "0.08", nil))
			}
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"CommodityList": rows}})
		}},
	))

	_, err := f.client().Quotes(context.Background(), platform.QuoteKey{TemplateID: "tpl-1"})
	if err == nil {
		t.Fatal("expected error when a later page fails (no partial minimum)")
	}
}

func TestQuotes_SkipsInvalidMoneyRow(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: quotePath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"CommodityList": []any{
				quoteRow("1", "0.10", "0.08", nil),
				quoteRow("2", "0.001", "0.08", nil), // 亚分 → 剔除该报价
				quoteRow("3", "abc", "0.08", nil),   // 非法 → 剔除
			}}})
		}},
	))

	quotes, err := f.client().Quotes(context.Background(), platform.QuoteKey{TemplateID: "tpl-1"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(quotes) != 1 || quotes[0].CommodityID != "1" {
		t.Fatalf("expected only valid quote kept, got %+v", quotes)
	}
}

func TestQuotes_LoginExpired(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: quotePath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": apiCodeSessionExpired, "Msg": "expired"})
		}},
	))
	_, err := f.client().Quotes(context.Background(), platform.QuoteKey{TemplateID: "tpl-1"})
	if err == nil {
		t.Fatal("expected session expired error")
	}
}

func TestInspect_ByOrder(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
				leasedOutRow("1", "租赁中", 1736000000000),
				leasedOutRow("2", "租赁中", 1736000100000),
			}}})
		}},
	))

	state, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "order", OrderID: "1"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !state.Found || state.OrderID != "1" || state.ExpiresAt != 1736000000000 {
		t.Fatalf("unexpected live state: %+v", state)
	}
	miss, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "order", OrderID: "9"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if miss.Found {
		t.Fatalf("expected not found, got %+v", miss)
	}
}

func TestInspect_ByListing(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
				listingRow("1", "a1", "tpl-1", "AK-47 | Redline", "0.05", "0.04", "12.34"),
			}}})
		}},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	state, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "listing", CommodityID: "1"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !state.Found || state.CommodityID != "1" || state.ShortDailyRent != 5 {
		t.Fatalf("unexpected live state: %+v", state)
	}
	if state.LongDailyRent == nil || *state.LongDailyRent != 4 {
		t.Fatalf("unexpected long rent: %+v", state.LongDailyRent)
	}
}

func TestInspect_ByAssetListing(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
				listingRow("1", "a1", "tpl-1", "AK-47 | Redline", "0.05", "0.04", "12.34"),
			}}})
		}},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	state, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "asset_listing", AssetID: "a1"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !state.Found || state.CommodityID != "1" {
		t.Fatalf("expected listing by asset, got %+v", state)
	}
	miss, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "asset_listing", AssetID: "a9"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if miss.Found {
		t.Fatalf("expected not found, got %+v", miss)
	}
}

func TestInspect_ByAsset(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
				inventoryItem("111", "AK-47 | Redline", 1, "12.34", 0, nil),
			}}})
		}},
	))

	state, err := f.client().Inspect(context.Background(), platform.TargetRef{Kind: "asset", AssetID: "111"})
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !state.Found || state.AssetID != "111" {
		t.Fatalf("unexpected live state: %+v", state)
	}
}
