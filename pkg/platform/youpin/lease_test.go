package youpin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// leaseFixture is a minimal request-recording test server for lease adapter
// contract tests.
type leaseFixture struct {
	srv      *httptest.Server
	mu       sync.Mutex
	requests []string // "METHOD path" per request
	bodies   []map[string]any
	handler  func(w http.ResponseWriter, r *http.Request)
}

func newLeaseFixture(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *leaseFixture {
	t.Helper()
	f := &leaseFixture{handler: handler}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			f.bodies = append(f.bodies, body)
			// restore the body so handlers can read pageIndex etc.
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		f.mu.Unlock()
		f.handler(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *leaseFixture) client() *Client {
	c := New("test-token", logfx.NewNop())
	c.BaseURL = f.srv.URL
	return c
}

// bodyFor returns the body of the n-th request (0-based) to path.
func (f *leaseFixture) bodyFor(path string, occurrence int) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for i, p := range f.requests {
		if strings.HasSuffix(p, " "+path) && n == occurrence {
			if i < len(f.bodies) {
				return f.bodies[i]
			}
			return nil
		}
		if strings.HasSuffix(p, " "+path) {
			n++
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonNum(s string) json.Number { return json.Number(s) }

// ---------------------------------------------------------------------------
// Routing helpers: each fixture handler routes by path.
// ---------------------------------------------------------------------------

type leaseRoute struct {
	path    string
	handler func(w http.ResponseWriter, r *http.Request)
}

// routeServer builds a handler that dispatches by exact path prefix match.
func routeServer(routes ...leaseRoute) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, rt := range routes {
			if r.URL.Path == rt.path {
				rt.handler(w, r)
				return
			}
		}
		if r.URL.Path == dueListPath {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
			return
		}
		http.NotFound(w, r)
	}
}

const (
	invPath       = "/api/commodity/Inventory/GetUserInventoryDataListV3"
	leasedPath    = "/api/youpin/bff/trade/v1/order/lease/out/list"
	subletPath    = "/api/youpin/bff/trade/v1/order/lease/sublet/canEnable/list"
	leaseListPath = "/api/youpin/bff/new/commodity/v1/commodity/list/lease"
	dueListPath   = "/api/youpin/bff/new/commodity/v1/commodity/zero/cd/soon/due/list"
	zeroListPath  = "/api/youpin/bff/new/commodity/v1/commodity/list/zeroCDLease"
)

func inventoryItem(id, name string, tplID int64, markPrice string, status int64, extra map[string]any) map[string]any {
	m := map[string]any{
		"SteamAssetId": jsonNum(id),
		"ShotName":     name,
		"Tradable":     true,
		"AssetStatus":  status,
		"TemplateInfo": map[string]any{"Id": tplID, "MarkPrice": jsonNum(markPrice)},
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func leasedOutRow(orderID string, status string, endTime int64) map[string]any {
	return map[string]any{
		"orderId": jsonNum(orderID),
		"status":  status,
		"endTime": jsonNum(fmt.Sprintf("%d", endTime)),
	}
}

func listingRow(id, assetID, tplID, name string, short, long, deposit string) map[string]any {
	m := map[string]any{
		"id":               id,
		"steamAssetId":     assetID,
		"templateId":       tplID,
		"name":             name,
		"shortLeaseAmount": jsonNum(short),
		"longLeaseAmount":  jsonNum(long),
		"depositAmount":    jsonNum(deposit),
		"leaseMaxDays":     30,
		"commodityCanSell": false,
		"referencePrice":   "¥123.45",
	}
	return m
}

// ---------------------------------------------------------------------------
// Task 2 tests
// ---------------------------------------------------------------------------

func TestSnapshot_Inventory(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"Code": 0,
				"Data": map[string]any{"ItemsInfos": []map[string]any{
					inventoryItem("111", "AK-47 | Redline", 1, "12.34", 0, nil),
					inventoryItem("222", "M4A1-S | Guardian", 2, "9.00", 2, nil),
				}},
			})
		}},
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{}}})
		}},
		leaseRoute{path: subletPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{}}})
		}},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Inventory) != 2 {
		t.Fatalf("expected 2 inventory items, got %d", len(snap.Inventory))
	}
	if snap.Inventory[0].AssetID != "111" || snap.Inventory[0].TemplateID != "1" {
		t.Fatalf("unexpected first item mapping: %+v", snap.Inventory[0])
	}
	if snap.Inventory[0].MarkPrice != 1234 {
		t.Fatalf("expected MarkPrice 1234 fen, got %d", snap.Inventory[0].MarkPrice)
	}
	// refresh payload
	body := f.bodyFor(invPath, 0)
	if body["IsRefresh"] != true || toI64(body["RefreshType"]) != 2 {
		t.Fatalf("expected IsRefresh:true and RefreshType:2 in payload, got %v", body)
	}
	if toI64(body["pageIndex"]) != 1 || toI64(body["pageSize"]) != 1000 {
		t.Fatalf("unexpected inventory paging payload: %v", body)
	}
}

