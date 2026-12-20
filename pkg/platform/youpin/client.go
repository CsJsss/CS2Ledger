package youpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/httpclient"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
	sdk "github.com/CsJsss/cs2-uuyp-sdk/generated/go"
	uuyp "github.com/CsJsss/cs2-uuyp-sdk/sdk"
)

const (
	DefaultPageSize int = 20
)

type Client struct {
	platform.BaseClient
	session *uuyp.Session
	userID  int64
}

func New(token string, logger *logfx.Logger) *Client {
	c := &Client{
		BaseClient: platform.NewBaseClient(
			platform.PlatformYoupin, sdk.NewConfiguration().Servers[0].URL, logger,
			httpclient.WithRateLimit(3, 2),
			httpclient.With429Cooldown(token),
		),
	}
	c.session = uuyp.NewSession(token, "", c.DoRequest)
	return c
}

// Ledger historically treats device registration as best effort.
func (c *Client) registerDevice(ctx context.Context) {
	if err := c.session.Register(ctx); err != nil {
		c.Log.Warn("youpin: init device info failed", "err", err)
	}
}

func (c *Client) Verify(ctx context.Context) error {
	c.registerDevice(ctx)
	_, body, err := c.doRequest(ctx, sdk.OpGetUserInfo(), nil, nil)
	if err != nil {
		c.Log.Warn("youpin verify failed", "err", err)
		return fmt.Errorf("youpin verify: %w", err)
	}

	var result sdk.GetUserInfoResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("youpin verify: %w", err)
	}
	if result.Code != 0 {
		c.Log.Warn("youpin verify: invalid token", "code", result.Code)
		return fmt.Errorf("youpin verify: token invalid (code=%d)", result.Code)
	}
	if result.Data == nil || result.Data.GetUserId() <= 0 {
		return fmt.Errorf("youpin verify: missing user ID")
	}
	c.userID = result.Data.GetUserId()
	c.Log.Debug("youpin verify ok")
	return nil
}

func (c *Client) GetBuyHistory(ctx context.Context, opts ...platform.QueryOption) ([]platform.TradeRecord, error) {
	c.registerDevice(ctx)
	cfg := platform.ApplyQueryOpts(opts)
	c.Log.Debug("youpin: fetching buy history", "since", cfg.Since)
	trades, err := platform.FetchAllPages(ctx, c.Log, c.Name, model.DirectionBuy, 1*time.Second, cfg.Limit,
		func(ctx context.Context, page int) ([]platform.TradeRecord, bool, error) {
			return c.fetchBuyPage(ctx, page, cfg.Since, cfg.TradeState, cfg.ExtraParams)
		},
	)
	if err != nil {
		return trades, err
	}
	c.Log.Info("youpin: buy history done", "total", len(trades))
	return trades, nil
}

func (c *Client) fetchBuyPage(ctx context.Context, page int, since int64, tradeState platform.TradeState, extra map[string]string) ([]platform.TradeRecord, bool, error) {
	body := map[string]any{
		"keys":        "",
		"orderStatus": 340,
		"pageIndex":   page,
		"pageSize":    DefaultPageSize,
		"presenterId": 0,
		"sceneType":   0,
		"Sessionid":   c.session.DeviceID(),
	}
	for k, v := range extra {
		body[k] = v
	}
	_, respBody, err := c.doRequest(ctx, sdk.OpListBuyOrders(), nil, body)
	if err != nil {
		return nil, false, err
	}

	data, err := parseYoupin[youpinBuyPageData](respBody)
	if err != nil {
		c.Log.Warn("youpin buy page failed", "page", page, "err", err)
		return nil, false, err
	}

	c.Log.Debug("youpin buy page", "page", page, "orders", len(data.OrderList), "totalCount", data.TotalCount)

	trades := make([]platform.TradeRecord, 0, len(data.OrderList))
	finished := false
	for _, o := range data.OrderList {
		if tradeState == platform.TradeStateCompleted && o.OrderStatusName != "已完成" {
			continue
		}
		if o.FinishOrderTime < since {
			finished = true
			continue
		}
		// Batch orders (commodityNum > 3) need a separate detail API call.
		if o.CommodityNum > 3 {
			batchTrades, err := c.fetchBuyBatch(ctx, o.ID, o.BuyerUserID, o.FinishOrderTime)
			if err != nil {
				return nil, false, fmt.Errorf("youpin buy batch %s: %w", o.ID, err)
			}
			trades = append(trades, batchTrades...)
			continue
		}
		for _, p := range o.ProductList {
			trades = append(trades, toBuyTrade(o, p))
		}
	}

	if len(data.OrderList) == 0 || finished {
		return trades, false, nil
	}
	// API may return null total
	return trades, len(data.OrderList) == DefaultPageSize, nil
}

