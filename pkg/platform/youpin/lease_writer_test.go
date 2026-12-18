package youpin

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

const (
	precheckPath = "/api/youpin/bff/new/commodity/commodity/change/price/v3/init/info"
	repricePath  = "/api/commodity/Commodity/PriceChangeWithLeaseV2"
)

func precheckRow(deposit string, canSell bool) map[string]any {
	m := map[string]any{
		"commodityId":        "1",
		"isCanLease":         true,
		"isCanSold":          canSell,
		"leaseDeposit":       deposit,
		"leaseMaxDays":       30,
		"leaseUnitPrice":     "1.00",
		"longLeaseUnitPrice": "0.80",
		"compensationType":   0,
	}
	if canSell {
		m["price"] = "100.00"
	}
	return m
}

func int64p(v int64) *int64 { return &v }

func stdPreserve() platform.RepriceTerms {
	return platform.RepriceTerms{
		DepositFen: 1234, MaxDays: 30, CanSell: false,
		IsCanLease: true, CurrentShortFen: 100, CurrentLongFen: int64p(80),
	}
}

func TestRepricePrecheck_ModernMapUsesLiveListing(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{
				"sellingProductPropMap":      map[string]any{"1": map[string]any{"commodityId": 1, "leaseDeposit": nil, "leaseMaxDays": nil, "leaseUnitPrice": nil}},
				"normalLeaseCompensationMap": map[string]any{"1": map[string]any{"compensationTypeCode": 7}},
			}})
		}},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
	))
	terms, err := f.client().RepricePrecheck(context.Background(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if terms == nil || terms.CurrentShortFen != 100 || terms.CurrentLongFen == nil || *terms.CurrentLongFen != 80 || terms.DepositFen != 1234 || terms.MaxDays != 30 || terms.CanSell || terms.CompensationType == nil || *terms.CompensationType != 7 {
		t.Fatalf("modern precheck terms: %+v", terms)
	}
}

func zeroCDRow() map[string]any {
	return map[string]any{"zeroCDRentSwitch": 1, "pricingType": 1,
		"marketDynamicPricingMinCoefficient": "90",
		"shortRentPrice":                     "0.71", "longRentPrice": "0.71", "needReNew": false}
}

func zeroCDPrecheckFixture(t *testing.T, extra map[string]any, listingRoute leaseRoute, putHandler func(w http.ResponseWriter, r *http.Request)) (*leaseFixture, *int) {
	writes := 0
	data := map[string]any{
		"sellingProductPropMap":      map[string]any{"1": map[string]any{"commodityId": 1}},
		"normalLeaseCompensationMap": map[string]any{"1": map[string]any{"compensationTypeCode": 7}},
	}
	for k, v := range extra {
		data[k] = v
	}
	otherPath := leaseListPath
	if listingRoute.path == leaseListPath {
		otherPath = zeroListPath
	}
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": data})
		}},
		listingRoute,
		leaseRoute{path: otherPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			writes++
			putHandler(w, r)
		}},
	))
	return f, &writes
}

func TestReprice_ZeroCDAllowed(t *testing.T) {
	f, writes := zeroCDPrecheckFixture(t, map[string]any{
		"zeroCDRentConfigMap": map[string]any{"1": zeroCDRow()},
	},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		func(w http.ResponseWriter, r *http.Request) {
			item := readBody(r)["Commoditys"].([]any)[0].(map[string]any)
			for _, key := range []string{"ZeroCDRentSwitch", "PricingType", "MarketDynamicPricingMinCoefficient", "ShortRentPrice", "LongRentPrice"} {
				if _, ok := item[key]; ok {
					t.Errorf("zero-CD reprice PUT must use standard fields only, got %s: %+v", key, item)
				}
			}
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}}}})
		})
	terms, err := f.client().RepricePrecheckChannel(context.Background(), "1", platform.LeaseChannelZeroCD)
	if err != nil || terms == nil {
		t.Fatalf("0CD precheck: %+v %v", terms, err)
	}
	receipt, err := f.client().Reprice(context.Background(), platform.RepriceRequest{CommodityID: "1", Channel: platform.LeaseChannelZeroCD, DesiredShortFen: 99, Preserve: *terms, StrictPreserve: true})
	if err != nil || receipt.Status != platform.ReceiptAccepted || *writes != 1 {
		t.Fatalf("zero-CD reprice must be allowed: %+v %v writes=%d", receipt, err, *writes)
	}
}