func TestSnapshot_BanLeasePermission(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{
				inventoryItem("111", "蝴蝶刀（★） | 自由之手", 62038, "2996", 0, map[string]any{"BanLease": false}),
				inventoryItem("222", "蝴蝶刀（★） | 自由之手", 62038, "2996", 0, map[string]any{"BanLease": true}),
				inventoryItem("333", "蝴蝶刀（★） | 自由之手", 62038, "2996", 0, map[string]any{"IsCanLease": true, "BanLease": true}),
			}}})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))
	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Inventory) != 3 {
		t.Fatalf("inventory count: %d", len(snap.Inventory))
	}
	if !snap.Inventory[0].Leasable || snap.Inventory[0].LeaseFlagMissing {
		t.Fatalf("BanLease=false should explicitly allow listing: %+v", snap.Inventory[0])
	}
	for _, item := range snap.Inventory[1:] {
		if item.Leasable || item.LeaseFlagMissing {
			t.Fatalf("BanLease=true must block listing: %+v", item)
		}
	}
}

func TestSnapshot_CategoryAndDepositRange(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"Code": 0,
				"Data": map[string]any{"ItemsInfos": []map[string]any{
					inventoryItem("1", "蝴蝶刀（★） | 虎牙", 1, "1.00", 0, map[string]any{
						"IsCanLease":      true,
						"minLeaseDeposit": jsonNum("1000.00"),
						"maxLeaseDeposit": jsonNum("50000.00"),
						"depositStep":     jsonNum("100.00"),
						"depositOrigin":   jsonNum("1000.00"),
					}),
					inventoryItem("2", "运动手套（★） | 交运", 2, "1.00", 0, nil),
					inventoryItem("3", "AK-47 | Redline", 3, "1.00", 0, nil),
				}},
			})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	items := snap.Inventory
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if items[0].Category != "knife" {
		t.Fatalf("expected knife category, got %q", items[0].Category)
	}
	if items[1].Category != "gloves" {
		t.Fatalf("expected gloves category, got %q", items[1].Category)
	}
	if items[2].Category != "rifle" {
		t.Fatalf("expected rifle category, got %q", items[2].Category)
	}
	if !items[0].Leasable {
		t.Fatal("expected first item leasable via IsCanLease")
	}
	if items[1].Leasable || items[2].Leasable {
		t.Fatal("expected items without lease evidence to be non-leasable")
	}
	rng := items[0].DepositRange
	if rng == nil {
		t.Fatal("expected deposit range on first item")
	}
	if rng.MinFen != 100000 || rng.MaxFen != 5000000 || rng.StepFen != 10000 || rng.OriginFen != 100000 {
		t.Fatalf("unexpected deposit range: %+v", rng)
	}
	if items[2].DepositRange != nil {
		t.Fatalf("expected nil deposit range without fields, got %+v", items[2].DepositRange)
	}
}

func emptyListHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{}}})
}

func TestSnapshot_LeasedOutPagination(t *testing.T) {
	var leasedCalls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			leasedCalls++
			var page int64 = 1
			if b := readBody(r); b["pageIndex"] != nil {
				page = toI64(b["pageIndex"])
			}
			rows := []any{}
			switch page {
			case 1:
				for i := 0; i < 50; i++ {
					rows = append(rows, leasedOutRow(fmt.Sprintf("%d", i), "租赁中", 1736000000000))
				}
			case 2:
				for i := 50; i < 75; i++ {
					rows = append(rows, leasedOutRow(fmt.Sprintf("%d", i), "租赁中", 1736000000000))
				}
			}
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": rows}})
		}},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.LeasedOut) != 75 {
		t.Fatalf("expected 75 leased-out orders, got %d", len(snap.LeasedOut))
	}
	if leasedCalls != 2 {
		t.Fatalf("expected 2 leased-out pages, got %d", leasedCalls)
	}
	if !snap.Complete[platform.LeaseSourceLeasedOut] {
		t.Fatal("expected leased_out complete")
	}
}

