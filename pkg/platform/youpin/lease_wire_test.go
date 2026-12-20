package youpin

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
	sdk "github.com/CsJsss/cs2-uuyp-sdk/generated/go"
)

func TestBalanceIgnoresWithdrawalDisplayFlags(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/common/ClientInfo/AndroidInfo":
				writeJSON(w, map[string]any{"Code": 0})
				return
			case "/api/deviceW2":
				// A failed handshake must not attach a fabricated device credential.
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.Header.Get("uk") != "" {
				t.Error("unexpected UK after failed device handshake")
			}
			var data any = map[string]any{"availableTotalAmount": "4.50", "frozeTotalAmount": "3.00", "tradeOnlyTotalAmount": "2", "purchaseBalance": "1.01", "showBankCardWithdraw": true}
			if wrapped {
				b, _ := json.Marshal(data)
				data = string(b)
			}
			writeJSON(w, map[string]any{"code": 0, "data": data})
		})
		c := f.client()
		balance, err := c.GetBalance(t.Context())
		if err != nil || balance.Available != 4.5 || balance.Frozen != 3 || balance.Instant != 2 || balance.Purchase != 1.01 {
			t.Fatalf("wrapped %v: %+v, %v", wrapped, balance, err)
		}
	}
}

func TestLeaseWireNumericFlagsAndScientificPrices(t *testing.T) {
	item := listingRow("32", "22", "1", "AK-47", "0.10", "0", "100")
	item["commodityCanSell"] = 1
	other := listingRow("33", "23", "1", "AK-47", "0.10", "0", "100")
	other["commodityCanSell"] = 0
	f := newLeaseFixture(t, routeServer(
		leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{inventoryItem("22", "AK-47", 1, "3.13E+3", 0, map[string]any{"IsCanLease": 1})}}})
		}},
		leaseRoute{leaseListPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{item, other}}})
		}},
	))
	c := f.client()
	inv, ok, err := c.fetchInventory(t.Context())
	if err != nil || !ok || len(inv) != 1 || inv[0].MarkPrice != 313000 || !inv[0].Leasable {
		t.Fatalf("inventory %+v %v", inv, err)
	}
	listings, ok, err := c.fetchLeasedInventory(t.Context(), platform.LeaseChannelNormal)
	if err != nil || !ok || len(listings) != 2 || !listings[0].CanSell || listings[1].CanSell {
		t.Fatalf("listings %+v %v", listings, err)
	}
	var bad leaseListingItem
	if json.Unmarshal([]byte(`{"commodityCanSell":2}`), &bad) == nil {
		t.Fatal("unknown sale flag accepted")
	}
}

func TestScientificYuanToFenExact(t *testing.T) {
	for s, want := range map[string]int64{"3.13E+3": 313000, "1e-2": 1, "1000E-5": 1, "9.223372036854775807e16": 9223372036854775807, "1.00": 100} {
		if got, err := yuanToFen(json.Number(s)); err != nil || got != want {
			t.Errorf("%s: %d %v", s, got, err)
		}
	}
	for _, s := range []string{"1e-3", "1.01e-2", "1e999999999", "1e-999999999", "1e", "-1e1", "1e1e2", "9.223372036854775808e16"} {
		if _, err := yuanToFen(json.Number(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

func TestLeaseOrder429StopsAndCoolsDownAcrossClients(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{leasedPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}}))
	for range 2 {
		_, _, complete, err := f.client().fetchLeasedOut(context.Background())
		if complete || err == nil || !strings.Contains(err.Error(), "HTTP 429") {
			t.Fatalf("complete=%t, err=%v", complete, err)
		}
	}
	if f.bodyFor(leasedPath, 0) == nil || f.bodyFor(leasedPath, 1) != nil {
		t.Fatal("expected only one order request")
	}
}

func TestListingsAllowBlankOptionalNumbers(t *testing.T) {
	normal := listingRow("1", "a", "t", "normal", "4.24", "3.99", "5000")
	normal["shortLeaseAmount"] = "4.24"
	normal["longLeaseAmount"] = ""
	normal["referencePrice"] = "¥3449.00"
	other := listingRow("2", "b", "t", "zero", "4.24", "3.99", "5000")
	other["depositAmount"] = ""
	missing := listingRow("3", "c", "t", "missing", "4.24", "3.99", "5000")
	missing["shortLeaseAmount"] = ""
	missing["longLeaseAmount"] = nil
	f := newLeaseFixture(t, routeServer(
		leaseRoute{leaseListPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"pageIndex": "", "commodityInfoList": []any{normal}}})
		}},
		leaseRoute{zeroListPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"pageIndex": "1", "commodityInfoList": []any{other, missing}}})
		}},
	))
	rows, complete, err := f.client().fetchAllListings(t.Context())
	if err != nil || !complete || len(rows) != 3 {
		t.Fatalf("listings %+v %v", rows, err)
	}
	if rows[0].ShortDailyRent != 424 || rows[0].LongDailyRent != nil || rows[0].ReferencePrice != 344900 || rows[0].MissingTerms() || !rows[1].MissingDeposit || !rows[2].MissingShortRent {
		t.Fatalf("incorrect terms %+v", rows)
	}
}