func TestReprice_ZeroCDAllowedWithoutConfig(t *testing.T) {
	f, writes := zeroCDPrecheckFixture(t, nil,
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}}}})
		})
	terms, err := f.client().RepricePrecheckChannel(context.Background(), "1", platform.LeaseChannelZeroCD)
	if err != nil || terms == nil {
		t.Fatalf("0CD precheck: %+v %v", terms, err)
	}
	receipt, err := f.client().Reprice(context.Background(), platform.RepriceRequest{CommodityID: "1", Channel: platform.LeaseChannelZeroCD, DesiredShortFen: 99, Preserve: *terms, StrictPreserve: true})
	if err != nil || receipt.Status != platform.ReceiptAccepted || *writes != 1 {
		t.Fatalf("zero-CD reprice without config must be allowed: %+v %v writes=%d", receipt, err, *writes)
	}
}

func TestReprice_NormalChannelZeroCDOnRejected(t *testing.T) {
	f, writes := zeroCDPrecheckFixture(t, map[string]any{
		"zeroCDRentConfigMap": map[string]any{"1": zeroCDRow()},
	},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}}}})
		})
	terms, err := f.client().RepricePrecheck(context.Background(), "1")
	if err != nil || terms == nil || terms.ZeroCD == nil || terms.ZeroCD.Switch != 1 {
		t.Fatalf("precheck: %+v %v", terms, err)
	}
	receipt, err := f.client().Reprice(context.Background(), platform.RepriceRequest{CommodityID: "1", Channel: platform.LeaseChannelNormal, DesiredShortFen: 99, Preserve: *terms, StrictPreserve: true})
	if err != nil || receipt.Status != platform.ReceiptRejected || *writes != 0 {
		t.Fatalf("reprice of a 0CD-enabled normal listing must be rejected: %+v %v writes=%d", receipt, err, *writes)
	}
}

func TestReprice_NormalChannelZeroCDUnknownSwitchRejected(t *testing.T) {
	f, writes := zeroCDPrecheckFixture(t, map[string]any{
		"zeroCDRentConfigMap": map[string]any{"1": map[string]any{"zeroCDRentSwitch": 2, "pricingType": 0}},
	},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}}}})
		})
	terms, err := f.client().RepricePrecheck(context.Background(), "1")
	if err != nil || terms == nil || terms.ZeroCD == nil || terms.ZeroCD.Switch != 2 {
		t.Fatalf("precheck: %+v %v", terms, err)
	}
	receipt, err := f.client().Reprice(context.Background(), platform.RepriceRequest{CommodityID: "1", Channel: platform.LeaseChannelNormal, DesiredShortFen: 99, Preserve: *terms, StrictPreserve: true})
	if err != nil || receipt.Status != platform.ReceiptRejected || *writes != 0 {
		t.Fatalf("unknown 0CD switch value must fail closed: %+v %v writes=%d", receipt, err, *writes)
	}
}

func TestReprice_NormalChannelNoZeroCDFields(t *testing.T) {
	f, writes := zeroCDPrecheckFixture(t, nil,
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{listingRow("1", "asset-1", "tpl-1", "AK-47 | Redline", "1.00", "0.80", "12.34")}}})
		}},
		func(w http.ResponseWriter, r *http.Request) {
			item := readBody(r)["Commoditys"].([]any)[0].(map[string]any)
			for _, key := range []string{"ZeroCDRentSwitch", "PricingType", "MarketDynamicPricingMinCoefficient", "ShortRentPrice", "LongRentPrice"} {
				if _, ok := item[key]; ok {
					t.Errorf("normal listing PUT must not carry %s: %+v", key, item)
				}
			}
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}}}})
		})
	terms, err := f.client().RepricePrecheck(context.Background(), "1")
	if err != nil || terms == nil {
		t.Fatalf("precheck: %+v %v", terms, err)
	}
	receipt, err := f.client().Reprice(context.Background(), platform.RepriceRequest{CommodityID: "1", Channel: platform.LeaseChannelNormal, DesiredShortFen: 99, Preserve: *terms, StrictPreserve: true})
	if err != nil || receipt.Status != platform.ReceiptAccepted || *writes != 1 {
		t.Fatalf("normal write must be accepted: %+v %v writes=%d", receipt, err, *writes)
	}
}