func TestSnapshot_LeasedOutExcludesTerminal(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
				leasedOutRow("1", "租赁中", 1736000000000),
				leasedOutRow("2", "已归还", 1736000000000),
				leasedOutRow("3", "已买断", 1736000000000),
			}}})
		}},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.LeasedOut) != 1 || snap.LeasedOut[0].OrderID != "1" {
		t.Fatalf("expected only active order, got %+v", snap.LeasedOut)
	}
}

func TestSnapshot_ZeroCDPagination(t *testing.T) {
	var subletCalls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: func(w http.ResponseWriter, r *http.Request) {
			subletCalls++
			b := readBody(r)
			rows := []any{}
			if toI64(b["pageIndex"]) == 1 {
				for i := 0; i < 20; i++ {
					rows = append(rows, map[string]any{
						"orderId":       jsonNum(fmt.Sprintf("%d", i)),
						"commodityInfo": map[string]any{"name": "AK-47 | Redline"},
					})
				}
			}
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": rows}})
		}},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.SubletCandidates) != 20 {
		t.Fatalf("expected 20 candidates, got %d", len(snap.SubletCandidates))
	}
	if snap.SubletCandidates[0].OrderID != "0" {
		t.Fatalf("unexpected candidate mapping: %+v", snap.SubletCandidates[0])
	}
	if subletCalls != 2 {
		t.Fatalf("expected 2 sublet pages (second empty), got %d", subletCalls)
	}
	if !snap.Complete[platform.LeaseSourceSublet] {
		t.Fatal("expected sublet complete")
	}
}

func TestSnapshot_ListingsBothChannels(t *testing.T) {
	var leaseCalls, zeroCalls int
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			leaseCalls++
			b := readBody(r)
			rows := []any{}
			switch toI64(b["pageIndex"]) {
			case 1:
				for i := 0; i < 100; i++ {
					rows = append(rows, listingRow(fmt.Sprintf("%d", i), fmt.Sprintf("a%d", i), "tpl-1", "AK-47 | Redline", "0.05", "0.04", "12.34"))
				}
			case 2:
				for i := 100; i < 130; i++ {
					rows = append(rows, listingRow(fmt.Sprintf("%d", i), fmt.Sprintf("a%d", i), "tpl-1", "AK-47 | Redline", "0.05", "0.04", "12.34"))
				}
			}
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": rows}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			zeroCalls++
			b := readBody(r)
			if toI64(b["pageIndex"]) == 2 {
				writeJSON(w, map[string]any{"code": apiCodeEmptyList})
				return
			}
			rows := []any{}
			for i := 0; i < 100; i++ {
				rows = append(rows, listingRow(fmt.Sprintf("z%d", i), fmt.Sprintf("za%d", i), "tpl-2", "蝴蝶刀（★） | 虎牙", "0.10", "0.09", "100.00"))
			}
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": rows}})
		}},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Listings) != 230 {
		t.Fatalf("expected 230 listings, got %d", len(snap.Listings))
	}
	var normal, zero int
	for _, l := range snap.Listings {
		switch l.Channel {
		case platform.LeaseChannelNormal:
			normal++
		case platform.LeaseChannelZeroCD:
			zero++
		default:
			t.Fatalf("unexpected channel %q", l.Channel)
		}
	}
	if normal != 130 || zero != 100 {
		t.Fatalf("expected 130 lease + 100 zero_cd, got %d + %d", normal, zero)
	}
	if snap.Listings[0].CommodityID != "0" || snap.Listings[0].AssetID != "a0" {
		t.Fatalf("unexpected listing mapping: %+v", snap.Listings[0])
	}
	if snap.Listings[130].CommodityID != "z0" {
		t.Fatalf("unexpected zero-cd commodity: %+v", snap.Listings[130])
	}
	if leaseCalls != 2 || zeroCalls != 2 {
		t.Fatalf("expected 2 lease + 2 zero pages, got %d + %d", leaseCalls, zeroCalls)
	}
	if !snap.Complete[platform.LeaseSourceListings] {
		t.Fatal("expected listings complete")
	}
}

