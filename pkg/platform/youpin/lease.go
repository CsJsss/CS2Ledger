package youpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
	sdk "github.com/CsJsss/cs2-uuyp-sdk/generated/go"
)

// errCredential wraps credential-level failures (session expired / risk
// control) that must abort the whole snapshot rather than mark one source
// incomplete.
var errCredential = errors.New("youpin credential failure")

// optionalListingSourceError marks failure of the optional soon-due feed:
// main listings stay usable, but callers must not treat missing objects as
// definitively absent.
type optionalListingSourceError struct{ err error }

func (e *optionalListingSourceError) Error() string { return e.err.Error() }
func (e *optionalListingSourceError) Unwrap() error { return e.err }

func isOptionalListingSourceError(err error) bool {
	var target *optionalListingSourceError
	return errors.As(err, &target)
}

// flexID unmarshals an id field that may be a JSON number or string,
// preserving the original text form (ids can exceed JS safe-integer range).
type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexID(s)
		return nil
	}
	*f = flexID(b)
	return nil
}

func (f flexID) String() string { return string(f) }

// flag accepts both observed wire representations without treating unknown
// numbers as false (which could change the sale terms of a listing).
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case "true", "1":
		*f = true
	case "false", "0":
		*f = false
	default:
		return fmt.Errorf("invalid boolean flag %q", b)
	}
	return nil
}

// flexNumber unmarshals a numeric field that may be a JSON number or string,
// keeping the raw text for exact fen conversion.
type flexNumber struct{ text string }

func (f *flexNumber) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		f.text = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		f.text = strings.TrimSpace(s)
		return nil
	}
	f.text = string(b)
	return nil
}

func (f flexNumber) Number() json.Number { return json.Number(f.text) }

// ---------------------------------------------------------------------------
// Response envelopes
// ---------------------------------------------------------------------------

type leaseInventoryData struct {
	ItemsInfos json.RawMessage `json:"ItemsInfos"`
	Total      json.Number     `json:"Total"`
}

type depositFields struct {
	MinLeaseDeposit flexNumber `json:"minLeaseDeposit"`
	MaxLeaseDeposit flexNumber `json:"maxLeaseDeposit"`
	DepositStep     flexNumber `json:"depositStep"`
	DepositOrigin   flexNumber `json:"depositOrigin"`
}

type leaseInventoryItem struct {
	AssetInfo         json.RawMessage `json:"AssetInfo"`
	SteamAssetID      json.Number     `json:"SteamAssetId"`
	ShotName          string          `json:"ShotName"`
	TypeName          string          `json:"TypeName"`
	TypeLocalizedName string          `json:"TypeLocalizedName"`
	Tradable          flag            `json:"Tradable"`
	CacheExpiration   string          `json:"CacheExpiration"` // 交易冷却到期时间（北京时间 "2026-12-24 00:00:00"）
	AssetStatus       int64           `json:"AssetStatus"`
	IsCanLease        *flag           `json:"IsCanLease"`
	BanLease          *flag           `json:"BanLease"`
	TemplateInfo      struct {
		depositFields
		ID                json.Number `json:"Id"`
		TypeName          string      `json:"TypeName"`
		TypeLocalizedName string      `json:"TypeLocalizedName"`
		MarkPrice         flexNumber  `json:"MarkPrice"`
	} `json:"TemplateInfo"`
	depositFields
}

type leaseOrderListData struct {
	StatisticsDataDesc string           `json:"statisticsDataDesc"`
	OrderDataList      []leaseOrderItem `json:"orderDataList"`
	PageIndex          json.Number      `json:"pageIndex"`
}

type orderCommodityInfo struct {
	CommodityHashName string     `json:"commodityHashName"`
	ShortLeasePrice   flexNumber `json:"shortLeasePrice"` // 分/天（抓包为整数分）
	LongLeasePrice    flexNumber `json:"longLeasePrice"`  // 分/天
	Name              string     `json:"name"`
	SteamAssetID      flexID     `json:"steamAssetId"`
	TemplateID        flexID     `json:"templateId"`
	ReferencePrice    flexNumber `json:"referencePrice"`
}

func (info orderCommodityInfo) referenceFen() int64 {
	v, _ := yuanToFen(json.Number(stripCurrencyPrefix(info.ReferencePrice.text)))
	return v
}

type leaseOrderItem struct {
	OrderStatus          flexNumber         `json:"orderStatus"`
	OrderSubStatus       flexNumber         `json:"orderSubStatus"`
	OrderSubStatusName   string             `json:"orderSubStatusName"`
	OrderStatusDesc      string             `json:"orderStatusDesc"`
	LeaseDaysDesc        string             `json:"leaseDaysDesc"`
	LeaseAmountDesc      string             `json:"leaseAmountDesc"`
	LeaseExpireTimestamp flexNumber         `json:"leaseExpireTimestamp"`
	CommodityInfo        orderCommodityInfo `json:"commodityInfo"`
	OrderID              flexID             `json:"orderId"`
	Status               string             `json:"status"`
	EndTime              flexNumber         `json:"endTime"`
	SteamAssetID         flexID             `json:"steamAssetId"`
	SubletEnabled        *flag              `json:"subletEnabled"`
	EnabledSubletStatus  *int64             `json:"enabledSubletStatus"`
	TemplateID           flexID             `json:"templateId"`
	ItemName             string             `json:"itemName"`
}

func (it leaseOrderItem) statusText() string {
	if status := strings.TrimSpace(it.OrderStatusDesc); status != "" {
		return status
	}
	if status := strings.TrimSpace(it.Status); status != "" {
		return status
	}
	return strings.TrimSpace(it.OrderSubStatusName)
}

func parseFlexInt64(v flexNumber) (int64, bool) {
	if v.text == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(v.text, 10, 64); err == nil {
		return n, true
	}
	// Accept integral decimal forms such as "90.0" from platform string fields.
	f, err := strconv.ParseFloat(v.text, 64)
	if err != nil || f < -9e15 || f > 9e15 || float64(int64(f)) != f {
		return 0, false
	}
	return int64(f), true
}

func fenIntValue(v flexNumber) (int64, bool) {
	n, ok := parseFlexInt64(v)
	if !ok || n < 0 {
		return 0, false
	}
	return n, true
}

func parseLeaseDays(desc string) int {
	days, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(desc), "天")))
	if err != nil || days < 1 {
		return 0
	}
	return days
}

// dailyRentFen returns the order's contracted daily rent (leaseAmountDesc,
// ¥/天). commodityInfo.shortLeasePrice is the item's current short-rent price
// and can drift from the locked order amount after repricing, so it is only a
// fallback.
func (it leaseOrderItem) dailyRentFen() *int64 {
	if desc := strings.TrimSpace(it.LeaseAmountDesc); desc != "" {
		if v, err := yuanToFen(json.Number(stripCurrencyPrefix(desc))); err == nil && v >= 0 {
			return &v
		}
	}
	if v, ok := fenIntValue(it.CommodityInfo.ShortLeasePrice); ok {
		return &v
	}
	return nil
}

