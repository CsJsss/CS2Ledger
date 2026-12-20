package youpin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	sdk "github.com/CsJsss/cs2-uuyp-sdk/generated/go"
)

// Both yuan and percentage points have two decimal places on this endpoint.
func trendValues(raw ...string) ([]*int64, error) {
	values := make([]*int64, len(raw))
	for i, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		magnitude, negative := strings.CutPrefix(s, "-")
		n, err := yuanToFen(json.Number(magnitude))
		if err != nil {
			return nil, err
		}
		if negative {
			n = -n
		}
		values[i] = &n
	}
	return values, nil
}

func (c *Client) GetInventoryProfits(ctx context.Context) (model.InventoryProfitSnapshot, []model.InventoryProfit, error) {
	var summary model.InventoryProfitSnapshot
	var items []model.InventoryProfit
	seen := make(map[string]bool)
	// The captured totals disagree with page size. Use the explicit last-page indicator.
	for page := int32(1); page <= 500; page++ {
		var resp sdk.InventoryTrendResponse
		if err := c.call(ctx, sdk.OpGetInventoryTrend(), nil, sdk.NewInventoryTrendQuery(page, 50, 1), &resp); err != nil {
			return summary, nil, err
		}
		d := resp.Data
		if resp.Code != 0 || d == nil || d.ItemsInfos == nil || (d.LastPageFlag != 0 && d.LastPageFlag != 1) {
			return summary, nil, fmt.Errorf("悠悠持仓收益第 %d 页响应异常 (code=%d)", page, resp.Code)
		}
		if page == 1 {
			totals, err := trendValues(d.GetBuyPriceTotal(), d.GetMarketPriceTotal(), d.GetProfitAndLossTotal(), d.GetProfitAndLossRangeTotal())
			if err != nil {
				return summary, nil, err
			}
			summary = model.InventoryProfitSnapshot{
				Cost: totals[0], MarketValue: totals[1],
				Profit: totals[2], ProfitBP: totals[3],
				MissingCost: d.GetOwnNoneBuyPriceCount() + d.GetRentedNoneBuyPriceCount(),
			}
		}
		for _, row := range d.ItemsInfos {
			key := row.GetTemplateUniqueKey()
			if key == "" || seen[key] || row.AssetMergeCount < 1 || row.CommodityName == "" {
				return summary, nil, fmt.Errorf("悠悠持仓收益第 %d 页明细缺失或重复", page)
			}
			seen[key] = true
			v, err := trendValues(row.GetAssetBuyPrice(), row.GetMarketPrice(), row.GetProfitAndLossPrice(), row.GetProfitAndLossRange())
			if err != nil {
				return summary, nil, err
			}
			items = append(items, model.InventoryProfit{
				ItemKey: key, Name: row.CommodityName, Quantity: row.AssetMergeCount,
				Owned: row.GetOwnInventoryCount(), Rented: row.GetRentedInventoryCount(),
				BuyPrice: v[0], MarketPrice: v[1], Change: v[2], ChangeBP: v[3],
			})
		}
		if d.LastPageFlag == 1 {
			if len(items) == 0 && d.GetTotalCount() != "0" {
				return summary, nil, fmt.Errorf("悠悠持仓收益缺少明细")
			}
			return summary, items, nil
		}
		if len(d.ItemsInfos) == 0 {
			break
		}
	}
	return summary, nil, fmt.Errorf("悠悠持仓收益分页未完成")
}