func TestSnapshot_MoneyConversion(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
				listingRow("1", "a1", "tpl-1", "AK-47 | Redline", "0.05", "0", "12.34"),
			}}})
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
	if l.ShortDailyRent != 5 {
		t.Fatalf("expected 5 fen, got %d", l.ShortDailyRent)
	}
	if l.Deposit != 1234 {
		t.Fatalf("expected 1234 fen, got %d", l.Deposit)
	}
	if l.LongDailyRent != nil {
		t.Fatalf("expected nil long rent for 0, got %v", *l.LongDailyRent)
	}
	if l.ReferencePrice != 12345 {
		t.Fatalf("expected 12345 fen reference, got %d", l.ReferencePrice)
	}
}

func TestSnapshot_IncompleteSource(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 3, "Msg": "boom"})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot should not fail on single-source errors: %v", err)
	}
	if snap.Complete[platform.LeaseSourceInventory] {
		t.Fatal("expected inventory incomplete")
	}
	if len(snap.Errors) == 0 {
		t.Fatal("expected errors recorded")
	}
	if !snap.Complete[platform.LeaseSourceLeasedOut] ||
		!snap.Complete[platform.LeaseSourceSublet] ||
		!snap.Complete[platform.LeaseSourceListings] {
		t.Fatalf("expected other sources complete: %+v", snap.Complete)
	}
}

func TestSnapshot_LoginExpired(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": apiCodeSessionExpired, "Msg": "expired"})
		}},
		leaseRoute{path: leasedPath, handler: emptyListHandler},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	_, err := f.client().Snapshot(context.Background())
	if err == nil || !strings.Contains(err.Error(), "session expired") {
		t.Fatalf("expected session expired error, got %v", err)
	}
}

func TestSnapshot_PageIntegrity(t *testing.T) {
	t.Run("duplicate page stops with incomplete", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
			}},
			leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
				rows := []any{}
				for i := 0; i < 50; i++ {
					rows = append(rows, leasedOutRow(fmt.Sprintf("%d", i), "租赁中", 1))
				}
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": rows}})
			}},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: emptyListHandler},
			leaseRoute{path: zeroListPath, handler: emptyListHandler},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		t.Logf("errors=%v", snap.Errors)
		if snap.Complete[platform.LeaseSourceLeasedOut] {
			t.Fatal("expected leased_out incomplete on duplicate page")
		}
		if len(snap.LeasedOut) != 50 {
			t.Fatalf("expected first page rows kept, got %d", len(snap.LeasedOut))
		}
	})

	t.Run("second page failure incomplete", func(t *testing.T) {
		var calls int
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
			}},
			leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls >= 2 {
					http.Error(w, "boom", 400)
					return
				}
				rows := []any{}
				for i := 0; i < 50; i++ {
					rows = append(rows, leasedOutRow(fmt.Sprintf("%d", i), "租赁中", 1))
				}
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": rows}})
			}},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: emptyListHandler},
			leaseRoute{path: zeroListPath, handler: emptyListHandler},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		if snap.Complete[platform.LeaseSourceLeasedOut] {
			t.Fatal("expected leased_out incomplete on mid-page failure")
		}
		if len(snap.LeasedOut) != 50 {
			t.Fatalf("expected first page kept, got %d", len(snap.LeasedOut))
		}
	})

	t.Run("full inventory page without total is incomplete", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				items := []any{}
				for i := 0; i < 1000; i++ {
					items = append(items, inventoryItem(fmt.Sprintf("%d", i), "AK-47 | Redline", 1, "0.01", 0, nil))
				}
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": items}})
			}},
			leaseRoute{path: leasedPath, handler: emptyListHandler},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: emptyListHandler},
			leaseRoute{path: zeroListPath, handler: emptyListHandler},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		if snap.Complete[platform.LeaseSourceInventory] {
			t.Fatal("expected inventory incomplete when full page without total")
		}
	})

	t.Run("full inventory page with matching total is complete", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				items := []any{}
				for i := 0; i < 1000; i++ {
					items = append(items, inventoryItem(fmt.Sprintf("%d", i), "AK-47 | Redline", 1, "0.01", 0, nil))
				}
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": items, "Total": jsonNum("1000")}})
			}},
			leaseRoute{path: leasedPath, handler: emptyListHandler},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: emptyListHandler},
			leaseRoute{path: zeroListPath, handler: emptyListHandler},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		if !snap.Complete[platform.LeaseSourceInventory] {
			t.Fatal("expected inventory complete when total matches")
		}
	})

	t.Run("single listings channel failure", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
			}},
			leaseRoute{path: leasedPath, handler: emptyListHandler},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
					listingRow("1", "a1", "tpl-1", "AK-47 | Redline", "0.05", "0", "12.34"),
				}}})
			}},
			leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", 400)
			}},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		t.Logf("errors=%v", snap.Errors)
		if snap.Complete[platform.LeaseSourceListings] {
			t.Fatal("expected listings incomplete when one channel fails")
		}
		if len(snap.Listings) != 1 || snap.Listings[0].CommodityID != "1" {
			t.Fatalf("expected successful channel rows kept, got %+v", snap.Listings)
		}
	})
}