var leaseStatisticsPattern = regexp.MustCompile(`件数[：:]\s*([0-9,]+).*?价值[：:]\s*[¥￥]?\s*([0-9][0-9,]*(?:\.[0-9]+)?).*?总租金[：:]\s*[¥￥]?\s*([0-9][0-9,]*(?:\.[0-9]+)?)\s*/\s*天`)

// parseLeaseStatistics parses out/list statisticsDataDesc, e.g.
// "件数：363｜价值：¥616191.53｜总租金：¥590.78/天". The platform reports it
// for the whole query regardless of pageSize/pageIndex.
func parseLeaseStatistics(desc string) *platform.LeaseOrderSummary {
	m := leaseStatisticsPattern.FindStringSubmatch(desc)
	if m == nil {
		return nil
	}
	orders, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if err != nil || orders < 0 {
		return nil
	}
	toFen := func(s string) (int64, bool) {
		v, err := yuanToFen(json.Number(strings.ReplaceAll(s, ",", "")))
		return v, err == nil && v >= 0
	}
	value, ok := toFen(m[2])
	if !ok {
		return nil
	}
	rent, ok := toFen(m[3])
	if !ok {
		return nil
	}
	return &platform.LeaseOrderSummary{Orders: orders, RentFen: rent, ValueFen: value}
}

// isSubletPendingDelivery prefers structured platform fields. Text matching
// remains only as a fallback for older/observed payload variants.
func (it leaseOrderItem) isSubletPendingDelivery() bool {
	if it.OrderSubStatus.text != "" && numInt64(it.OrderSubStatus.Number()) == orderSubStatusSubletTransfer {
		return true
	}
	if strings.TrimSpace(it.OrderSubStatusName) == orderSubStatusNameTransfer {
		return true
	}
	return isSubletPendingStatus(it.statusText())
}

type leaseSubletListData struct {
	OrderDataList []leaseSubletItem `json:"orderDataList"`
	PageIndex     json.Number       `json:"pageIndex"`
}

type leaseSubletItem struct {
	OrderID       flexID             `json:"orderId"`
	SteamAssetID  flexID             `json:"steamAssetId"`
	TemplateID    flexID             `json:"templateId"`
	CommodityInfo orderCommodityInfo `json:"commodityInfo"`
}

type leaseListingListData struct {
	CommodityInfoList []leaseListingItem `json:"commodityInfoList"`
	PageIndex         flexNumber         `json:"pageIndex"`
}

type leaseListingItem struct {
	FreeRent         bool       `json:"freeRent"`     // 免费租 tag（联调确认）
	MaxDailyRent     flexNumber `json:"maxDailyRent"` // 平台日租上限（联调确认，免费租通常 0.71）
	ID               flexID     `json:"id"`
	SteamAssetID     flexID     `json:"steamAssetId"`
	TemplateID       flexID     `json:"templateId"`
	Name             string     `json:"name"`
	ShortLeaseAmount flexNumber `json:"shortLeaseAmount"`
	LongLeaseAmount  flexNumber `json:"longLeaseAmount"`
	DepositAmount    flexNumber `json:"depositAmount"`
	LeaseMaxDays     int64      `json:"leaseMaxDays"`
	CommodityCanSell flag       `json:"commodityCanSell"`
	ReferencePrice   string     `json:"referencePrice"`
}

// ---------------------------------------------------------------------------
// LeaseReader implementation
// ---------------------------------------------------------------------------

// PreviewSnapshot adds personal reminders only to full preview rounds.
// Analytics, execution checks and expiring-order polls do not need them.
func (c *Client) PreviewSnapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	snap, err := c.Snapshot(ctx)
	if err != nil {
		return snap, err
	}
	todos, err := c.fetchOrderTodos(ctx)
	if err != nil {
		if errors.Is(err, errCredential) || ctx.Err() != nil {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "悠悠待办查询失败，无法确认本人待办，请到悠悠核对。")
		c.Log.Warn("youpin: order todo list unavailable", "err", err)
		return snap, nil
	}
	snap.OrderTodos = todos
	return snap, nil
}

func (c *Client) fetchOrderTodos(ctx context.Context) ([]platform.OrderTodo, error) {
	if c.userID <= 0 {
		if err := c.Verify(ctx); err != nil {
			return nil, err
		}
	}
	const size = 20
	type todoRow struct {
		OrderNo flexID `json:"orderNo"`
		Name    string `json:"commodityName"`
		Message string `json:"message"`
	}
	op := sdk.OpListOrderTodos()
	rows, _, err := fetchPaged(ctx, "order_todo", size, func(ctx context.Context, page int) (leasePage[todoRow], error) {
		if page > 1 {
			select {
			case <-ctx.Done():
				return leasePage[todoRow]{}, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		query := sdk.NewOrderTodoQuery(c.userID, int32(page), size, c.session.DeviceID())
		body, err := query.ToMap()
		if err != nil {
			return leasePage[todoRow]{}, err
		}
		raw, err := c.leaseDo(ctx, op, body)
		if err != nil {
			return leasePage[todoRow]{}, err
		}
		items, err := parseYoupin[[]todoRow](raw)
		if err != nil {
			return leasePage[todoRow]{}, err
		}
		if items == nil {
			return leasePage[todoRow]{}, errors.New("order_todo: missing data array")
		}
		return leasePage[todoRow]{rows: items}, nil
	}, func(row todoRow) string { return strings.TrimSpace(row.OrderNo.String()) })
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	todos := make([]platform.OrderTodo, 0, len(rows))
	for _, r := range rows {
		no := strings.TrimSpace(r.OrderNo.String())
		if seen[no] {
			continue
		}
		seen[no] = true
		todos = append(todos, platform.OrderTodo{OrderNo: no, ItemName: r.Name, Message: r.Message})
	}
	return todos, nil
}

// Snapshot reads all lease lists with per-source completeness flags.
func (c *Client) Snapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	c.registerDevice(ctx)
	snap := platform.LeaseSnapshot{
		CollectedAt: time.Now().UnixMilli(),
		Complete:    map[platform.LeaseSource]bool{},
	}

	var err error
	snap.Inventory, snap.Complete[platform.LeaseSourceInventory], err = c.readInventory(ctx, true)
	if errors.Is(err, errRefresh3060) {
		snap.Errors = append(snap.Errors, err.Error()+"，已改用普通库存查询")
		snap.Inventory, snap.Complete[platform.LeaseSourceInventory], err = c.fetchInventory(ctx)
	}
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "inventory: "+err.Error())
	}

	snap.LeasedOut, snap.LeasedOutSummary, snap.Complete[platform.LeaseSourceLeasedOut], err = c.fetchLeasedOut(ctx)
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "leased_out: "+err.Error())
	}

	snap.SubletCandidates, snap.Complete[platform.LeaseSourceSublet], err = c.fetchSubletCandidates(ctx)
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "sublet: "+err.Error())
	}

	snap.Listings, snap.Complete[platform.LeaseSourceListings], err = c.fetchAllListings(ctx)
	snap.Complete[platform.LeaseSourceSoonDue] = err == nil && snap.Complete[platform.LeaseSourceListings]
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "listings: "+err.Error())
	}

	return snap, nil
}