func TestReprice_Accepted(t *testing.T) {
	var putBody map[string]any
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
				precheckRow("12.34", false),
			}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			putBody = readBody(r)
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{
				"SuccessCount": 1, "FailCount": 0,
				"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1, "Message": nil}},
			}})
		}},
	))

	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID:     "1",
		DesiredShortFen: 100,
		DesiredLongFen:  int64p(70),
		Preserve:        stdPreserve(),
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	if receipt.Status != platform.ReceiptAccepted || len(receipt.Items) != 1 {
		t.Fatalf("expected accepted with per-item result, got %+v", receipt)
	}
	items := putBody["Commoditys"].([]any)
	item := items[0].(map[string]any)
	if item["CommodityId"] != float64(1) {
		t.Fatalf("expected commodity id 1, got %v", item["CommodityId"])
	}
	if item["LeaseUnitPrice"] != float64(1) {
		t.Fatalf("expected desired short as yuan number, got %v", item["LeaseUnitPrice"])
	}
	if item["LongLeaseUnitPrice"] != 0.70 {
		t.Fatalf("expected desired long, got %v", item["LongLeaseUnitPrice"])
	}
	if item["LeaseDeposit"] != "12.34" || item["LeaseMaxDays"] != float64(30) {
		t.Fatalf("expected preserved terms, got %v %v", item["LeaseDeposit"], item["LeaseMaxDays"])
	}
	if item["CompensationType"] != float64(0) {
		t.Fatalf("expected preserved compensation, got %v", item["CompensationType"])
	}
	if _, has := item["Price"]; has {
		t.Fatalf("IsCanSold=false must not carry Price, got %v", item)
	}
	if item["IsCanLease"] != true || item["IsCanSold"] != false {
		t.Fatalf("expected lease flags preserved: %+v", item)
	}
}

func TestReprice_LongNilEchoesReadBack(t *testing.T) {
	var putBody map[string]any
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
				precheckRow("12.34", false),
			}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			putBody = readBody(r)
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{
				"SuccessCount": 1, "FailCount": 0,
				"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 1}},
			}})
		}},
	))

	_, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID:     "1",
		DesiredShortFen: 100,
		DesiredLongFen:  nil, // 保留原长租价
		Preserve:        stdPreserve(),
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	item := putBody["Commoditys"].([]any)[0].(map[string]any)
	if item["LongLeaseUnitPrice"] != 0.80 {
		t.Fatalf("expected read-back long preserved, got %v", item["LongLeaseUnitPrice"])
	}
}

func TestReprice_TermsChangedRejected(t *testing.T) {
	var putCalls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
				precheckRow("99.99", false), // 押金与 Preserve 不一致
			}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"SuccessCount": 1, "FailCount": 0, "Commoditys": []any{}}})
		}},
	))

	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected {
		t.Fatalf("expected rejected on changed terms, got %+v", receipt)
	}
	if putCalls != 0 {
		t.Fatal("must not submit when terms changed")
	}
}

func TestReprice_StrictPreserveRejectsChangedCompensation(t *testing.T) {
	var putCalls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			row := precheckRow("12.34", false)
			row["compensationType"] = 2
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{row}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			writeJSON(w, map[string]any{"Code": 0})
		}},
	))
	preserve := stdPreserve()
	preserve.CompensationType = int64p(0)
	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 99, Preserve: preserve, StrictPreserve: true,
	})
	if err != nil || receipt.Status != platform.ReceiptRejected || putCalls != 0 {
		t.Fatalf("changed compensation must block submission: receipt=%+v err=%v put=%d", receipt, err, putCalls)
	}
}