func TestSnapshot_Identity(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
				map[string]any{"orderId": jsonNum("3887274681899999999"), "status": "租赁中", "endTime": jsonNum("1736000000000")},
				// asset missing → empty string; subletEnabled missing → nil
				map[string]any{"orderId": jsonNum("2"), "status": "租赁中"},
			}}})
		}},
		leaseRoute{path: subletPath, handler: emptyListHandler},
		leaseRoute{path: leaseListPath, handler: emptyListHandler},
		leaseRoute{path: zeroListPath, handler: emptyListHandler},
	))

	snap, err := f.client().Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.LeasedOut) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(snap.LeasedOut))
	}
	if snap.LeasedOut[0].OrderID != "3887274681899999999" {
		t.Fatalf("long id mangled: %q", snap.LeasedOut[0].OrderID)
	}
	if snap.LeasedOut[0].AssetID != "" {
		t.Fatalf("expected empty asset id when missing, got %q", snap.LeasedOut[0].AssetID)
	}
	if snap.LeasedOut[0].SubletEnabled != nil {
		t.Fatalf("expected nil subletEnabled when missing, got %v", *snap.LeasedOut[0].SubletEnabled)
	}
	if snap.LeasedOut[1].ExpiresAt != 0 {
		t.Fatalf("expected 0 expires for unknown, got %d", snap.LeasedOut[1].ExpiresAt)
	}
}

func TestSnapshot_InvalidMoney(t *testing.T) {
	cases := []struct {
		name    string
		deposit string
		short   string
	}{
		{"sub-fen rejected", "12.341", "0.05"},
		{"negative rejected", "-1.00", "0.05"},
		{"overflow rejected", "99999999999999999999.99", "0.05"},
		{"invalid format rejected", "abc", "0.05"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newLeaseFixture(t, routeServer(
				leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
					writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
				}},
				leaseRoute{path: leasedPath, handler: emptyListHandler},
				leaseRoute{path: subletPath, handler: emptyListHandler},
				leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
					writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
						listingRow("1", "a1", "tpl-1", "AK-47 | Redline", tc.short, "0", tc.deposit),
					}}})
				}},
				leaseRoute{path: zeroListPath, handler: emptyListHandler},
			))
			snap, err := f.client().Snapshot(context.Background())
			if err != nil {
				t.Fatalf("Snapshot: %v", err)
			}
			if snap.Complete[platform.LeaseSourceListings] {
				t.Fatalf("expected listings incomplete for invalid money %q", tc.deposit)
			}
			if len(snap.Errors) == 0 {
				t.Fatal("expected error recorded")
			}
		})
	}

	t.Run("trailing zeros allowed", func(t *testing.T) {
		f := newLeaseFixture(t, routeServer(
			leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
			}},
			leaseRoute{path: leasedPath, handler: emptyListHandler},
			leaseRoute{path: subletPath, handler: emptyListHandler},
			leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{
					listingRow("1", "a1", "tpl-1", "AK-47 | Redline", "0.050", "0", "12.340"),
				}}})
			}},
			leaseRoute{path: zeroListPath, handler: emptyListHandler},
		))
		snap, err := f.client().Snapshot(context.Background())
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		t.Logf("errors=%v", snap.Errors)
		if !snap.Complete[platform.LeaseSourceListings] {
			t.Fatal("expected listings complete for trailing-zero amounts")
		}
		if snap.Listings[0].ShortDailyRent != 5 || snap.Listings[0].Deposit != 1234 {
			t.Fatalf("unexpected conversion: %+v", snap.Listings[0])
		}
	})
}