// OrderSnapshot re-queries only the leased-out and sublet-candidate lists;
// all other sources are marked incomplete.
func (c *Client) OrderSnapshot(ctx context.Context) (platform.LeaseSnapshot, error) {
	c.registerDevice(ctx)
	snap := platform.LeaseSnapshot{
		CollectedAt: time.Now().UnixMilli(),
		Complete:    map[platform.LeaseSource]bool{},
	}

	var err error
	snap.LeasedOut, snap.LeasedOutSummary, snap.Complete[platform.LeaseSourceLeasedOut], err = c.fetchLeasedOut(ctx)
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "leased_out: "+err.Error())
	}

	snap.SubletCandidates, snap.Complete[platform.LeaseSourceSublet], err = c.fetchSubletCandidates(ctx)
	if err != nil {
		if errors.Is(err, errCredential) {
			return snap, err
		}
		snap.Errors = append(snap.Errors, "sublet: "+err.Error())
	}

	return snap, nil
}

// ---------------------------------------------------------------------------
// Sources
// ---------------------------------------------------------------------------

// terminalOrderStatuses are leased-out order states that must be excluded
// (归还、买断等终态). Field name and value set are confirmed in live
// verification (plan Task 11).
var terminalOrderStatuses = map[string]bool{
	"已归还": true,
	"已买断": true,
	"已取消": true,
	"已终止": true,
}

func (it leaseInventoryItem) category() string {
	for _, value := range []string{it.TypeLocalizedName, it.TemplateInfo.TypeLocalizedName, it.TypeName, it.TemplateInfo.TypeName} {
		switch strings.TrimSpace(value) {
		case "匕首", "刀具", "knife", "Knife", "CSGO_Type_Knife":
			return platform.LeaseCategoryKnife
		case "手套", "gloves", "Gloves", "CSGO_Type_Hands":
			return platform.LeaseCategoryGloves
		}
	}
	return platform.LeaseCategory(it.ShotName)
}

var errRefresh3060 = errors.New("库存强制刷新返回 3060")

func (c *Client) fetchInventory(ctx context.Context) ([]platform.LeaseInventoryItem, bool, error) {
	return c.readInventory(ctx, false)
}

// LeaseInventoryAssetShape returns field names and JSON types for one asset.
// It is a read-only contract diagnostic and does not expose response values.
func (c *Client) LeaseInventoryAssetShape(ctx context.Context, assetID string) (string, error) {
	body := map[string]any{
		"pageIndex": 1, "pageSize": 1000,
		"AppType": 4, "IsMerge": 0,
		"Sessionid": c.session.DeviceID(),
	}
	respBody, err := c.leaseDo(ctx, sdk.OpListInventory(), body)
	if err != nil {
		return "", err
	}
	data, err := parseYoupin[leaseInventoryData](respBody)
	if err != nil {
		return "", err
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data.ItemsInfos, &rawItems); err != nil {
		return "", err
	}
	for _, raw := range rawItems {
		var id struct {
			SteamAssetID flexID `json:"SteamAssetId"`
		}
		if json.Unmarshal(raw, &id) != nil || id.SteamAssetID.String() != assetID {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			return "", err
		}
		wear := ""
		if ai, ok := fields["AssetInfo"].(map[string]any); ok {
			wear = fmt.Sprintf(" Abrade=%v AbradeStr=%v", ai["Abrade"], ai["AbradeStr"])
		}
		return fmt.Sprintf("asset=%s BanLease=%v%s top=%s\nAssetInfo=%s\nTemplateInfo=%s", assetID, fields["BanLease"], wear, shapeValue(fields, 0), shapeValue(fields["AssetInfo"], -2), shapeValue(fields["TemplateInfo"], -2)), nil
	}
	return "", fmt.Errorf("inventory asset %s not found", assetID)
}

func (c *Client) readInventory(ctx context.Context, refresh bool) ([]platform.LeaseInventoryItem, bool, error) {
	body := map[string]any{
		"pageIndex": 1, "pageSize": 1000,
		"AppType": 4, "IsMerge": 0,
		"Sessionid": c.session.DeviceID(),
	}
	if refresh {
		body["IsRefresh"] = true
		body["RefreshType"] = 2
	}
	respBody, err := c.leaseDo(ctx, sdk.OpListInventory(), body)
	if err != nil {
		return nil, false, err
	}
	var envelope struct {
		Code         int
		Msg, Message string
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return nil, false, fmt.Errorf("inventory: %w", err)
	}
	if envelope.Code != 0 {
		msg := envelope.Msg
		if msg == "" {
			msg = envelope.Message
		}
		if refresh && envelope.Code == 3060 {
			return nil, false, fmt.Errorf("%w %s", errRefresh3060, msg)
		}
		return nil, false, fmt.Errorf("库存查询返回 code=%d %s", envelope.Code, msg)
	}
	data, err := parseYoupin[leaseInventoryData](respBody)
	if err != nil {
		return nil, false, fmt.Errorf("inventory envelope: %w", err)
	}

	if data.ItemsInfos == nil {
		return nil, false, errors.New("库存响应缺少 ItemsInfos")
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data.ItemsInfos, &rawItems); err != nil {
		return nil, false, fmt.Errorf("inventory ItemsInfos: %w", err)
	}
	items := make([]platform.LeaseInventoryItem, 0, len(rawItems))
	for _, raw := range rawItems {
		var it leaseInventoryItem
		if err := json.Unmarshal(raw, &it); err != nil {
			return nil, false, fmt.Errorf("inventory item: %w", err)
		}
		// AssetInfo 显式为 null 的条目跳过（参考实现行为）
		if len(it.AssetInfo) > 0 && string(it.AssetInfo) == "null" {
			continue
		}
		// Keep the asset visible. An unavailable price blocks only this
		// item's deposit calculation and never becomes an executable quote.
		mark, _ := yuanToFen(it.TemplateInfo.MarkPrice.Number())
		var assetInfo struct {
			Abrade    json.Number `json:"Abrade"`
			AbradeStr string      `json:"AbradeStr"`
		}
		if len(it.AssetInfo) > 0 {
			_ = json.Unmarshal(it.AssetInfo, &assetInfo)
		}
		abrade, _ := assetInfo.Abrade.Float64()
		item := platform.LeaseInventoryItem{
			AssetID:          it.SteamAssetID.String(),
			ItemName:         itemNameWithWear(it.ShotName, assetInfo.AbradeStr, abrade),
			TemplateID:       numText(it.TemplateInfo.ID),
			Category:         it.category(),
			LeaseFlagMissing: it.IsCanLease == nil && it.BanLease == nil,
			MarkPrice:        mark,
			Tradable:         bool(it.Tradable),
			TradableAt:       cacheExpirationMs(it.CacheExpiration),
			AssetStatus:      it.AssetStatus,
		}
		item.Leasable = (it.IsCanLease != nil && bool(*it.IsCanLease) || it.IsCanLease == nil && it.BanLease != nil) &&
			(it.BanLease == nil || !bool(*it.BanLease))
		item.DepositRange = parseDepositRange(it)
		items = append(items, item)
	}

	complete := true
	if len(items) >= 1000 {
		// 满页必须可信总数证明读完，否则不完整
		if data.Total.String() == "" {
			complete = false
		} else {
			total, err := data.Total.Int64()
			if err != nil || total != int64(len(items)) {
				complete = false
			}
		}
	}
	if !complete {
		return items, false, fmt.Errorf("inventory full page without trusted total")
	}
	return items, true, nil
}