func (c *Client) fetchBuyBatch(ctx context.Context, orderNo string, buyerUserID int64, finishTime int64) ([]platform.TradeRecord, error) {
	body := map[string]any{
		"orderNo":   orderNo,
		"userId":    buyerUserID,
		"Sessionid": c.session.DeviceID(),
	}

	type commodityVO struct {
		ID                int64       `json:"id"`
		Name              string      `json:"name"`
		CommodityHashName string      `json:"commodityHashName"` // market hash name
		Price             json.Number `json:"price"`
		CommodityAmount   json.Number `json:"commodityAmount"`
		Abrade            string      `json:"abrade"`
		CommodityAbrade   string      `json:"commodityAbrade"`
		ExteriorName      string      `json:"exteriorName"`
		RarityName        string      `json:"rarityName"`
		ItemSetName       string      `json:"itemSetName"`
		TypeName          string      `json:"typeName"`
		PaintIndex        int         `json:"paintIndex"`
		PaintSeed         int         `json:"paintSeed"`
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			UserCommodityVOList []struct {
				CommodityVOList []commodityVO `json:"commodityVOList"`
			} `json:"userCommodityVOList"`
		} `json:"data"`
	}

	if err := c.call(ctx, sdk.OpGetOrderDetail(), nil, body, &result); err != nil {
		return nil, err
	}
	if result.Code != 0 {
		return nil, fmt.Errorf("batch order API error: code=%d", result.Code)
	}

	var trades []platform.TradeRecord
	if len(result.Data.UserCommodityVOList) > 0 {
		for _, commodity := range result.Data.UserCommodityVOList[0].CommodityVOList {
			priceVal, _ := commodity.Price.Float64()
			priceFen := int64(priceVal * 100)
			totalPriceFen := priceFen
			if ca, _ := commodity.CommodityAmount.Float64(); ca > 0 {
				totalPriceFen = int64(ca * 100)
			}
			wear := commodity.CommodityAbrade
			if wear == "" {
				wear = commodity.Abrade
			}
			name, ext := platform.NormalizeItemName(commodity.Name)
			exterior := commodity.ExteriorName
			if exterior == "" {
				exterior = ext
			}
			trades = append(trades, platform.TradeRecord{
				ExternalID: fmt.Sprintf("youpin-buy-%s-%d", orderNo, commodity.ID),
				CS2Item: model.CS2Item{
					AssetID: fmt.Sprintf("%d", commodity.ID), ItemName: name, MarketHashName: commodity.CommodityHashName,
					Exterior: exterior, PaintWear: parseWear(wear),
					Rarity: commodity.RarityName, WeaponType: commodity.TypeName, Itemset: commodity.ItemSetName,
					PaintSeed: commodity.PaintSeed, PaintIndex: commodity.PaintIndex,
				},
				TradeType:  model.DirectionBuy,
				Quantity:   1,
				UnitPrice:  priceFen,
				TotalPrice: totalPriceFen,
				Fee:        0,
				TradeAt:    finishTime,
			})
		}
	}
	return trades, nil
}

func (c *Client) GetSellHistory(ctx context.Context, opts ...platform.QueryOption) ([]platform.TradeRecord, error) {
	c.registerDevice(ctx)
	cfg := platform.ApplyQueryOpts(opts)
	c.Log.Debug("youpin: fetching sell history", "since", cfg.Since)
	trades, err := platform.FetchAllPages(ctx, c.Log, c.Name, model.DirectionSell, 1*time.Second, cfg.Limit,
		func(ctx context.Context, page int) ([]platform.TradeRecord, bool, error) {
			return c.fetchSellPage(ctx, page, cfg.Since, cfg.TradeState, cfg.ExtraParams)
		},
	)
	if err != nil {
		return trades, err
	}
	c.Log.Info("youpin: sell history done", "total", len(trades))
	return trades, nil
}