func TestOrderSnapshot_Endpoints(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: invPath, handler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("OrderSnapshot must not call inventory")
			writeJSON(w, map[string]any{"Code": 0, "Data": map[string]any{"ItemsInfos": []any{}}})
		}},
		leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
			order := leasedOutRow("1", "租赁中", 1736000000000)
			order["enabledSubletStatus"] = 0
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
				order,
			}}})
		}},
		leaseRoute{path: subletPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
				map[string]any{"orderId": jsonNum("1"), "commodityInfo": map[string]any{"name": "AK-47 | Redline"}},
			}}})
		}},
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("OrderSnapshot must not call listings")
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("OrderSnapshot must not call listings")
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
	))

	snap, err := f.client().OrderSnapshot(context.Background())
	if err != nil {
		t.Fatalf("OrderSnapshot: %v", err)
	}
	if len(snap.LeasedOut) != 1 || len(snap.SubletCandidates) != 1 {
		t.Fatalf("unexpected order snapshot: %+v", snap)
	}
	if snap.LeasedOut[0].SubletEnabled == nil || *snap.LeasedOut[0].SubletEnabled {
		t.Fatalf("expected explicit disabled sublet state, got %+v", snap.LeasedOut[0])
	}
	if snap.Complete[platform.LeaseSourceInventory] || snap.Complete[platform.LeaseSourceListings] {
		t.Fatalf("expected non-order sources incomplete: %+v", snap.Complete)
	}
	if !snap.Complete[platform.LeaseSourceLeasedOut] || !snap.Complete[platform.LeaseSourceSublet] {
		t.Fatalf("expected order sources complete: %+v", snap.Complete)
	}
}

// ---------------------------------------------------------------------------
// helpers for tests
// ---------------------------------------------------------------------------

func readBody(r *http.Request) map[string]any {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	return body
}

func toI64(v any) int64 {
	n, ok := v.(json.Number)
	if !ok {
		if f, ok2 := v.(float64); ok2 {
			return int64(f)
		}
		return 0
	}
	i, _ := n.Int64()
	return i
}

func TestSoonDueListingsMerge(t *testing.T) {
	row := func(id string) any { return listingRow(id, id, "123", "AK-47", "1.00", "0.80", "12.34") }
	var dueBody map[string]any
	dueCalls := 0
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{row("1")}}})
		}},
		leaseRoute{path: dueListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			dueCalls++
			dueBody = readBody(r)
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"totalPages": nil, "commodityInfoList": []any{row("1"), row("2")}}})
		}},
	))
	rows, ok, err := f.client().fetchAllListings(t.Context())
	if err != nil || !ok || len(rows) != 2 || !rows[0].SoonDue || !rows[1].SoonDue || rows[1].Channel != platform.LeaseChannelZeroCD {
		t.Fatalf("%+v %v %v", rows, ok, err)
	}
	if dueCalls != 1 || dueBody["pageCode"] != soonDuePageCode || dueBody["pageIndex"] != nil || dueBody["pageSize"] != nil {
		t.Fatalf("unexpected soon-due request: calls=%d body=%+v", dueCalls, dueBody)
	}
}