func (c *Client) fetchLeasedOut(ctx context.Context) ([]platform.LeaseOrder, *platform.LeaseOrderSummary, bool, error) {
	const pageSize = 50
	var summary *platform.LeaseOrderSummary
	raw, complete, err := fetchPaged(ctx, "leased_out", pageSize,
		func(ctx context.Context, page int) (leasePage[leaseOrderItem], error) {
			// The shared token bucket permits a burst. Space consecutive pages
			// of this endpoint even when tokens are available.
			if page > 1 {
				select {
				case <-ctx.Done():
					return leasePage[leaseOrderItem]{}, ctx.Err()
				case <-time.After(time.Second):
				}
			}
			body := map[string]any{
				"gameId": youpinGameIDInt, "pageIndex": page, "pageSize": pageSize,
				"sortType": 0, "keywords": "",
			}
			respBody, err := c.leaseDo(ctx, sdk.OpListLeasedOut(), body)
			if err != nil {
				return leasePage[leaseOrderItem]{}, err
			}
			data, err := parseYoupin[leaseOrderListData](respBody)
			if err != nil {
				return leasePage[leaseOrderItem]{}, fmt.Errorf("leased_out envelope: %w", err)
			}
			if page == 1 {
				summary = parseLeaseStatistics(data.StatisticsDataDesc)
			}
			return leasePage[leaseOrderItem]{rows: data.OrderDataList, echo: numInt64(data.PageIndex), hasEcho: data.PageIndex.String() != ""}, nil
		},
		func(it leaseOrderItem) string { return it.OrderID.String() },
	)

	orders := make([]platform.LeaseOrder, 0, len(raw))
	for _, it := range raw {
		status := it.statusText()
		if terminalOrderStatuses[status] {
			continue
		}
		if it.ItemName == "" {
			it.ItemName = it.CommodityInfo.Name
		}
		if it.TemplateID == "" {
			it.TemplateID = it.CommodityInfo.TemplateID
		}
		if it.SteamAssetID == "" {
			it.SteamAssetID = it.CommodityInfo.SteamAssetID
		}
		var subletEnabled *bool
		if it.SubletEnabled != nil {
			v := bool(*it.SubletEnabled)
			subletEnabled = &v
		} else if it.EnabledSubletStatus != nil && (*it.EnabledSubletStatus == 0 || *it.EnabledSubletStatus == 1) {
			v := *it.EnabledSubletStatus == 1
			subletEnabled = &v
		}
		expires := numInt64(it.LeaseExpireTimestamp.Number())
		if expires == 0 {
			expires = numInt64(it.EndTime.Number())
		}
		if expires >= 1_000_000_000 && expires < 10_000_000_000 {
			expires *= 1000
		}
		rent := it.dailyRentFen()
		subletPending := it.isSubletPendingDelivery()
		orders = append(orders, platform.LeaseOrder{
			MarketHashName: it.CommodityInfo.CommodityHashName,
			LeaseDays:      parseLeaseDays(it.LeaseDaysDesc),
			DailyRentFen:   rent, SubletPendingDelivery: subletPending,
			PendingDelivery: subletPending || status == "待发货" || status == "待卖家发货" || status == "待出租方发货" || status == "等待发货",
			ReferencePrice:  it.CommodityInfo.referenceFen(),
			OrderID:         it.OrderID.String(),
			AssetID:         it.SteamAssetID.String(),
			TemplateID:      it.TemplateID.String(),
			ItemName:        it.ItemName,
			OrderStatus:     status,
			SubletEnabled:   subletEnabled,
			Category:        platform.LeaseCategory(it.ItemName),
			ExpiresAt:       expires,
		})
	}
	if err != nil {
		return orders, summary, false, err
	}
	return orders, summary, complete, nil
}

// isSubletPendingStatus matches the platform's sublet delivery states. The
// confirmed app wording is "待老租客发货"; keep legacy/observed variants.
func isSubletPendingStatus(status string) bool {
	return strings.Contains(status, "租客发货") ||
		strings.Contains(status, "转租方发货") ||
		strings.Contains(status, "上家发货") ||
		status == "转租待发货"
}

// LeaseSubletCandidateShape exposes only the JSON field layout of a candidate.
func (c *Client) LeaseSubletCandidateShape(ctx context.Context, orderID string) (string, error) {
	body := map[string]any{"pageIndex": 1, "pageSize": 20}
	respBody, err := c.leaseDo(ctx, sdk.OpListSubletCandidates(), body)
	if err != nil {
		return "", err
	}
	data, err := parseYoupin[struct {
		OrderDataList []json.RawMessage `json:"orderDataList"`
	}](respBody)
	if err != nil {
		return "", err
	}
	for _, raw := range data.OrderDataList {
		var item struct {
			OrderID                  flexID `json:"orderId"`
			EnabledSubletStatus      int64  `json:"enabledSubletStatus"`
			ChangeSubletStatus       int64  `json:"changeSubletStatus"`
			OnShelfFlag              int64  `json:"onShelfFlag"`
			LeaseTransferSupportFlag int64  `json:"leaseTransferSupportFlag"`
			CommodityInfo            struct {
				CommodityID flexID `json:"commodityId"`
			} `json:"commodityInfo"`
		}
		if json.Unmarshal(raw, &item) == nil && item.OrderID.String() == orderID {
			return fmt.Sprintf("order=%s enabledSubletStatus=%d changeSubletStatus=%d onShelfFlag=%d leaseTransferSupportFlag=%d sourceCommodity=%s fields=%s", orderID, item.EnabledSubletStatus, item.ChangeSubletStatus, item.OnShelfFlag, item.LeaseTransferSupportFlag, item.CommodityInfo.CommodityID.String(), jsonShape(raw, -1)), nil
		}
	}
	return "", fmt.Errorf("candidate order %s not found on first page", orderID)
}