func TestListingCodeTakesPrecedenceOverMalformedData(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{leaseListPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{zeroListPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 3060, "msg": "test response", "data": ""})
		}},
	))
	var log strings.Builder
	c := f.client()
	c.Log = &logfx.Logger{Logger: slog.New(slog.NewTextHandler(&log, nil))}
	_, complete, err := c.fetchAllListings(t.Context())
	if complete || err == nil || !strings.Contains(err.Error(), "0CD 转租挂单第 1 页") || !strings.Contains(err.Error(), "code=3060") {
		t.Fatalf("complete=%t err=%v", complete, err)
	}
	if !strings.Contains(log.String(), zeroListPath) || !strings.Contains(log.String(), "code=3060") || strings.Contains(log.String(), "test-token") {
		t.Fatalf("unexpected log %q", log.String())
	}
}

func TestInventoryKnifeCategoryAndLeaseFlag(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
			inventoryItem("1", "骷髅匕首（★） | 人工染色", 1, "3130", 0, nil),
			inventoryItem("2", "蝴蝶刀（★） | 自动化", 2, "5000", 0, map[string]any{"IsCanLease": false}),
			inventoryItem("3", "新款（★） | 自动化", 3, "5000", 0, map[string]any{"TemplateInfo": map[string]any{"Id": 3, "MarkPrice": 5000, "TypeName": "匕首"}}),
			inventoryItem("4", "AK-47 | 蝴蝶刀", 4, "50", 0, nil),
		}}})
	}}))
	items, complete, err := f.client().fetchInventory(t.Context())
	if !complete || err != nil || len(items) != 4 {
		t.Fatalf("inventory %v %v", items, err)
	}
	for i, want := range []string{"knife", "knife", "knife", "rifle"} {
		if items[i].Category != want || items[i].LeaseFlagMissing != (i != 1) || items[i].Leasable {
			t.Errorf("item %d: %+v", i, items[i])
		}
	}
}

func TestLeaseDepositBoundsAndNestedOrderFields(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
				inventoryItem("123", "爪子刀（★） | 自动化", 42, "4000", 0, map[string]any{"AssetInfo": map[string]any{"minLeaseDeposit": "5223.6", "maxLeaseDeposit": 6960, "depositStep": ""}}),
				inventoryItem("124", "爪子刀（★） | 自动化", 42, "4000", 0, map[string]any{"TemplateInfo": map[string]any{"Id": 42, "MarkPrice": 4000, "minLeaseDeposit": "5223.6", "maxLeaseDeposit": 6960, "depositStep": "0.1"}}),
			}}})
		}},
		leaseRoute{subletPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{map[string]any{"orderId": 123, "templateId": nil, "commodityInfo": map[string]any{"templateId": "42", "steamAssetId": "987", "name": "爪子刀", "referencePrice": "¥4000"}}}}})
		}},
	))
	client := f.client()
	items, ok, err := client.fetchInventory(t.Context())
	if err != nil || !ok || len(items) != 2 {
		t.Fatalf("inventory: %v %v", items, err)
	}
	for i, item := range items {
		d := item.DepositRange
		if d == nil || d.MinFen != 522360 || d.MaxFen != 696000 || d.StepFen != int64(i*10) {
			t.Fatalf("item %d %+v", i, d)
		}
	}
	rows, ok, err := client.fetchSubletCandidates(t.Context())
	if err != nil || !ok || len(rows) != 1 || rows[0].TemplateID != "42" || rows[0].ReferencePrice != 400000 || rows[0].AssetID != "987" {
		t.Fatalf("sublet: %+v %v", rows, err)
	}
}