func TestSoonDueFailureDoesNotBlockListings(t *testing.T) {
	row := listingRow("1", "asset-1", "123", "AK-47", "1.00", "0.80", "12.34")
	f := newLeaseFixture(t, routeServer(
		leaseRoute{path: leaseListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{row}}})
		}},
		leaseRoute{path: zeroListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"commodityInfoList": []any{}}})
		}},
		leaseRoute{path: dueListPath, handler: func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 5001, "msg": "灰度不可用"})
		}},
	))
	rows, complete, err := f.client().fetchAllListings(t.Context())
	if err == nil || !complete || len(rows) != 1 || rows[0].CommodityID != "1" {
		t.Fatalf("soon-due failure must not clear main listings: rows=%+v complete=%v err=%v", rows, complete, err)
	}
	state, inspectErr := f.client().Inspect(t.Context(), platform.TargetRef{Kind: "listing", CommodityID: "1"})
	if inspectErr != nil || !state.Found || !state.SourceComplete {
		t.Fatalf("inspect must ignore optional soon-due failure when found: state=%+v err=%v", state, inspectErr)
	}
	missing, inspectErr := f.client().Inspect(t.Context(), platform.TargetRef{Kind: "listing", CommodityID: "missing"})
	if inspectErr != nil || missing.Found || missing.SourceComplete {
		t.Fatalf("missing listing must stay incomplete when soon-due feed failed: state=%+v err=%v", missing, inspectErr)
	}
	missingAsset, inspectErr := f.client().Inspect(t.Context(), platform.TargetRef{Kind: "asset_listing", AssetID: "asset-missing"})
	if inspectErr != nil || missingAsset.Found || missingAsset.SourceComplete {
		t.Fatalf("missing asset listing must stay incomplete when soon-due feed failed: state=%+v err=%v", missingAsset, inspectErr)
	}
}

func TestOrderDailyRentAndSubletDelivery(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
			map[string]any{
				"orderId": "1", "orderStatus": orderStatusRenting, "orderSubStatus": orderSubStatusRenting,
				"orderStatusDesc": "租赁中", "leaseDaysDesc": "8天", "leaseAmountDesc": "¥0.31",
				"leaseExpireTimestamp": 1798332998000,
				"commodityInfo":        map[string]any{"shortLeasePrice": 31, "longLeasePrice": 31, "commodityHashName": "AWP | Redline (Minimal Wear)"},
			},
			map[string]any{"orderId": "2", "orderStatus": orderStatusReturning, "orderSubStatus": orderSubStatusSubletTransfer, "orderStatusDesc": "待对方确认报价，转租饰品"},
			map[string]any{"orderId": "3", "orderStatus": orderStatusReturning, "orderSubStatus": orderSubStatusRenting, "orderStatusDesc": "归还中"},
			map[string]any{"orderId": "4", "orderSubStatusName": orderSubStatusNameTransfer},
			map[string]any{"orderId": "5", "orderStatusDesc": "已归还"},
		}}})
	}}))
	rows, summary, ok, err := f.client().fetchLeasedOut(t.Context())
	if err != nil || !ok || summary != nil || len(rows) != 4 ||
		rows[0].DailyRentFen == nil || *rows[0].DailyRentFen != 31 || rows[0].LeaseDays != 8 || rows[0].MarketHashName != "AWP | Redline (Minimal Wear)" || rows[0].ExpiresAt != 1798332998000 || rows[0].ReferencePrice != 0 ||
		rows[0].OrderStatus != "租赁中" || rows[1].OrderStatus != "待对方确认报价，转租饰品" ||
		rows[2].OrderStatus != "归还中" || rows[3].OrderStatus != "转交中" ||
		rows[0].SubletPendingDelivery || !rows[1].SubletPendingDelivery || rows[2].SubletPendingDelivery || !rows[3].SubletPendingDelivery {
		t.Fatalf("%+v %v %v %v", rows, summary, ok, err)
	}
}

func TestOrderDailyRentPrefersLeaseAmountDesc(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
			map[string]any{
				"orderId": "1", "orderStatusDesc": "租赁中", "leaseAmountDesc": "¥0.50",
				"commodityInfo": map[string]any{"shortLeasePrice": 31},
			},
			map[string]any{
				"orderId": "2", "orderStatusDesc": "租赁中",
				"commodityInfo": map[string]any{"shortLeasePrice": 31},
			},
		}}})
	}}))
	rows, _, ok, err := f.client().fetchLeasedOut(t.Context())
	if err != nil || !ok || len(rows) != 2 ||
		rows[0].DailyRentFen == nil || *rows[0].DailyRentFen != 50 ||
		rows[1].DailyRentFen == nil || *rows[1].DailyRentFen != 31 {
		t.Fatalf("%+v %v %v", rows, ok, err)
	}
}