func TestReprice_MissingSellPriceRejected(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			row := precheckRow("12.34", true)
			delete(row, "price") // 租售同挂但售价缺失
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{row}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("must not submit without sell price")
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"SuccessCount": 0, "FailCount": 0, "Commoditys": []any{}}})
		}},
	))

	preserve := stdPreserve()
	preserve.CanSell = true
	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 100, Preserve: preserve,
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected {
		t.Fatalf("expected rejected, got %+v", receipt)
	}
}

func TestReprice_PerItemFailure(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
				precheckRow("12.34", false),
			}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{
				"SuccessCount": 0, "FailCount": 1,
				"Commoditys": []any{map[string]any{"CommodityId": 1, "IsSuccess": 0, "Message": "价格冲突"}},
			}})
		}},
	))

	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected || receipt.Items[0].Reason == "" {
		t.Fatalf("expected rejected with platform message, got %+v", receipt)
	}
}

func TestReprice_NoItemResult(t *testing.T) {
	t.Run("no item and no fail count is unknown", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
					precheckRow("12.34", false),
				}}})
			}},
			leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"SuccessCount": 0, "FailCount": 0, "Commoditys": []any{}}})
			}},
		))
		receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
			CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
		})
		if err != nil {
			t.Fatalf("Reprice: %v", err)
		}
		if receipt.Status != platform.ReceiptUnknown {
			t.Fatalf("expected unknown, got %+v", receipt)
		}
	})

	t.Run("fail count without item result is rejected", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{
					precheckRow("12.34", false),
				}}})
			}},
			leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"SuccessCount": 0, "FailCount": 1, "Commoditys": []any{}}})
			}},
		))
		receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
			CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
		})
		if err != nil {
			t.Fatalf("Reprice: %v", err)
		}
		if receipt.Status != platform.ReceiptRejected {
			t.Fatalf("expected rejected, got %+v", receipt)
		}
	})
}

func TestReprice_NetworkError(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", 400)
		}},
	))
	_, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
	})
	if err == nil {
		t.Fatal("expected error on precheck failure")
	}
}

func TestReprice_PrecheckNotFound(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{}}})
		}},
	))
	receipt, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{
		CommodityID: "1", DesiredShortFen: 100, Preserve: stdPreserve(),
	})
	if err != nil {
		t.Fatalf("Reprice: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected {
		t.Fatalf("expected rejected when precheck has no terms, got %+v", receipt)
	}
}

// ---------------------------------------------------------------------------
// C1: ListAsset / EnableSublet
// ---------------------------------------------------------------------------

const (
	listAssetPath  = "/api/commodity/Inventory/SellInventoryWithLeaseV2"
	subletOpenPath = "/api/youpin/bff/order/sublet/open"
)

func TestListAsset_ZeroCDRejectedAfterGray(t *testing.T) {
	writes := 0
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: listAssetPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writes++
			writeJSON(w, map[string]any{"Code": 0, "Data": []any{}})
		}},
	))
	for _, cfg := range []*platform.ListZeroCDConfig{{PricingType: 0}, {PricingType: 1, PricingMinPercent: 95}} {
		receipt, err := f.client().ListAsset(context.Background(), platform.ListRequest{
			AssetID: "123", ShortFen: 100, LongFen: int64p(80),
			DepositFen: 12345, MaxDays: 30, CompensationType: int64p(0), ZeroCD: cfg,
		})
		if err != nil || receipt.Status != platform.ReceiptRejected {
			t.Fatalf("zero-CD listing must stay blocked after gray verification: %+v %v", receipt, err)
		}
	}
	if writes != 0 {
		t.Fatalf("zero-CD listing must not reach the platform, writes=%d", writes)
	}
}