func TestInventory3060AndRoundScopedInspection(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
			body := readBody(r)
			if body["IsRefresh"] == true {
				writeJSON(w, map[string]any{"Code": 3060, "Msg": "refresh failed", "Data": ""})
				return
			}
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{inventoryItem("1", "匕首", 1, "937.5", 0, nil), inventoryItem("2", "手套", 2, "330", 0, nil)}}})
		}},
		leaseRoute{leasedPath, emptyListHandler}, leaseRoute{subletPath, emptyListHandler}, leaseRoute{leaseListPath, emptyListHandler}, leaseRoute{zeroListPath, emptyListHandler},
	))
	c := f.client()
	snap, err := c.Snapshot(t.Context())
	if err != nil || !snap.Complete[platform.LeaseSourceInventory] || len(snap.Inventory) != 2 || len(snap.Errors) != 1 || !strings.Contains(snap.Errors[0], "3060") {
		t.Fatalf("%+v %v", snap, err)
	}
	inspect := c.SimulationInspector()
	for _, id := range []string{"1", "2"} {
		st, err := inspect(t.Context(), platform.TargetRef{Kind: "asset", AssetID: id})
		if err != nil || !st.Found || !st.SourceComplete {
			t.Fatalf("%+v %v", st, err)
		}
	}
	if f.bodyFor(invPath, 2) == nil || f.bodyFor(invPath, 3) != nil || f.bodyFor(invPath, 2)["IsRefresh"] != nil {
		t.Fatal("unexpected inventory refreshes")
	}
}

func TestInventory3060StopsAfterOrdinaryReadFails(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Code": 3060, "Message": "no inventory", "Data": nil})
	}}, leaseRoute{leasedPath, emptyListHandler}, leaseRoute{subletPath, emptyListHandler}, leaseRoute{leaseListPath, emptyListHandler}, leaseRoute{zeroListPath, emptyListHandler}))
	snap, err := f.client().Snapshot(t.Context())
	if err != nil || snap.Complete[platform.LeaseSourceInventory] || len(snap.Errors) != 2 || !strings.Contains(snap.Errors[1], "no inventory") || f.bodyFor(invPath, 1) == nil || f.bodyFor(invPath, 2) != nil {
		t.Fatalf("snapshot %+v, error %v", snap, err)
	}
}

func TestPendingLeaseDelivery(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{leasedPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
			map[string]any{"orderId": 123, "status": "待发货", "endTime": "", "commodityInfo": map[string]any{"steamAssetId": "10000000002"}},
			leasedOutRow("124", "租赁中", 12345),
		}}})
	}}))
	rows, _, ok, err := f.client().fetchLeasedOut(t.Context())
	if err != nil || !ok || len(rows) != 2 || !rows[0].PendingDelivery || rows[0].AssetID != "10000000002" || rows[1].PendingDelivery {
		t.Fatalf("rows %+v err %v", rows, err)
	}
}

func TestInventoryTradableTimeMapping(t *testing.T) {
	// 实盘字段：不可交易条目返回 CacheExpiration（冷却到期时间，北京时间）
	f := newLeaseFixture(t, routeServer(leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
			inventoryItem("1", "AK-47 | 红线", 1, "5000", 0, map[string]any{
				"Tradable":        false,
				"CacheExpiration": "2026-12-24 00:00:00",
			}),
		}}})
	}}))
	items, complete, err := f.client().fetchInventory(t.Context())
	if !complete || err != nil || len(items) != 1 {
		t.Fatalf("inventory %v %v", items, err)
	}
	want := time.Date(2026, 12, 24, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)).UnixMilli()
	if items[0].Tradable || items[0].TradableAt != want {
		t.Fatalf("expected tradable=false with unlock time %d, got %+v", want, items[0])
	}
	// 未返回字段 → 0（未知）
	f2 := newLeaseFixture(t, routeServer(leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
			inventoryItem("2", "AK-47 | 红线", 1, "5000", 0, nil),
		}}})
	}}))
	items2, _, _ := f2.client().fetchInventory(t.Context())
	if items2[0].TradableAt != 0 {
		t.Fatalf("expected 0 unlock time when absent, got %+v", items2[0])
	}
	// 无法解析的到期时间 → 0（未知）
	f3 := newLeaseFixture(t, routeServer(leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
			inventoryItem("3", "AK-47 | 红线", 1, "5000", 0, map[string]any{
				"Tradable":        false,
				"CacheExpiration": "garbage",
			}),
		}}})
	}}))
	items3, _, _ := f3.client().fetchInventory(t.Context())
	if items3[0].TradableAt != 0 {
		t.Fatalf("expected 0 unlock time for unparseable expiry, got %+v", items3[0])
	}
}

func TestListingFreeRentMapping(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			row := listingRow("1", "a1", "tpl-1", "M4A4 | 二西莫夫", "0.71", "0", "1554.00")
			row["freeRent"] = true
			row["maxDailyRent"] = "0.71"
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{row}}})
		}},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))
	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Listings) != 1 {
		t.Fatalf("expected 1 listing, got %d", len(snap.Listings))
	}
	l := snap.Listings[0]
	if !l.FreeRent || l.PlatformMaxDailyRentFen != 71 {
		t.Fatalf("expected free-rent tag with 71-fen cap, got %+v", l)
	}
}