func TestOrderDailyRentFallbackLeaseAmountDesc(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"orderDataList": []any{
			map[string]any{"orderId": "1", "orderStatusDesc": "租赁中", "leaseAmountDesc": "¥1.20"},
		}}})
	}}))
	rows, _, ok, err := f.client().fetchLeasedOut(t.Context())
	if err != nil || !ok || len(rows) != 1 || rows[0].DailyRentFen == nil || *rows[0].DailyRentFen != 120 {
		t.Fatalf("%+v %v %v", rows, ok, err)
	}
}

func TestLeaseOrderSummaryFromStatisticsDesc(t *testing.T) {
	f := newLeaseFixture(t, routeServer(leaseRoute{path: leasedPath, handler: func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"code": 0, "data": map[string]any{
			"statisticsDataDesc": "件数：2｜价值：¥123.45｜总租金：¥1.20/天",
			"orderDataList":      []any{map[string]any{"orderId": "1", "orderStatusDesc": "租赁中"}},
		}})
	}}))
	rows, summary, ok, err := f.client().fetchLeasedOut(t.Context())
	if err != nil || !ok || len(rows) != 1 || summary == nil ||
		summary.Orders != 2 || summary.ValueFen != 12345 || summary.RentFen != 120 {
		t.Fatalf("rows=%+v summary=%+v ok=%v err=%v", rows, summary, ok, err)
	}
	if parseLeaseStatistics("") != nil || parseLeaseStatistics("件数：1｜价值：¥--｜总租金：¥0.00/天") != nil {
		t.Fatal("invalid statisticsDataDesc must not parse")
	}
}

func TestPreviewSnapshotOrderTodos(t *testing.T) {
	const path = "/api/youpin/bff/trade/todo/v1/orderTodo/list"
	f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/Account/getUserInfo":
			_, _ = fmt.Fprint(w, `{"Code":0,"Data":{"UserId":12345}}`)
		case path:
			var request map[string]any
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if r.Method != "POST" || len(request) != 4 || request["userId"] != float64(12345) || request["pageSize"] != float64(20) {
				t.Errorf("unexpected request %+v", request)
			}
			if request["pageIndex"] == float64(1) {
				items := make([]map[string]any, 20)
				for i := range items {
					items[i] = map[string]any{"orderNo": fmt.Sprint(i + 1), "commodityName": "M9", "message": "待您发送报价"}
				}
				writeJSON(w, map[string]any{"code": 0, "data": items})
			} else {
				_, _ = fmt.Fprint(w, `{"code":0,"data":[{"orderNo":"20"},{"orderNo":90071992547409933,"commodityName":"AK","message":"待确认"}]}`)
			}
		default:
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"ItemsInfos":[],"orderDataList":[],"commodityInfoList":[]}}`)
		}
	})
	c := f.client()
	snap, err := c.PreviewSnapshot(t.Context())
	if err != nil || len(snap.OrderTodos) != 21 {
		t.Fatalf("todos=%d errors=%v err=%v", len(snap.OrderTodos), snap.Errors, err)
	}
	if snap.OrderTodos[0].Message != "待您发送报价" || snap.OrderTodos[20].OrderNo != "90071992547409933" || snap.OrderTodos[20].ItemName != "AK" {
		t.Fatal("unexpected todo mapping")
	}
	for i := 0; i < 2; i++ {
		body := f.bodyFor(path, i)
		if body["pageIndex"] != float64(i+1) || body["Sessionid"] != c.session.DeviceID() {
			t.Errorf("incorrect pagination or session on page %d", i+1)
		}
	}
}

func TestOrderTodoEmptyAndInvalid(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"code":0,"data":[]}`, true},
		{`{"code":0,"data":null}`, false},
		{`{"code":0,"data":[{"message":"no order number"}]}`, false},
		{`{"code":500,"data":[]}`, false},
	} {
		f := newLeaseFixture(t, func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, tc.body) })
		c := f.client()
		c.userID = 123
		todos, err := c.fetchOrderTodos(t.Context())
		if (err == nil) != tc.valid || len(todos) != 0 {
			t.Fatalf("response %s: %v %+v", tc.body, err, todos)
		}
	}
}