func (c *Client) fetchSellPage(ctx context.Context, page int, since int64, tradeState platform.TradeState, extra map[string]string) ([]platform.TradeRecord, bool, error) {
	body := map[string]any{
		"keys":        "",
		"orderStatus": 340,
		"pageIndex":   page,
		"pageSize":    DefaultPageSize,
		"Sessionid":   c.session.DeviceID(),
	}
	for k, v := range extra {
		body[k] = v
	}
	_, respBody, err := c.doRequest(ctx, sdk.OpListSellOrders(), nil, body)
	if err != nil {
		return nil, false, err
	}

	data, err := parseYoupin[youpinSellPageData](respBody)
	if err != nil {
		c.Log.Warn("youpin sell page failed", "page", page, "err", err)
		return nil, false, err
	}

	c.Log.Debug("youpin sell page", "page", page, "orders", len(data.OrderList), "totalCount", data.TotalCount)

	trades := make([]platform.TradeRecord, 0, len(data.OrderList))
	finished := false
	for _, o := range data.OrderList {
		if tradeState == platform.TradeStateCompleted && o.OrderStatusName != "已完成" {
			continue
		}
		if o.FinishOrderTime < since {
			finished = true
			continue
		}
		trades = append(trades, toSellTrade(o))
	}

	if len(data.OrderList) == 0 || finished {
		return trades, false, nil
	}
	// API may return null total
	return trades, len(data.OrderList) == DefaultPageSize, nil
}

func (c *Client) GetBalance(ctx context.Context) (*platform.Balance, error) {
	c.registerDevice(ctx)
	if err := c.session.EnsureUK(ctx); err != nil {
		c.Log.Warn("youpin: device credential unavailable, querying without UK", "err", err)
	}
	c.Log.Info("youpin: fetching balance")
	_, body, err := c.doRequest(ctx, sdk.OpGetBalance(), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("youpin balance: %w", err)
	}

	var result youpinBalanceResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("youpin balance: %w", err)
	}
	if result.Code != 0 {
		detail := strings.TrimSpace(result.Msg)
		if result.Code == 81234 {
			var update struct {
				AppVersion string
			}
			if json.Unmarshal(result.Data, &update) == nil && update.AppVersion != "" {
				detail += "（平台建议版本 " + update.AppVersion + "）"
			}
		}
		if detail != "" {
			return nil, fmt.Errorf("youpin balance: API error code=%d: %s", result.Code, detail)
		}
		return nil, fmt.Errorf("youpin balance: API error code=%d", result.Code)
	}

	var data sdk.Balance
	// The API returns data as a JSON-stringified object
	if err := json.Unmarshal(result.Data, &data); err != nil {
		var s string
		if err2 := json.Unmarshal(result.Data, &s); err2 != nil {
			return nil, fmt.Errorf("youpin balance: parse data: %w", err)
		}
		if err := json.Unmarshal([]byte(s), &data); err != nil {
			return nil, fmt.Errorf("youpin balance: parse data string: %w", err)
		}
	}

	available, _ := strconv.ParseFloat(data.GetAvailableTotalAmount(), 64)
	frozen, _ := strconv.ParseFloat(data.GetFrozeTotalAmount(), 64)
	instant, _ := strconv.ParseFloat(data.GetTradeOnlyTotalAmount(), 64)
	purchase, _ := strconv.ParseFloat(data.GetPurchaseBalance(), 64)

	return &platform.Balance{
		Available: available,
		Frozen:    frozen,
		Instant:   instant,
		Purchase:  purchase,
	}, nil
}

func (c *Client) GetBillHistory(ctx context.Context, opts ...platform.QueryOption) ([]platform.BillRecord, error) {
	c.registerDevice(ctx)
	cfg := platform.ApplyQueryOpts(opts)
	c.Log.Debug("youpin: fetching bill history", "since", cfg.Since, "page", cfg.Page, "pageSize", cfg.PageSize)

	// Single-page mode
	if cfg.Page > 0 {
		records, _, err := c.fetchBillPage(ctx, cfg.Page, cfg.Since, cfg.PageSize)
		return records, err
	}

	bills, err := platform.FetchAllPages(ctx, c.Log, c.Name, "bill", 1*time.Second, cfg.Limit,
		func(ctx context.Context, page int) ([]platform.BillRecord, bool, error) {
			return c.fetchBillPage(ctx, page, cfg.Since, cfg.PageSize)
		},
	)
	if err != nil {
		return bills, err
	}
	c.Log.Info("youpin: bill history done", "total", len(bills))
	return bills, nil
}