func (c *Client) LeaseOrderShape(ctx context.Context, orderID string) (string, error) {
	for page := 1; page <= 10; page++ {
		body := map[string]any{"gameId": youpinGameIDInt, "pageIndex": page, "pageSize": 50, "sortType": 0, "keywords": ""}
		respBody, err := c.leaseDo(ctx, sdk.OpListLeasedOut(), body)
		if err != nil {
			return "", err
		}
		data, err := parseYoupin[struct {
			OrderDataList []json.RawMessage `json:"orderDataList"`
		}](respBody)
		if err != nil {
			return "", err
		}
		for _, raw := range data.OrderDataList {
			var item struct {
				OrderID             flexID `json:"orderId"`
				EnabledSubletStatus int64  `json:"enabledSubletStatus"`
				ChangeSubletStatus  int64  `json:"changeSubletStatus"`
				OnShelfFlag         int64  `json:"onShelfFlag"`
				SubletEnabled       *flag  `json:"subletEnabled"`
			}
			if json.Unmarshal(raw, &item) == nil && item.OrderID.String() == orderID {
				return fmt.Sprintf("order=%s enabledSubletStatus=%d changeSubletStatus=%d onShelfFlag=%d subletEnabled=%v fields=%s", orderID, item.EnabledSubletStatus, item.ChangeSubletStatus, item.OnShelfFlag, item.SubletEnabled, jsonShape(raw, -1)), nil
			}
		}
		if len(data.OrderDataList) < 50 {
			break
		}
	}
	return "", fmt.Errorf("order %s not found", orderID)
}

func (c *Client) fetchSubletCandidates(ctx context.Context) ([]platform.SubletCandidate, bool, error) {
	const pageSize = 20
	raw, complete, err := fetchPaged(ctx, "sublet", pageSize,
		func(ctx context.Context, page int) (leasePage[leaseSubletItem], error) {
			// The shared token bucket permits a burst. Space consecutive pages
			// so a larger candidate list does not trip YouPin's rate limit.
			if page > 1 {
				select {
				case <-ctx.Done():
					return leasePage[leaseSubletItem]{}, ctx.Err()
				case <-time.After(time.Second):
				}
			}
			body := map[string]any{"pageIndex": page, "pageSize": pageSize}
			respBody, err := c.leaseDo(ctx, sdk.OpListSubletCandidates(), body)
			if err != nil {
				return leasePage[leaseSubletItem]{}, err
			}
			data, err := parseYoupin[leaseSubletListData](respBody)
			if err != nil {
				return leasePage[leaseSubletItem]{}, fmt.Errorf("sublet envelope: %w", err)
			}
			return leasePage[leaseSubletItem]{rows: data.OrderDataList, echo: numInt64(data.PageIndex), hasEcho: data.PageIndex.String() != ""}, nil
		},
		func(it leaseSubletItem) string { return it.OrderID.String() },
	)

	cands := make([]platform.SubletCandidate, 0, len(raw))
	for _, it := range raw {
		if it.TemplateID == "" {
			it.TemplateID = it.CommodityInfo.TemplateID
		}
		if it.SteamAssetID == "" {
			it.SteamAssetID = it.CommodityInfo.SteamAssetID
		}
		cands = append(cands, platform.SubletCandidate{
			ReferencePrice: it.CommodityInfo.referenceFen(),
			OrderID:        it.OrderID.String(),
			AssetID:        it.SteamAssetID.String(),
			TemplateID:     it.TemplateID.String(),
			ItemName:       it.CommodityInfo.Name,
			Category:       platform.LeaseCategory(it.CommodityInfo.Name),
		})
	}
	if err != nil {
		return cands, false, err
	}
	return cands, complete, nil
}

// All three listing feeds must succeed before planning writes.
func (c *Client) fetchAllListings(ctx context.Context) ([]platform.LeaseListing, bool, error) {
	normal, normalComplete, normalErr := c.fetchLeasedInventory(ctx, platform.LeaseChannelNormal)
	if normalErr != nil {
		return normal, false, normalErr
	}
	zero, zeroComplete, zeroErr := c.fetchLeasedInventory(ctx, platform.LeaseChannelZeroCD)
	if zeroErr != nil {
		return append(normal, zero...), false, zeroErr
	}
	due, dueComplete, dueErr := c.fetchLeasedInventory(ctx, soonDueChannel)
	listings := append(normal, zero...)
	if dueErr != nil {
		// The soon-due feed is optional: its failure must not mark the main
		// listings source incomplete or block unrelated listing writes.
		return listings, normalComplete && zeroComplete, &optionalListingSourceError{
			err: fmt.Errorf("0CD 临期挂单: %w", dueErr),
		}
	}
	byID := make(map[string]int, len(listings))
	for i, l := range listings {
		if _, seen := byID[l.CommodityID]; !seen {
			byID[l.CommodityID] = i
		}
	}
	for _, l := range due {
		if i, ok := byID[l.CommodityID]; ok {
			existing := &listings[i]
			if existing.AssetID != l.AssetID || existing.TemplateID != l.TemplateID {
				return listings, false, fmt.Errorf("临期挂单 %s 资产或模板冲突", l.CommodityID)
			}
			existing.SoonDue = true
			continue
		}
		byID[l.CommodityID] = len(listings)
		listings = append(listings, l)
	}
	return listings, normalComplete && zeroComplete && dueComplete, nil
}

// itemNameWithWear appends the CS2 wear label to an inventory shot name.
// The platform's AbradeStr is the raw float as a string, so the label is
// derived from the float value; abradeStr is only a fallback source.
func itemNameWithWear(shotName, abradeStr string, abrade float64) string {
	if abrade <= 0 {
		if abradeStr == "" {
			return shotName
		}
		parsed, err := strconv.ParseFloat(abradeStr, 64)
		if err != nil || parsed <= 0 {
			return shotName
		}
		abrade = parsed
	}
	var label string
	switch {
	case abrade < 0.07:
		label = "崭新出厂"
	case abrade < 0.15:
		label = "略有磨损"
	case abrade < 0.38:
		label = "久经沙场"
	case abrade < 0.45:
		label = "破损不堪"
	default:
		label = "战痕累累"
	}
	if strings.HasSuffix(shotName, " ("+label+")") {
		return shotName
	}
	return shotName + " (" + label + ")"
}

func (c *Client) LeaseListingShape(ctx context.Context, commodityID string, channel platform.LeaseChannel) (string, error) {
	op := sdk.OpListListings()
	if channel == platform.LeaseChannelZeroCD {
		op = sdk.OpListZeroCDListings()
	}
	for page := 1; page <= 10; page++ {
		body := map[string]any{"pageIndex": page, "pageSize": 100, "whetherMerge": 0, "Sessionid": c.session.DeviceID()}
		respBody, err := c.leaseDo(ctx, op, body)
		if err != nil {
			return "", err
		}
		data, err := parseYoupin[struct {
			CommodityInfoList []json.RawMessage `json:"commodityInfoList"`
		}](respBody)
		if err != nil {
			return "", err
		}
		for _, raw := range data.CommodityInfoList {
			var item struct {
				ID                    flexID `json:"id"`
				OrderID               flexID `json:"orderId"`
				SubletSwitchFlag      *int64 `json:"subletSwitchFlag"`
				SubletPricingFlag     *int64 `json:"subletPricingFlag"`
				IsCanLease            *flag  `json:"isCanLease"`
				OpenSublet            *int64 `json:"openSublet"`
				CommodityHasZeroLease *bool  `json:"commodityHasZeroLease"`
				TemplateHasZeroLease  *bool  `json:"templateHasZeroLease"`
				CanLease              *int64 `json:"canLease"`
				CommodityCanLease     *int64 `json:"commodityCanLease"`
			}
			if json.Unmarshal(raw, &item) == nil && item.ID.String() == commodityID {
				return fmt.Sprintf("commodity=%s order=%s openSublet=%v commodityHasZeroLease=%v templateHasZeroLease=%v canLease=%v commodityCanLease=%v subletSwitchFlag=%v subletPricingFlag=%v isCanLease=%v fields=%s", commodityID, item.OrderID.String(), optionalInt(item.OpenSublet), optionalBool(item.CommodityHasZeroLease), optionalBool(item.TemplateHasZeroLease), optionalInt(item.CanLease), optionalInt(item.CommodityCanLease), item.SubletSwitchFlag, item.SubletPricingFlag, item.IsCanLease, jsonShape(raw, -1)), nil
			}
		}
		if len(data.CommodityInfoList) < 100 {
			break
		}
	}
	return "", fmt.Errorf("listing %s not found", commodityID)
}