func TestListAsset_AcceptedWithCommodityId(t *testing.T) {
	var body map[string]any
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: listAssetPath, handler: func(w http.ResponseWriter, r *http.Request) {
			body = readBody(r)
			writeJSON(w, map[string]any{"Code": 0, "Data": []any{
				map[string]any{"AssetId": 123, "CommodityId": 456, "Status": 1, "Remark": ""},
			}})
		}},
	))

	receipt, err := f.client().listAssetCore(context.Background(), platform.ListRequest{
		AssetID: "123", ShortFen: 100, LongFen: int64p(80),
		DepositFen: 12345, MaxDays: 30, CompensationType: int64p(0),
	})
	if err != nil {
		t.Fatalf("ListAsset: %v", err)
	}
	if receipt.Status != platform.ReceiptAccepted || len(receipt.Items) != 1 || receipt.Items[0].NewCommodityID != "456" {
		t.Fatalf("expected accepted with new commodity id, got %+v", receipt)
	}
	items := body["ItemInfos"].([]any)
	item := items[0].(map[string]any)
	if item["AssetId"] != float64(123) {
		t.Fatalf("expected asset id, got %v", item["AssetId"])
	}
	if item["LeaseUnitPrice"] != float64(1) || item["LongLeaseUnitPrice"] != 0.80 {
		t.Fatalf("unexpected rents: %v %v", item["LeaseUnitPrice"], item["LongLeaseUnitPrice"])
	}
	if item["LeaseDeposit"] != "123.45" {
		t.Fatalf("expected deposit 123.45 yuan, got %v", item["LeaseDeposit"])
	}
	if item["IsCanLease"] != true || item["IsCanSold"] != false {
		t.Fatalf("expected lease-only flags: %+v", item)
	}
	if item["CompensationType"] != float64(0) || item["LeaseMaxDays"] != float64(30) {
		t.Fatalf("unexpected terms: %+v", item)
	}
}

func TestListAsset_PerItemRejected(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: listAssetPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": []any{
				map[string]any{"AssetId": 123, "Status": 0, "Remark": "资产不可出租"},
			}})
		}},
	))
	receipt, err := f.client().listAssetCore(context.Background(), platform.ListRequest{
		AssetID: "123", ShortFen: 100, DepositFen: 12345, MaxDays: 30, CompensationType: int64p(7),
	})
	if err != nil {
		t.Fatalf("ListAsset: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected || receipt.Items[0].Reason == "" {
		t.Fatalf("expected rejected with remark, got %+v", receipt)
	}
}

func TestListAsset_NoMatchUnknown(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: listAssetPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": []any{}})
		}},
	))
	receipt, err := f.client().listAssetCore(context.Background(), platform.ListRequest{
		AssetID: "123", ShortFen: 100, DepositFen: 12345, MaxDays: 30, CompensationType: int64p(7),
	})
	if err != nil {
		t.Fatalf("ListAsset: %v", err)
	}
	if receipt.Status != platform.ReceiptUnknown {
		t.Fatalf("expected unknown, got %+v", receipt)
	}
}

func TestListAsset_BeforeSubmitBlocksWrite(t *testing.T) {
	called := false
	f := newLeaseFixture(t, routeServer(leaseRoute{path: listAssetPath, handler: func(w http.ResponseWriter, r *http.Request) {
		called = true
		writeJSON(w, map[string]any{"Code": 0, "Data": []any{}})
	}}))
	receipt, err := f.client().listAssetCore(context.Background(), platform.ListRequest{
		AssetID: "123", ShortFen: 100, DepositFen: 12345, MaxDays: 30, CompensationType: int64p(7),
		BeforeSubmit: func() error { return fmt.Errorf("资产已占用") },
	})
	if err != nil || receipt.Status != platform.ReceiptRejected || called {
		t.Fatalf("pre-submit check must prevent write: receipt=%+v err=%v called=%v", receipt, err, called)
	}
}

func TestEnableSublet_RequiresExplicitPricing(t *testing.T) {
	var c Client
	receipt, err := c.EnableSublet(context.Background(), platform.SubletRequest{OrderID: "9"})
	if err != nil || receipt.Status != platform.ReceiptRejected {
		t.Fatalf("expected local rejection: %+v %v", receipt, err)
	}
}

func TestReprice_UnknownChannelRejectedBeforeNetwork(t *testing.T) {
	var c Client
	receipt, err := c.repriceCore(context.Background(), platform.RepriceRequest{CommodityID: "123", Channel: "unknown", DesiredShortFen: 100})
	if err != nil || receipt.Status != platform.ReceiptRejected {
		t.Fatalf("unknown channel must stay closed: receipt=%+v err=%v", receipt, err)
	}
}