func (c *Client) fetchBillPage(ctx context.Context, page int, since int64, pageSize int) ([]platform.BillRecord, bool, error) {
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	body := sdk.NewBillQuery(int32(page), int32(pageSize))
	body.SetSessionid(c.session.DeviceID())
	_, respBody, err := c.doRequest(ctx, sdk.OpListBills(), nil, body)
	if err != nil {
		return nil, false, err
	}

	data, err := parseYoupin[sdk.BillPage](respBody)
	if err != nil {
		c.Log.Warn("youpin bill page failed", "page", page, "err", err)
		return nil, false, err
	}

	c.Log.Debug("youpin bill page", "page", page, "items", len(data.DataList), "total", data.GetTotal())

	records := make([]platform.BillRecord, 0, len(data.DataList))
	finished := false
	for _, item := range data.DataList {
		rec, err := toBillRecord(item)
		if err != nil {
			c.Log.Warn("youpin: bill item parse failed, skipping", "err", err)
			continue
		}
		if rec.AddTime < since {
			finished = true
			continue
		}
		records = append(records, rec)
	}

	if len(data.DataList) == 0 || finished {
		return records, false, nil
	}
	// API may return null total
	return records, len(data.DataList) == pageSize, nil
}

// ---------------------------------------------------------------------------
// HTTP helpers
// ---------------------------------------------------------------------------

// Use the SDK's operation metadata with Ledger's session, limiter and cooldown.
// A write may have been committed even when no response was received.
func (c *Client) doRequest(ctx context.Context, op sdk.Operation, query map[string]string, reqBody any) (int, []byte, error) {
	var body []byte
	if reqBody != nil {
		var err error
		body, err = json.Marshal(reqBody)
		if err != nil {
			return 0, nil, err
		}
	}
	if op.Write {
		c.SetBaseURL(c.BaseURL)
		return c.DoRequestNoRetry(ctx, op.Method, op.Path, query, body, c.session.Headers())
	}
	headers := c.session.Headers()
	// The payment endpoint returns 81234 for the pinned SDK's 5.28.3 on some accounts.
	// Limit this override to that SDK version and the verified balance route.
	if op == sdk.OpGetBalance() && headers.Get("App-Version") == "5.28.3" {
		headers.Set("App-Version", "5.36.1")
	}
	return c.DoRequest(ctx, op.Method, op.Path, query, body, headers)
}

func (c *Client) call(ctx context.Context, op sdk.Operation, query map[string]string, reqBody any, result any) error {
	statusCode, body, err := c.doRequest(ctx, op, query, reqBody)
	if err != nil {
		return err
	}
	if statusCode >= 400 {
		return fmt.Errorf("youpin API returned HTTP %d", statusCode)
	}
	if err := c.checkAPIError(op.Path, body); err != nil {
		return err
	}
	return json.Unmarshal(body, result)
}

// parseYoupin unmarshals a youpinResponse envelope and checks Code.
func parseYoupin[T any](body []byte) (T, error) {
	var result youpinResponse[T]
	if err := json.Unmarshal(body, &result); err != nil {
		var zero T
		return zero, err
	}
	if result.Code != 0 {
		var zero T
		return zero, fmt.Errorf("youpin API error: code=%d msg=%s", result.Code, result.Msg)
	}
	return result.Data, nil
}

// checkAPIError checks for known YouPin error codes in the response.
func (c *Client) checkAPIError(path string, body []byte) error {
	code, ok := uuyp.ResponseCode(body)
	if !ok || code == 0 || code == apiCodeEmptyList {
		return nil
	}
	err := uuyp.CheckCode(code)
	if errors.Is(err, uuyp.ErrSessionExpired) || errors.Is(err, uuyp.ErrRateLimited) {
		return err
	}
	c.Log.Warn("youpin: API returned non-zero code", "path", path, "code", code)
	return nil
}

func parseWear(s string) float64 {
	if s == "" {
		return 0
	}
	var v float64
	if _, err := fmt.Sscanf(s, "%f", &v); err == nil {
		return v
	}
	return 0
}