func optionalInt(v *int64) string {
	if v == nil {
		return "missing"
	}
	return strconv.FormatInt(*v, 10)
}
func optionalBool(v *bool) string {
	if v == nil {
		return "missing"
	}
	return strconv.FormatBool(*v)
}

func (c *Client) fetchLeasedInventory(ctx context.Context, channel platform.LeaseChannel) ([]platform.LeaseListing, bool, error) {
	const pageSize = 100
	label := "普通挂单"
	op := sdk.OpListListings()
	if channel == platform.LeaseChannelZeroCD {
		label = "0CD 转租挂单"
		op = sdk.OpListZeroCDListings()
	}

	soonDue := channel == soonDueChannel
	if soonDue {
		label = "0CD 临期挂单"
		op = sdk.OpListZeroCDSoonDue()
		channel = platform.LeaseChannelZeroCD
	}
	raw, complete, err := fetchPaged(ctx, "listings_"+string(channel), pageSize,
		func(ctx context.Context, page int) (leasePage[leaseListingItem], error) {
			body := map[string]any{
				"pageIndex": page, "pageSize": pageSize,
				"whetherMerge": 0, "Sessionid": c.session.DeviceID(),
			}
			if soonDue {
				// Captured official request returns all soon-due items in one page.
				body = map[string]any{"pageCode": soonDuePageCode}
			}
			respBody, err := c.leaseDo(ctx, op, body)
			if err != nil {
				return leasePage[leaseListingItem]{}, fmt.Errorf("%s第 %d 页请求失败: %w", label, page, err)
			}
			// Error responses may have an entirely different data shape. Only
			// decode listing fields after the API confirms a successful page.
			var envelope youpinResponse[json.RawMessage]
			if err := json.Unmarshal(respBody, &envelope); err != nil {
				return leasePage[leaseListingItem]{}, fmt.Errorf("%s第 %d 页响应格式错误: %w", label, page, err)
			}
			if envelope.Code == apiCodeEmptyList {
				return leasePage[leaseListingItem]{}, nil
			}
			if envelope.Code != 0 {
				return leasePage[leaseListingItem]{}, fmt.Errorf("%s第 %d 页平台返回 code=%d msg=%s", label, page, envelope.Code, envelope.Msg)
			}
			var data leaseListingListData
			if err := json.Unmarshal(envelope.Data, &data); err != nil {
				return leasePage[leaseListingItem]{}, fmt.Errorf("%s第 %d 页数据格式错误: %w", label, page, err)
			}
			pg := leasePage[leaseListingItem]{rows: data.CommodityInfoList, last: soonDue}
			if data.PageIndex.text != "" {
				pg.hasEcho = true
				pg.echo, err = data.PageIndex.Number().Int64()
				if err != nil {
					return pg, fmt.Errorf("%s第 %d 页 pageIndex %q: %w", label, page, data.PageIndex.text, err)
				}
			}
			return pg, nil
		},
		func(it leaseListingItem) string { return it.ID.String() },
	)

	listings := make([]platform.LeaseListing, 0, len(raw))
	for _, it := range raw {
		l := platform.LeaseListing{
			SoonDue: soonDue, FreeRent: it.FreeRent,
			PlatformMaxDailyRentFen: maxDailyFen(it),
			CommodityID:             it.ID.String(),
			AssetID:                 it.SteamAssetID.String(),
			TemplateID:              it.TemplateID.String(),
			ItemName:                it.Name,
			Category:                platform.LeaseCategory(it.Name),
			Channel:                 channel,
			MaxDays:                 it.LeaseMaxDays,
			CanSell:                 bool(it.CommodityCanSell),
		}
		// Preserve the listing for duplicate checks even when a required
		// term is unavailable. Never use a blank amount as a zero quote.
		var parseErr error
		l.MissingShortRent = it.ShortLeaseAmount.text == ""
		if !l.MissingShortRent {
			l.ShortDailyRent, parseErr = yuanToFen(it.ShortLeaseAmount.Number())
			if parseErr != nil {
				return listings, false, fmt.Errorf("listing %s shortLeaseAmount: %w", l.CommodityID, parseErr)
			}
		}
		l.MissingDeposit = it.DepositAmount.text == ""
		if !l.MissingDeposit {
			l.Deposit, parseErr = yuanToFen(it.DepositAmount.Number())
			if parseErr != nil {
				return listings, false, fmt.Errorf("listing %s depositAmount: %w", l.CommodityID, parseErr)
			}
		}
		if it.LongLeaseAmount.text != "" {
			longV, err := yuanToFen(it.LongLeaseAmount.Number())
			if err != nil {
				return listings, false, fmt.Errorf("listing longLeaseAmount %q: %w", it.LongLeaseAmount.text, err)
			}
			if longV != 0 {
				l.LongDailyRent = &longV
			}
		}
		if price := stripCurrencyPrefix(it.ReferencePrice); price != "" {
			ref, err := yuanToFen(json.Number(price))
			if err != nil {
				return listings, false, fmt.Errorf("listing referencePrice %q: %w", it.ReferencePrice, err)
			}
			l.ReferencePrice = ref
		}
		listings = append(listings, l)
	}
	if err != nil {
		return listings, false, err
	}
	return listings, complete, nil
}

// ---------------------------------------------------------------------------
// Quotes
// ---------------------------------------------------------------------------

type leaseQuoteListData struct {
	CommodityList []leaseQuoteItem `json:"CommodityList"`
	PageIndex     json.Number      `json:"pageIndex"`
}

type leaseQuoteItem struct {
	ID                 flexID     `json:"id"`
	CommodityName      string     `json:"CommodityName"`
	LeaseUnitPrice     flexNumber `json:"LeaseUnitPrice"`
	LongLeaseUnitPrice flexNumber `json:"LongLeaseUnitPrice"`
	LeaseDeposit       flexNumber `json:"LeaseDeposit"`
}