func TestEnableSublet_Rejected(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: subletOpenPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 5001, "msg": "订单状态异常"})
		}},
	))
	receipt, err := f.client().EnableSublet(context.Background(), platform.SubletRequest{OrderID: "9", PricingMinPercent: 95})
	if err != nil {
		t.Fatalf("EnableSublet: %v", err)
	}
	if receipt.Status != platform.ReceiptRejected {
		t.Fatalf("expected rejected, got %+v", receipt)
	}
}

func TestEnableSublet_SingleOrderPayload(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{path: subletOpenPath, handler: func(w http.ResponseWriter, r *http.Request) {
		body := readBody(r)
		ids, ok := body["orderIdList"].([]any)
		config, configOK := body["subletConfig"].(map[string]any)
		if !ok || len(ids) != 1 || ids[0] != float64(9) || !configOK || config["pricingMinPercent"] != "95" || config["subletPricingFlag"] != float64(1) {
			t.Errorf("unexpected sublet request: %+v", body)
		}
		writeJSON(w, map[string]any{"code": 0, "msg": "成功"})
	}}))
	receipt, err := f.client().EnableSublet(context.Background(), platform.SubletRequest{OrderID: "9", PricingMinPercent: 95})
	if err != nil || receipt.Status != platform.ReceiptAccepted {
		t.Fatalf("expected accepted: %+v %v", receipt, err)
	}
}

func TestEnableSublet_BeforeSubmitBlocksWrite(t *testing.T) {
	writes := 0
	f := newLeaseFixture(t, routeServer(leaseRoute{path: subletOpenPath, handler: func(w http.ResponseWriter, r *http.Request) {
		writes++
		writeJSON(w, map[string]any{"code": 0})
	}}))
	receipt, err := f.client().EnableSublet(context.Background(), platform.SubletRequest{OrderID: "9", PricingMinPercent: 95, BeforeSubmit: func() error { return fmt.Errorf("资格已消失") }})
	if err != nil || receipt.Status != platform.ReceiptRejected || writes != 0 {
		t.Fatalf("stale order must not be opened: receipt=%+v err=%v writes=%d", receipt, err, writes)
	}
}

func TestRepriceStopsAfterPrecheck(t *testing.T) {
	for _, tc := range []string{"long changed", "short changed", "disabled during precheck"} {
		t.Run(tc, func(t *testing.T) {
			f := newLeaseFixture(t, routeServer(
				leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
					row := precheckRow("12.34", false)
					if tc == "long changed" {
						row["longLeaseUnitPrice"] = "0.81"
					}
					if tc == "short changed" {
						row["leaseUnitPrice"] = "1.02"
					}
					writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{row}}})
				}},
				leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected PUT") }},
			))
			req := platform.RepriceRequest{CommodityID: "1", DesiredShortFen: 99, Preserve: stdPreserve()}
			if tc == "disabled during precheck" {
				req.BeforeSubmit = func() error { return context.Canceled }
			}
			receipt, err := f.client().repriceCore(context.Background(), req)
			if err != nil || receipt.Status != platform.ReceiptRejected {
				t.Fatalf("expected rejection: %+v %v", receipt, err)
			}
		})
	}
}

func TestRepriceSaleListingBlockedUntilVerified(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: precheckPath, handler: func(w http.ResponseWriter, r *http.Request) {
			row := precheckRow("12.34", true)
			row["price"] = "2150.47"
			row["referencePrice"] = "¥2000"
			row["compensationType"] = 7
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityList": []any{row}}})
		}},
		leaseRoute{path: repricePath, handler: func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected sale listing write") }},
	))
	terms := stdPreserve()
	terms.CanSell = true
	got, err := f.client().repriceCore(context.Background(), platform.RepriceRequest{CommodityID: "1", Preserve: terms, DesiredShortFen: 99})
	if err != nil || got.Status != platform.ReceiptRejected {
		t.Fatalf("%+v %v", got, err)
	}
}
