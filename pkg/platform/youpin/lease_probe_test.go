package youpin

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

var listingInitWhitelist = []string{
	"/api/youpin/bff/new/commodity/commodity/sell/v3/init/info",
	"/api/youpin/bff/new/commodity/commodity/sell/lease/v3/init/info",
	"/api/youpin/bff/new/commodity/commodity/lease/v3/init/info",
}

func TestRepriceInitShape_ZeroCDFields(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{precheckPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"sellingProductPropMap": map[string]any{"1": map[string]any{
						"commodityId": "1", "openSublet": 1, "subletSwitchFlag": 1,
						"subletPricingFlag": 1, "subletPreOnShelfTime": 123,
					}},
					"normalLeaseCompensationMap": map[string]any{"1": map[string]any{"compensationTypeCode": 7}},
					"ultraLongLeaseDataMap":      map[string]any{"1": map[string]any{"maxDay": 30}},
				},
			})
		}},
	))
	c := f.client()
	shape, err := c.RepriceInitShape(context.Background(), "1")
	if err != nil {
		t.Fatalf("RepriceInitShape: %v", err)
	}
	for _, field := range []string{"openSublet", "subletSwitchFlag", "subletPricingFlag", "subletPreOnShelfTime"} {
		if !strings.Contains(shape, field) {
			t.Fatalf("shape %q missing field %q", shape, field)
		}
	}
	if strings.Contains(shape, "123") {
		t.Fatalf("shape leaks response values: %q", shape)
	}
	if !strings.Contains(shape, "sellingProductPropMap") || !strings.Contains(shape, "normalLeaseCompensationMap") || !strings.Contains(shape, "ultraLongLeaseDataMap") {
		t.Fatalf("shape missing section lines: %q", shape)
	}
}

func TestZeroCDRentConfig_ValuesForCommodity(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{precheckPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"zeroCDRentConfigMap": map[string]any{"1": map[string]any{
						"zeroCDRentSwitch": 1, "pricingType": 2,
					}},
				},
			})
		}},
	))
	c := f.client()
	out, err := c.ZeroCDRentConfig(context.Background(), "1")
	if err != nil {
		t.Fatalf("ZeroCDRentConfig: %v", err)
	}
	if !strings.Contains(out, `"zeroCDRentSwitch":1`) || !strings.Contains(out, `"pricingType":2`) {
		t.Fatalf("zero-CD config values missing: %q", out)
	}
}

func TestZeroCDRentConfig_MissingRow(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{precheckPath, func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{}})
		}},
	))
	c := f.client()
	if _, err := c.ZeroCDRentConfig(context.Background(), "1"); err == nil {
		t.Fatal("expected error for missing zero-CD config row")
	}
}

func TestListingInitCandidates_OnlyWhitelistPaths(t *testing.T) {
	f := newLeaseFixture(t, routeServer(
		leaseRoute{listingInitWhitelist[0], func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 0, "data": map[string]any{"zeroCD": true}})
		}},
		leaseRoute{listingInitWhitelist[1], func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{"code": 1234, "msg": "no such flow"})
		}},
	))
	c := f.client()
	out, err := c.ListingInitCandidateShapes(context.Background(), "10000000001")
	if err != nil {
		t.Fatalf("ListingInitCandidateShapes: %v", err)
	}
	if !strings.Contains(out, "path="+listingInitWhitelist[0]+" code=0") || !strings.Contains(out, "zeroCD") {
		t.Fatalf("success line malformed: %q", out)
	}
	if !strings.Contains(out, "1234") {
		t.Fatalf("api-code error not recorded verbatim: %q", out)
	}
	if !strings.Contains(out, "404") {
		t.Fatalf("http error not recorded verbatim: %q", out)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, req := range f.requests {
		path := strings.TrimPrefix(req, "POST ")
		allowed := false
		for _, wl := range listingInitWhitelist {
			if path == wl {
				allowed = true
				break
			}
		}
		if !allowed {
			t.Fatalf("client probed non-whitelisted path %q", path)
		}
	}
}