// Quotes fetches the on-shelf lease market for one template. The shortest
// and longest rents may live on different pages, so all pages are fetched
// under the Task 2 pagination guards; a failed page makes the whole group
// unusable (no partial minimum is returned). Quotes with invalid money are
// dropped, not fatal.
// maxDailyFen parses the optional platform daily-rent cap; 0 = unknown.
func maxDailyFen(it leaseListingItem) int64 {
	if it.MaxDailyRent.text == "" {
		return 0
	}
	v, err := yuanToFen(it.MaxDailyRent.Number())
	if err != nil {
		return 0
	}
	return v
}

func (c *Client) Quotes(ctx context.Context, key platform.QuoteKey) ([]platform.Quote, error) {
	c.registerDevice(ctx)
	const pageSize = 50
	raw, _, err := fetchPaged(ctx, "quotes", pageSize,
		func(ctx context.Context, page int) (leasePage[leaseQuoteItem], error) {
			body := map[string]any{
				"hasLease": "true", "haveBuZhangType": 0, "listSortType": "2",
				"listType": 30, "mergeFlag": 0, "pageIndex": page, "pageSize": pageSize,
				"sortType": "1", "sortTypeKey": "LEASE_DEFAULT", "status": "20",
				"stickerAbrade": 0, "stickersIsSort": false,
				"templateId": key.TemplateID, "ultraLongLeaseMoreZones": 0,
				"userId": c.userID, "Sessionid": c.session.DeviceID(),
			}
			if key.LongLeaseDays > 0 {
				body["longLeaseDays"] = key.LongLeaseDays
			}
			respBody, err := c.leaseDo(ctx, sdk.OpListLeaseQuotes(), body)
			if err != nil {
				return leasePage[leaseQuoteItem]{}, err
			}
			data, err := parseYoupin[leaseQuoteListData](respBody)
			if err != nil {
				return leasePage[leaseQuoteItem]{}, fmt.Errorf("quotes envelope: %w", err)
			}
			return leasePage[leaseQuoteItem]{rows: data.CommodityList, echo: numInt64(data.PageIndex), hasEcho: data.PageIndex.String() != ""}, nil
		},
		func(it leaseQuoteItem) string { return it.ID.String() },
	)
	if err != nil {
		return nil, err
	}

	quotes := make([]platform.Quote, 0, len(raw))
	for _, it := range raw {
		short, err := yuanToFen(it.LeaseUnitPrice.Number())
		if err != nil || short <= 0 {
			continue
		}
		deposit, err := yuanToFen(it.LeaseDeposit.Number())
		if err != nil {
			continue
		}
		q := platform.Quote{
			CommodityID:    it.ID.String(),
			ItemName:       it.CommodityName,
			TemplateID:     key.TemplateID,
			ShortDailyRent: short,
			Deposit:        deposit,
			FetchedAt:      time.Now().UnixMilli(),
		}
		if it.LongLeaseUnitPrice.Number().String() != "" {
			longV, err := yuanToFen(it.LongLeaseUnitPrice.Number())
			if err != nil {
				continue
			}
			if longV != 0 {
				q.LongDailyRent = &longV
			}
		}
		quotes = append(quotes, q)
	}
	return quotes, nil
}

// Inspect re-queries the list relevant to the ref kind and returns the
// matched object's live state. Not found → Found=false; source failure →
// SourceComplete=false.
func (c *Client) Inspect(ctx context.Context, ref platform.TargetRef) (platform.LiveState, error) {
	return c.inspect(ctx, ref, c.fetchInventory, c.fetchAllListings)
}

// SimulationInspector scopes two lazy reads to a single dry run. No cached
// response is shared with the next round or a real submission.
func (c *Client) SimulationInspector() func(context.Context, platform.TargetRef) (platform.LiveState, error) {
	inventory := onceList(c.fetchInventory)
	listings := onceList(c.fetchAllListings)
	return func(ctx context.Context, ref platform.TargetRef) (platform.LiveState, error) {
		return c.inspect(ctx, ref, inventory, listings)
	}
}

type fetchList[T any] func(context.Context) ([]T, bool, error)

func onceList[T any](fetch fetchList[T]) fetchList[T] {
	var once sync.Once
	var rows []T
	var complete bool
	var err error
	return func(ctx context.Context) ([]T, bool, error) {
		once.Do(func() { rows, complete, err = fetch(ctx) })
		return rows, complete, err
	}
}

func (c *Client) inspect(ctx context.Context, ref platform.TargetRef, inventory fetchList[platform.LeaseInventoryItem], list fetchList[platform.LeaseListing]) (platform.LiveState, error) {
	switch ref.Kind {
	case "order":
		orders, _, complete, err := c.fetchLeasedOut(ctx)
		if err != nil {
			return platform.LiveState{SourceComplete: false}, nil
		}
		for _, o := range orders {
			if o.OrderID == ref.OrderID {
				return platform.LiveState{
					Found: true, Kind: "order", OrderID: o.OrderID, AssetID: o.AssetID,
					ExpiresAt: o.ExpiresAt, SourceComplete: complete,
				}, nil
			}
		}
		return platform.LiveState{SourceComplete: complete}, nil
	case "listing":
		listings, complete, err := list(ctx)
		optionalErr := isOptionalListingSourceError(err)
		if err != nil && (!complete || errors.Is(err, errCredential) || !optionalErr) {
			return platform.LiveState{SourceComplete: false}, nil
		}
		for _, l := range listings {
			if l.CommodityID == ref.CommodityID {
				return platform.LiveState{
					Found: true, Kind: "listing", CommodityID: l.CommodityID, AssetID: l.AssetID,
					ShortDailyRent: l.ShortDailyRent, LongDailyRent: l.LongDailyRent, Deposit: l.Deposit, MaxDays: l.MaxDays, CanSell: l.CanSell, Channel: l.Channel, SoonDue: l.SoonDue,
					SourceComplete: complete && !l.MissingTerms(),
				}, nil
			}
		}
		return platform.LiveState{SourceComplete: complete && !optionalErr}, nil
	case "asset":
		items, complete, err := inventory(ctx)
		if err != nil {
			return platform.LiveState{SourceComplete: false}, err
		}
		for _, it := range items {
			if it.AssetID == ref.AssetID {
				return platform.LiveState{
					Found: true, Kind: "asset", AssetID: it.AssetID, Inventory: &it,
					SourceComplete: complete,
				}, nil
			}
		}
		return platform.LiveState{SourceComplete: complete}, nil
	case "asset_listing":
		// 按 AssetID 在两个挂单渠道查找关联商品（上架回查/防重复上架）
		listings, complete, err := list(ctx)
		optionalErr := isOptionalListingSourceError(err)
		if err != nil && (!complete || errors.Is(err, errCredential) || !optionalErr) {
			return platform.LiveState{SourceComplete: false}, nil
		}
		for _, l := range listings {
			if l.AssetID == ref.AssetID {
				return platform.LiveState{
					Found: true, Kind: "listing", AssetID: l.AssetID, CommodityID: l.CommodityID,
					ShortDailyRent: l.ShortDailyRent, LongDailyRent: l.LongDailyRent, Deposit: l.Deposit, MaxDays: l.MaxDays, CanSell: l.CanSell, Channel: l.Channel, SoonDue: l.SoonDue,
					SourceComplete: complete && !l.MissingTerms(),
				}, nil
			}
		}
		return platform.LiveState{SourceComplete: complete && !optionalErr}, nil
	default:
		return platform.LiveState{}, fmt.Errorf("unsupported inspect kind %q", ref.Kind)
	}
}