func TestInventoryItemNameWithWear(t *testing.T) {
	cases := []struct {
		shot, abradeStr string
		abrade          float64
		want            string
	}{
		{"AWP | 二西莫夫", "0.22", 0, "AWP | 二西莫夫 (久经沙场)"},
		{"AWP | 二西莫夫 (久经沙场)", "0.22", 0, "AWP | 二西莫夫 (久经沙场)"},
		{"AWP | 二西莫夫", "", 0.22, "AWP | 二西莫夫 (久经沙场)"},
		{"AWP | 二西莫夫", "", 0, "AWP | 二西莫夫"},
		{"AK-47", "", 0.06, "AK-47 (崭新出厂)"},
		{"AK-47", "", 0.07, "AK-47 (略有磨损)"},
		{"AK-47", "", 0.38, "AK-47 (破损不堪)"},
		{"AK-47", "", 0.45, "AK-47 (战痕累累)"},
		{"AK-47", "not-a-number", 0, "AK-47"},
	}
	for _, c := range cases {
		if got := itemNameWithWear(c.shot, c.abradeStr, c.abrade); got != c.want {
			t.Fatalf("itemNameWithWear(%q,%q,%v) = %q, want %q", c.shot, c.abradeStr, c.abrade, got, c.want)
		}
	}

	f := newLeaseFixture(t, routeServer(
		leaseRoute{invPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
				inventoryItem("22", "AWP | 二西莫夫", 407, "593.00", 0, map[string]any{
					"AssetInfo": map[string]any{"Abrade": 0.22, "AbradeStr": "0.22"},
				}),
			}}})
		}},
	))
	c := f.client()
	items, ok, err := c.readInventory(t.Context(), false)
	if err != nil || !ok || len(items) != 1 {
		t.Fatalf("readInventory: %+v %v", items, err)
	}
	if items[0].ItemName != "AWP | 二西莫夫 (久经沙场)" {
		t.Fatalf("ItemName = %q, want wear suffix", items[0].ItemName)
	}
}

func TestLeaseHTTPErrorOmitsResponseBody(t *testing.T) {
	f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "private account data", http.StatusForbidden)
	})
	c := f.client()
	_, readErr := c.leaseDo(t.Context(), sdk.OpListListings(), nil)
	_, writeErr := c.leaseDo(t.Context(), sdk.OpChangeLeasePrice(), nil)
	for _, err := range []error{readErr, writeErr} {
		if err == nil || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "private") {
			t.Fatalf("expected only HTTP status in error, got %v", err)
		}
	}
}

func TestSDKWritesNeverRetry(t *testing.T) {
	for _, op := range []sdk.Operation{sdk.OpChangeLeasePrice(), sdk.OpPublishLease(), sdk.OpEnableSublet()} {
		t.Run(op.Path, func(t *testing.T) {
			f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
			})
			_, err := f.client().leaseDo(t.Context(), op, map[string]any{})
			f.mu.Lock()
			defer f.mu.Unlock()
			if !op.Write || err == nil || len(f.requests) != 1 {
				t.Fatalf("write=%v, requests=%v, err=%v", op.Write, f.requests, err)
			}
		})
	}
}

func TestBalanceAppVersionAndUpdateHint(t *testing.T) {
	f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/common/ClientInfo/AndroidInfo":
			writeJSON(w, map[string]any{"Code": 0})
		case "/api/deviceW2":
			w.WriteHeader(http.StatusBadRequest)
		case sdk.OpGetBalance().Path:
			if got := r.Header.Get("App-Version"); got != "5.36.1" {
				t.Errorf("balance App-Version = %q", got)
			}
			writeJSON(w, map[string]any{"Code": 81234, "Msg": "请更新app至最新版本", "Data": map[string]any{"AppVersion": "5.36.2", "DownloadUrl": "unused"}})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	})
	c := f.client()
	original := c.session.Headers().Get("App-Version")
	balance, err := c.GetBalance(t.Context())
	if balance != nil || err == nil || !strings.Contains(err.Error(), "81234: 请更新app至最新版本（平台建议版本 5.36.2）") || strings.Contains(err.Error(), "unused") {
		t.Fatalf("invalid update response: %+v %v", balance, err)
	}
	if c.session.Headers().Get("App-Version") != original {
		t.Fatal("changed session defaults")
	}
}
