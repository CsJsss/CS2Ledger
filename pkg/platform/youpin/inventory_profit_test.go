package youpin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

func trendClient(t *testing.T, pages ...string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ PageIndex, PageSize, QueryType int }
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.PageSize != 50 || req.QueryType != 1 || req.PageIndex < 1 || req.PageIndex > len(pages) {
			t.Error("invalid page", req)
			http.Error(w, "invalid", 400)
			return
		}
		if _, err := w.Write([]byte(pages[req.PageIndex-1])); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	c := New("test", logfx.NewNop())
	c.BaseURL = server.URL
	return c
}

const trendFirst = `{"code":0,"data":{"lastPageFlag":0,"totalPages":1,"profitAndLossTotal":"-40","profitAndLossRangeTotal":"-1.43","ownNoneBuyPriceCount":1,"rentedNoneBuyPriceCount":2,"itemsInfos":[{"templateUniqueKey":"a","commodityName":"A","assetMergeCount":1,"assetBuyPrice":"2810","marketPrice":"2770","profitAndLossPrice":"-40","profitAndLossRange":"-1.43"}]}}`

func TestInventoryProfits(t *testing.T) {
	c := trendClient(t, trendFirst, `{"code":0,"data":{"lastPageFlag":1,"itemsInfos":[{"templateUniqueKey":"b","commodityName":"B","assetMergeCount":3,"assetBuyPrice":"","marketPrice":"0","profitAndLossPrice":"","profitAndLossRange":""}]}}`)
	s, items, err := c.GetInventoryProfits(context.Background())
	if err != nil || len(items) != 2 || s.MissingCost != 3 || *s.Profit != -4000 || *s.ProfitBP != -143 {
		t.Fatal(s, items, err)
	}
	a, b := items[0], items[1]
	if *a.BuyPrice != 281000 || *a.MarketPrice != 277000 || *a.Change != -4000 || *a.ChangeBP != -143 || b.BuyPrice != nil || b.Change != nil || b.ChangeBP != nil || *b.MarketPrice != 0 {
		t.Fatal(items)
	}
}
func TestInventoryProfitsIncomplete(t *testing.T) {
	for _, second := range []string{trendFirst, `{"code":123}`, `{"code":0,"data":{"itemsInfos":[],"lastPageFlag":0}}`} {
		if _, items, err := trendClient(t, trendFirst, second).GetInventoryProfits(context.Background()); err == nil || items != nil {
			t.Fatal(items, err)
		}
	}
}