// ---------------------------------------------------------------------------
// Pagination guard
// ---------------------------------------------------------------------------

type leasePage[T any] struct {
	more, last bool
	rows       []T
	echo       int64 // 0 = 未返回页码
	hasEcho    bool
}

// fetchPaged pages a list with integrity guards: short or empty page ends
// (complete); a full page that adds no new IDs, an echoed page mismatch, a
// mid-way failure or exceeding the page cap marks the source incomplete.
func fetchPaged[T any](
	ctx context.Context,
	name string,
	pageSize int,
	fetch func(ctx context.Context, page int) (leasePage[T], error),
	idOf func(T) string,
) (rows []T, complete bool, err error) {
	seen := map[string]bool{}
	for page := 1; page <= leasePageCap; page++ {
		if err := ctx.Err(); err != nil {
			return rows, false, err
		}
		pg, err := fetch(ctx, page)
		if err != nil {
			return rows, false, err
		}
		if pg.hasEcho && pg.echo != int64(page) {
			return rows, false, fmt.Errorf("%s page index mismatch: requested %d got %d", name, page, pg.echo)
		}
		if len(pg.rows) == 0 {
			return rows, true, nil
		}
		newCount := 0
		for _, r := range pg.rows {
			id := idOf(r)
			if id == "" {
				// 无 ID 的行无法判重，保守标记不完整
				return append(rows, pg.rows...), false, fmt.Errorf("%s page %d contains row without id", name, page)
			}
			if !seen[id] {
				seen[id] = true
				newCount++
			}
		}
		if newCount == 0 {
			return rows, false, fmt.Errorf("%s duplicate page: no new ids on page %d", name, page)
		}
		rows = append(rows, pg.rows...)
		if pg.last || (!pg.more && len(pg.rows) < pageSize) {
			return rows, true, nil
		}
	}
	return rows, false, fmt.Errorf("%s exceeded page cap %d", name, leasePageCap)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// leaseDo performs a request and rejects credential-level failures (session
// expired / risk control) with a sentinel that aborts the snapshot.
func (c *Client) leaseDo(ctx context.Context, op sdk.Operation, body map[string]any) ([]byte, error) {
	status, respBody, err := c.doRequest(ctx, op, nil, body)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("youpin lease API returned HTTP %d", status)
	}
	if err := c.checkAPIError(op.Path, respBody); err != nil {
		return nil, fmt.Errorf("%w: %v", errCredential, err)
	}
	return respBody, nil
}

// cstZone is the platform's local timezone (Asia/Shanghai) for parsing
// CacheExpiration timestamps.
var cstZone = time.FixedZone("CST", 8*3600)

// cacheExpirationMs parses the platform's trade-cooldown expiry
// ("2026-12-24 00:00:00", Beijing time) into unix ms. Absent or
// unparseable values yield 0 (unlock time unknown).
func cacheExpirationMs(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, cstZone)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

// numText converts a numeric id field to its original text form so values
// beyond JS safe-integer range survive.
func numText(n json.Number) string { return n.String() }

func numInt64(n json.Number) int64 {
	if n.String() == "" {
		return 0
	}
	v, err := n.Int64()
	if err != nil {
		if f, ferr := n.Float64(); ferr == nil {
			return int64(f)
		}
		return 0
	}
	return v
}

// Keep bounds and increments from one object together. The app can display
// a range even if it cannot verify which values are valid for submission.
func parseDepositRange(it leaseInventoryItem) *platform.DepositRange {
	var asset depositFields
	if len(it.AssetInfo) > 0 && json.Unmarshal(it.AssetInfo, &asset) != nil {
		asset = depositFields{}
	}
	for _, f := range []depositFields{it.depositFields, asset, it.TemplateInfo.depositFields} {
		if f.MinLeaseDeposit.text == "" && f.MaxLeaseDeposit.text == "" {
			continue
		}
		minFen, err := yuanToFen(f.MinLeaseDeposit.Number())
		if err != nil || minFen <= 0 {
			return nil
		}
		maxFen, err := yuanToFen(f.MaxLeaseDeposit.Number())
		if err != nil || maxFen < minFen {
			return nil
		}
		r := &platform.DepositRange{MinFen: minFen, MaxFen: maxFen, OriginFen: minFen}
		if f.DepositOrigin.text != "" {
			origin, err := yuanToFen(f.DepositOrigin.Number())
			if err != nil {
				return r
			}
			r.OriginFen = origin
		}
		if step, err := yuanToFen(f.DepositStep.Number()); err == nil && step > 0 {
			r.StepFen = step
		}
		return r
	}
	return nil
}

func stripCurrencyPrefix(s string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "¥"), "￥")
}

// yuanToFen converts a decimal yuan amount to integer fen with exact
// decimal semantics: trailing zeros are allowed, non-zero sub-fen digits,
// negative values, invalid formats and int64 overflow are rejected.
func yuanToFen(n json.Number) (int64, error) {
	s := strings.TrimSpace(n.String())
	if s == "" {
		return 0, fmt.Errorf("empty amount")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("negative amount %q", s)
	}
	// Shift the decimal point using digits only. Never round through float64
	// or allocate padding based on an unchecked exponent.
	mantissa := s
	var exponent int64
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		var err error
		exponent, err = strconv.ParseInt(s[i+1:], 10, 32)
		if err != nil {
			return 0, fmt.Errorf("invalid amount %q", s)
		}
		mantissa = s[:i]
	}
	whole, frac, dot := strings.Cut(mantissa, ".")
	if whole == "" || (dot && frac == "") {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	digits := whole + frac
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid amount %q", s)
		}
	}
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return 0, nil
	}
	shift := exponent + 2 - int64(len(frac))
	if shift < 0 {
		end := int64(len(digits)) + shift
		if end <= 0 || strings.Trim(digits[end:], "0") != "" {
			return 0, fmt.Errorf("sub-fen precision %q", s)
		}
		digits = digits[:end]
	} else {
		if int64(len(digits))+shift > 19 {
			return 0, fmt.Errorf("amount overflow %q", s)
		}
		digits += strings.Repeat("0", int(shift))
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount overflow %q", s)
	}
	return v, nil
}

// Normal lease repricing, single-asset listing (including optional inline
// 0CD config), 0CD listing reprice and 0CD sublet opening are supported; the
// executor verifies returned 0CD switch and pricing coefficient by read-back.
func (*Client) LeaseWritesVerified() bool { return true }
