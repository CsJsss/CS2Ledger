package youpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/httpclient"
	sdk "github.com/CsJsss/cs2-uuyp-sdk/generated/go"
	uuyp "github.com/CsJsss/cs2-uuyp-sdk/sdk"
)

// ---------------------------------------------------------------------------
// Reprice
// ---------------------------------------------------------------------------

// repriceInitRaw fetches the raw reprice-init response for one commodity.
func (c *Client) repriceInitRaw(ctx context.Context, commodityID string) ([]byte, error) {
	return c.leaseDo(ctx, sdk.OpGetRepriceInfo(), map[string]any{
		"changePriceChannel": 0,
		"commodityIdList":    []string{commodityID},
		"gameId":             youpinGameID,
		"Sessionid":          c.session.DeviceID(),
	})
}

type repricePrecheckData struct {
	CommodityList []repricePrecheckItem `json:"commodityList"`
}

type repricePrecheckItem struct {
	CommodityID        flexID     `json:"commodityId"`
	IsCanLease         flag       `json:"isCanLease"`
	IsCanSold          flag       `json:"isCanSold"`
	LeaseDeposit       flexNumber `json:"leaseDeposit"`
	LeaseMaxDays       int64      `json:"leaseMaxDays"`
	LeaseUnitPrice     flexNumber `json:"leaseUnitPrice"`
	LongLeaseUnitPrice flexNumber `json:"longLeaseUnitPrice"`
	Price              flexNumber `json:"price"`
	CompensationType   *int64     `json:"compensationType"`
}

type repriceSubmitData struct {
	SuccessCount int                 `json:"SuccessCount"`
	FailCount    int                 `json:"FailCount"`
	Commoditys   []repriceItemResult `json:"Commoditys"`
}

type repriceItemResult struct {
	CommodityID flexID `json:"CommodityId"`
	IsSuccess   int    `json:"IsSuccess"`
	Message     string `json:"Message"`
}

// RepricePrecheck is the read-only terms precheck. Never submits a price
// change.
func (c *Client) RepricePrecheck(ctx context.Context, commodityID string) (*platform.RepriceTerms, error) {
	return c.fetchRepriceTerms(ctx, commodityID)
}

func (c *Client) RepricePrecheckChannel(ctx context.Context, commodityID string, channel platform.LeaseChannel) (*platform.RepriceTerms, error) {
	return c.fetchRepriceTermsForChannel(ctx, commodityID, channel)
}

// ---------------------------------------------------------------------------
// Read-only contract shape probes
// ---------------------------------------------------------------------------

// RepriceInitShape reports the full field-name/type layout of the reprice
// precheck response for one commodity, per section. Values are never
// included.
func (c *Client) RepriceInitShape(ctx context.Context, commodityID string) (string, error) {
	respBody, err := c.repriceInitRaw(ctx, commodityID)
	if err != nil {
		return "", err
	}
	data, err := parseYoupin[json.RawMessage](respBody)
	if err != nil {
		return "", err
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(data, &sections); err != nil {
		return "", fmt.Errorf("reprice init sections: %w", err)
	}
	lines := []string{"data=" + jsonShape(data, -1)}
	for _, section := range []string{"sellingProductPropMap", "normalLeaseCompensationMap", "ultraLongLeaseDataMap"} {
		raw, ok := sections[section]
		if !ok {
			lines = append(lines, section+"=missing")
			continue
		}
		var rows map[string]json.RawMessage
		if json.Unmarshal(raw, &rows) != nil {
			lines = append(lines, section+"="+jsonShape(raw, -1))
			continue
		}
		row, ok := rows[commodityID]
		if !ok {
			lines = append(lines, section+"=missing_row_"+commodityID)
			continue
		}
		lines = append(lines, section+"="+jsonShape(row, -1))
	}
	return strings.Join(lines, "\n"), nil
}

// ZeroCDRentConfig returns the raw zero-CD rent configuration row for one
// commodity from the reprice init response. It is contract evidence for the
// account's own listing (switch and pricing values), so values are included;
// nothing else from the response is exposed.
func (c *Client) ZeroCDRentConfig(ctx context.Context, commodityID string) (string, error) {
	respBody, err := c.repriceInitRaw(ctx, commodityID)
	if err != nil {
		return "", err
	}
	data, err := parseYoupin[json.RawMessage](respBody)
	if err != nil {
		return "", err
	}
	var sections struct {
		ZeroCDRentConfigMap map[string]json.RawMessage `json:"zeroCDRentConfigMap"`
	}
	if err := json.Unmarshal(data, &sections); err != nil {
		return "", fmt.Errorf("zero-CD config sections: %w", err)
	}
	row, ok := sections.ZeroCDRentConfigMap[commodityID]
	if !ok {
		return "", fmt.Errorf("zero-CD config missing commodity %s", commodityID)
	}
	return string(row), nil
}

var listingInitCandidatePaths = []string{
	"/api/youpin/bff/new/commodity/commodity/sell/v3/init/info",
	"/api/youpin/bff/new/commodity/commodity/sell/lease/v3/init/info",
	"/api/youpin/bff/new/commodity/commodity/lease/v3/init/info",
}

// ListingInitCandidateShapes probes the whitelisted read-only listing-init
// endpoints for one asset and reports each endpoint's status and field
// layout. Values are never included.
func (c *Client) ListingInitCandidateShapes(ctx context.Context, assetID string) (string, error) {
	lines := make([]string, 0, len(listingInitCandidatePaths))
	for _, path := range listingInitCandidatePaths {
		body := map[string]any{
			"assetIdList": []string{assetID},
			"gameId":      youpinGameID,
			"Sessionid":   c.session.DeviceID(),
		}
		status, respBody, err := c.doRequest(ctx, sdk.Operation{Method: "POST", Path: path}, nil, body)
		if err != nil {
			lines = append(lines, fmt.Sprintf("path=%s error=%v", path, err))
			continue
		}
		if status >= 400 {
			lines = append(lines, fmt.Sprintf("path=%s code=%d", path, status))
			continue
		}
		var envelope struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if json.Unmarshal(respBody, &envelope) != nil || envelope.Code != 0 {
			lines = append(lines, fmt.Sprintf("path=%s code=%d msg=%s", path, envelope.Code, envelope.Msg))
			continue
		}
		data, err := parseYoupin[json.RawMessage](respBody)
		if err != nil {
			lines = append(lines, fmt.Sprintf("path=%s error=%v", path, err))
			continue
		}
		lines = append(lines, fmt.Sprintf("path=%s code=0 shape=%s", path, jsonShape(data, -1)))
	}
	return strings.Join(lines, "\n"), nil
}

// RepriceCompensationShape returns only the field layout of the platform's
// compensation options for one commodity. It never includes response values.
func (c *Client) RepriceCompensationShape(ctx context.Context, commodityID string) (string, error) {
	if _, err := strconv.ParseInt(commodityID, 10, 64); err != nil {
		return "", fmt.Errorf("invalid commodity ID: %w", err)
	}
	respBody, err := c.repriceInitRaw(ctx, commodityID)
	if err != nil {
		return "", err
	}
	data, err := parseYoupin[map[string]json.RawMessage](respBody)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, 2)
	for _, section := range []string{"normalLeaseCompensationMap", "ultraLongLeaseDataMap"} {
		var rows map[string]map[string]any
		if json.Unmarshal(data[section], &rows) != nil {
			continue
		}
		row, ok := rows[commodityID]
		if !ok {
			continue
		}
		if section == "normalLeaseCompensationMap" {
			parts = append(parts, "normal="+shapeValue(row, -2))
		} else {
			parts = append(parts, "ultraLongOptions="+shapeValue(row["compensationModeDTOList"], -2))
		}
	}
	return strings.Join(parts, "\n"), nil
}

// RepriceCompensationLabels reads only the public-facing option names and
// numeric codes from the init response. No prices or account fields leak.
func (c *Client) RepriceCompensationLabels(ctx context.Context, commodityID string) (string, error) {
	if _, err := strconv.ParseInt(commodityID, 10, 64); err != nil {
		return "", fmt.Errorf("invalid commodity ID: %w", err)
	}
	respBody, err := c.repriceInitRaw(ctx, commodityID)
	if err != nil {
		return "", err
	}
	var data struct {
		NormalLeaseCompensationMap map[string]struct {
			CompensationTypeCode *int64 `json:"compensationTypeCode"`
			CompensationModeMap  map[string]struct {
				Title      string `json:"compensationTitle"`
				TextPrefix string `json:"compensationTextPrefix"`
				TypeText   string `json:"compensationTypeText"`
				Mode       int64  `json:"mode"`
			} `json:"compensationModeMap"`
		} `json:"normalLeaseCompensationMap"`
		UltraLongLeaseDataMap map[string]struct {
			CompensationModeDTOList []struct {
				Title      string `json:"compensationTitle"`
				TextPrefix string `json:"compensationTextPrefix"`
				TypeText   string `json:"compensationTypeText"`
				Mode       int64  `json:"mode"`
			} `json:"compensationModeDTOList"`
		} `json:"ultraLongLeaseDataMap"`
	}
	parsed, err := parseYoupin[json.RawMessage](respBody)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(parsed, &data); err != nil {
		return "", err
	}
	var lines []string
	if normal, ok := data.NormalLeaseCompensationMap[commodityID]; ok {
		code := "missing"
		if normal.CompensationTypeCode != nil {
			code = strconv.FormatInt(*normal.CompensationTypeCode, 10)
		}
		lines = append(lines, "current_compensation_type_code="+code)
		keys := make([]string, 0, len(normal.CompensationModeMap))
		for key := range normal.CompensationModeMap {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			option := normal.CompensationModeMap[key]
			lines = append(lines, fmt.Sprintf("normal_option key=%s mode=%d title=%q prefix=%q type=%q", key, option.Mode, option.Title, option.TextPrefix, option.TypeText))
		}
	}
	if ultra, ok := data.UltraLongLeaseDataMap[commodityID]; ok {
		for _, option := range ultra.CompensationModeDTOList {
			lines = append(lines, fmt.Sprintf("ultra_long_option mode=%d title=%q prefix=%q type=%q", option.Mode, option.Title, option.TextPrefix, option.TypeText))
		}
	}
	return strings.Join(lines, "\n"), nil
}

// fetchRepriceTerms reads the platform's current terms for a commodity via
// the precheck endpoint.
func (c *Client) fetchRepriceTerms(ctx context.Context, commodityID string) (*platform.RepriceTerms, error) {
	return c.fetchRepriceTermsForChannel(ctx, commodityID, platform.LeaseChannelNormal)
}

func (c *Client) fetchRepriceTermsForChannel(ctx context.Context, commodityID string, channel platform.LeaseChannel) (*platform.RepriceTerms, error) {
	respBody, err := c.repriceInitRaw(ctx, commodityID)
	if err != nil {
		return nil, err
	}
	data, err := parseYoupin[repricePrecheckData](respBody)
	if err != nil {
		return nil, fmt.Errorf("reprice precheck envelope: %w", err)
	}
	for _, it := range data.CommodityList {
		if it.CommodityID.String() != commodityID {
			continue
		}
		deposit, err := yuanToFen(it.LeaseDeposit.Number())
		if err != nil {
			return nil, fmt.Errorf("reprice precheck deposit %q: %w", it.LeaseDeposit.Number(), err)
		}
		short, err := yuanToFen(it.LeaseUnitPrice.Number())
		if err != nil || short <= 0 {
			return nil, fmt.Errorf("invalid current rent for %s", commodityID)
		}
		terms := &platform.RepriceTerms{
			CurrentShortFen:  short,
			DepositFen:       deposit,
			MaxDays:          it.LeaseMaxDays,
			CanSell:          bool(it.IsCanSold),
			CompensationType: it.CompensationType,
			IsCanLease:       bool(it.IsCanLease),
		}
		if it.LongLeaseUnitPrice.Number().String() != "" {
			longV, err := yuanToFen(it.LongLeaseUnitPrice.Number())
			if err != nil {
				return nil, fmt.Errorf("reprice precheck long %q: %w", it.LongLeaseUnitPrice.Number(), err)
			}
			if longV != 0 {
				terms.CurrentLongFen = &longV
			}
		}
		if it.IsCanSold && it.Price.Number().String() != "" {
			price, err := yuanToFen(it.Price.Number())
			if err != nil {
				return nil, fmt.Errorf("reprice precheck price %q: %w", it.Price.Number(), err)
			}
			terms.SellPriceFen = &price
		}
		if channel == platform.LeaseChannelZeroCD {
			return nil, fmt.Errorf("0CD legacy precheck lacks a verified channel binding")
		}
		return terms, nil
	}
	if data.CommodityList != nil {
		return nil, nil
	}
	// The current v3 init response exposes per-commodity configuration maps
	// instead of commodityList. Its rent and deposit fields can be null, so
	// read those terms from the live listing and only take the compensation
	// code from this response. Sale-enabled listings remain blocked because
	// this response has no reliable sale price to preserve.
	var modern struct {
		SellingProductPropMap map[string]struct {
			CommodityID flexID `json:"commodityId"`
		} `json:"sellingProductPropMap"`
		NormalLeaseCompensationMap map[string]struct {
			CompensationTypeCode *int64 `json:"compensationTypeCode"`
		} `json:"normalLeaseCompensationMap"`
		ZeroCDRentConfigMap map[string]struct {
			ZeroCDRentSwitch                   int64      `json:"zeroCDRentSwitch"`
			PricingType                        flexNumber `json:"pricingType"`
			MarketDynamicPricingMinCoefficient flexNumber `json:"marketDynamicPricingMinCoefficient"`
		} `json:"zeroCDRentConfigMap"`
	}
	if parsed, err := parseYoupin[json.RawMessage](respBody); err == nil {
		_ = json.Unmarshal(parsed, &modern)
	}
	product, productOK := modern.SellingProductPropMap[commodityID]
	comp, compOK := modern.NormalLeaseCompensationMap[commodityID]
	if productOK && compOK && product.CommodityID.String() == commodityID && comp.CompensationTypeCode != nil {
		state, err := c.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: commodityID})
		if err != nil || !state.Found || !state.SourceComplete || state.CommodityID != commodityID || state.Channel != channel || state.AssetID == "" || state.ShortDailyRent <= 0 || state.Deposit <= 0 || state.MaxDays <= 0 {
			return nil, fmt.Errorf("precheck live listing incomplete or changed: %v", err)
		}
		if state.CanSell {
			return nil, fmt.Errorf("precheck response lacks sale price for sell-enabled listing %s", commodityID)
		}
		terms := &platform.RepriceTerms{
			DepositFen: state.Deposit, MaxDays: state.MaxDays, CanSell: false,
			CompensationType: comp.CompensationTypeCode, IsCanLease: true,
			CurrentShortFen: state.ShortDailyRent, CurrentLongFen: state.LongDailyRent,
		}
		if zero, ok := modern.ZeroCDRentConfigMap[commodityID]; ok {
			pricingType, hasType := parseFlexInt64(zero.PricingType)
			coefficient, hasCoefficient := parseFlexInt64(zero.MarketDynamicPricingMinCoefficient)
			terms.ZeroCD = &platform.ZeroCDTerms{
				Switch:            zero.ZeroCDRentSwitch,
				PricingType:       pricingType,
				PricingMinPercent: coefficient,
				HasPricingType:    hasType,
				HasMinCoefficient: hasCoefficient,
			}
		}
		return terms, nil
	}
	return nil, fmt.Errorf("precheck missing commodity %s; selected fields: %s; response shape: %s", commodityID, precheckFields(respBody, commodityID), jsonShape(respBody, 0))
}

func precheckFields(body []byte, commodityID string) string {
	var envelope struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return "invalid envelope"
	}
	whitelist := map[string][]string{
		"sellingProductPropMap":      {"commodityId", "leaseDeposit", "leaseMaxDays", "leaseMinDays", "leaseType", "leaseUnitPrice"},
		"normalLeaseCompensationMap": {"compensationTypeCode", "compensationStandardSelectedType", "depositEditable"},
		"ultraLongLeaseDataMap":      {"maxDay", "minDay", "rentDepositShowPrice", "rentMaxPrice", "rentMinPrice"},
	}
	var parts []string
	for _, section := range []string{"sellingProductPropMap", "normalLeaseCompensationMap", "ultraLongLeaseDataMap"} {
		var rows map[string]map[string]any
		if json.Unmarshal(envelope.Data[section], &rows) != nil {
			continue
		}
		row, ok := rows[commodityID]
		if !ok {
			continue
		}
		fields := make([]string, 0, len(whitelist[section]))
		for _, field := range whitelist[section] {
			if value, exists := row[field]; exists {
				encoded, _ := json.Marshal(value)
				fields = append(fields, field+"="+string(encoded))
			}
		}
		parts = append(parts, section+"{"+strings.Join(fields, ",")+"}")
	}
	return strings.Join(parts, " ")
}

// jsonShape reports only field names and JSON types for contract diagnostics.
// Values, including tokens and account data, are never included.
func jsonShape(body []byte, depth int) string {
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return "invalid JSON"
	}
	return shapeValue(value, depth)
}

func shapeValue(value any, depth int) string {
	if depth >= 4 {
		return "..."
	}
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, key+":"+shapeValue(v[key], depth+1))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		if len(v) == 0 {
			return "[0]"
		}
		return fmt.Sprintf("[%d]%s", len(v), shapeValue(v[0], depth+1))
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "bool"
	default:
		return "null"
	}
}

// The SDK uses nested ZeroCDConfig on both ItemInfos and Commoditys.
func applyZeroCD(item map[string]any, cfg *platform.ListZeroCDConfig) error {
	if cfg == nil {
		return nil
	}
	if cfg.PricingType != 0 || cfg.PricingMinPercent <= 0 || cfg.PricingMinPercent > 100 {
		return fmt.Errorf("0CD 动态定价比例无效")
	}
	item["SupportZeroCD"] = 1
	item["ZeroCDConfig"] = map[string]any{"PricingType": 0, "MinCoefficient": strconv.FormatInt(cfg.PricingMinPercent, 10)}
	return nil
}

func (c *Client) Reprice(ctx context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	return c.repriceCore(ctx, req)
}

// repriceCore carries the verified rent and deposit contract plus the
// zero-CD guard. Channel is validated locally before any network call.
func (c *Client) repriceCore(ctx context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	channel := req.Channel
	if channel == "" {
		channel = platform.LeaseChannelNormal
	}
	if channel != platform.LeaseChannelNormal && channel != platform.LeaseChannelZeroCD {
		return rejectedReceipt(req.CommodityID, "未知挂单渠道"), nil
	}
	c.registerDevice(ctx)
	if req.DesiredShortFen <= 0 || (req.DesiredLongFen != nil && *req.DesiredLongFen <= 0) {
		return rejectedReceipt(req.CommodityID, "目标租金必须大于零"), nil
	}

	commodityID, err := strconv.ParseInt(req.CommodityID, 10, 64)
	if err != nil || commodityID <= 0 {
		return rejectedReceipt(req.CommodityID, "商品 ID 非法"), nil
	}

	terms, err := c.fetchRepriceTermsForChannel(ctx, req.CommodityID, channel)
	if err != nil {
		return platform.Receipt{}, err
	}
	if terms == nil {
		return rejectedReceipt(req.CommodityID, "预检未返回该商品条款"), nil
	}
	if terms.ZeroCD != nil && terms.ZeroCD.Switch != 0 && (terms.ZeroCD.Switch != 1 || (channel == platform.LeaseChannelNormal && req.ZeroCD == nil)) {
		return rejectedReceipt(req.CommodityID, "该挂单 0CD 配置已开启或状态未知，调价无法保证保留（已实测会关闭），已暂停"), nil
	}
	if terms.ZeroCD != nil && terms.ZeroCD.HasPricingType && terms.ZeroCD.PricingType == 1 {
		// 自定义短长租价由用户固定，不纳入自动调价；执行器会把该挂单暂停托管。
		return rejectedReceipt(req.CommodityID, platform.ZeroCDCustomPricingReason), nil
	}
	zeroCD := req.ZeroCD
	if zeroCD != nil {
		if terms.ZeroCD == nil {
			if channel == platform.LeaseChannelZeroCD {
				return rejectedReceipt(req.CommodityID, "预检缺少挂单 0CD 配置，无法保留现有系数，已暂停"), nil
			}
		} else {
			if !terms.ZeroCD.HasPricingType {
				return rejectedReceipt(req.CommodityID, "挂单 0CD 定价方式缺失，调价无法保留，已暂停"), nil
			}
			if terms.ZeroCD.PricingType != 0 {
				return rejectedReceipt(req.CommodityID, fmt.Sprintf("挂单 0CD 定价方式不支持（pricingType=%d），调价无法保留，已暂停", terms.ZeroCD.PricingType)), nil
			}
			if !terms.ZeroCD.HasMinCoefficient || terms.ZeroCD.PricingMinPercent <= 0 {
				return rejectedReceipt(req.CommodityID, "挂单 0CD 动态定价系数缺失，调价无法保留，已暂停"), nil
			}
			zeroCD = &platform.ListZeroCDConfig{PricingType: 0, PricingMinPercent: terms.ZeroCD.PricingMinPercent}
		}
	}
	if terms.CanSell {
		return rejectedReceipt(req.CommodityID, "租售同挂调价尚未通过真实契约验证"), nil
	}
	// 逐项保留：押金、租期、出售开关、售价缺失即拒绝
	longChanged := (terms.CurrentLongFen == nil) != (req.Preserve.CurrentLongFen == nil) || (terms.CurrentLongFen != nil && req.Preserve.CurrentLongFen != nil && *terms.CurrentLongFen != *req.Preserve.CurrentLongFen)
	if !terms.IsCanLease || longChanged || terms.CurrentShortFen != req.Preserve.CurrentShortFen || terms.DepositFen != req.Preserve.DepositFen || terms.MaxDays != req.Preserve.MaxDays ||
		terms.CanSell != req.Preserve.CanSell || (req.StrictPreserve && (!platform.SameOptionalInt64(terms.SellPriceFen, req.Preserve.SellPriceFen) || !platform.SameOptionalInt64(terms.CompensationType, req.Preserve.CompensationType))) {
		return rejectedReceipt(req.CommodityID, "条款已变化，请重新预览"), nil
	}
	if terms.CanSell && (terms.SellPriceFen == nil || *terms.SellPriceFen <= 0) {
		return rejectedReceipt(req.CommodityID, "无法保留售价"), nil
	}

	days := terms.MaxDays
	if req.DesiredMaxDays != nil {
		days = *req.DesiredMaxDays
		if channel != platform.LeaseChannelZeroCD || terms.MaxDays <= 0 || days <= terms.MaxDays || days < 22 || days > 100 ||
			req.DesiredLongFen == nil || *req.DesiredLongFen > req.DesiredShortFen {
			return rejectedReceipt(req.CommodityID, "转租目标租期或长租报价无效"), nil
		}
	}
	item := map[string]any{
		"CommodityId":    commodityID,
		"IsCanLease":     terms.IsCanLease,
		"IsCanSold":      terms.CanSell,
		"LeaseDeposit":   formatFen(terms.DepositFen),
		"LeaseMaxDays":   days,
		"LeaseUnitPrice": json.Number(formatFen(req.DesiredShortFen)),
	}
	if req.DesiredLongFen != nil {
		item["LongLeaseUnitPrice"] = json.Number(formatFen(*req.DesiredLongFen))
	} else if terms.CurrentLongFen != nil {
		item["LongLeaseUnitPrice"] = json.Number(formatFen(*terms.CurrentLongFen))
	}
	if terms.CompensationType != nil {
		item["CompensationType"] = *terms.CompensationType
	}
	if terms.CanSell {
		item["Price"] = json.Number(formatFen(*terms.SellPriceFen))
	}

	if err := applyZeroCD(item, zeroCD); err != nil {
		return rejectedReceipt(req.CommodityID, err.Error()), nil
	}
	body := map[string]any{
		"Commoditys": []any{item},
		"Sessionid":  c.session.DeviceID(),
	}
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return rejectedReceipt(req.CommodityID, err.Error()), nil
		}
	}
	respBody, err := c.leaseDo(ctx, sdk.OpChangeLeasePrice(), body)
	if err != nil {
		return platform.Receipt{}, err
	}
	data, err := parseYoupin[repriceSubmitData](respBody)
	if err != nil {
		return platform.Receipt{}, fmt.Errorf("reprice submit envelope: %w", err)
	}

	for _, r := range data.Commoditys {
		if r.CommodityID.String() != req.CommodityID {
			continue
		}
		if r.IsSuccess == 1 {
			receipt := acceptedReceipt(req.CommodityID, "")
			receipt.ZeroCD = zeroCD
			return receipt, nil
		}
		return rejectedReceipt(req.CommodityID, r.Message), nil
	}
	// 无逐件结果：不得按顺序推断成功项
	if data.FailCount > 0 {
		return rejectedReceipt(req.CommodityID, "平台未返回逐件结果但存在失败数"), nil
	}
	return unknownReceipt(req.CommodityID), nil
}

// ---------------------------------------------------------------------------
// ListAsset / EnableSublet
// ---------------------------------------------------------------------------

type listAssetResult struct {
	AssetID     int64  `json:"AssetId"`
	CommodityID int64  `json:"CommodityId"`
	Status      int    `json:"Status"`
	Remark      string `json:"Remark"`
}

// ListAsset optionally enables dynamic 0CD pricing in the listing request.
func (c *Client) ListAsset(ctx context.Context, req platform.ListRequest) (platform.Receipt, error) {
	return c.listAssetCore(ctx, req)
}

// listAssetCore carries the normal listing contract plus the zero-CD
// option fields. All config validation is local, before any request.
func (c *Client) listAssetCore(ctx context.Context, req platform.ListRequest) (platform.Receipt, error) {
	c.registerDevice(ctx)
	assetID, err := strconv.ParseInt(req.AssetID, 10, 64)
	if err != nil || assetID <= 0 {
		return rejectedReceipt(req.AssetID, "资产 ID 非法"), nil
	}
	if req.ShortFen <= 0 || req.DepositFen <= 0 || req.MaxDays <= 0 || (req.LongFen != nil && (*req.LongFen <= 0 || *req.LongFen > req.ShortFen)) || req.CompensationType == nil {
		return rejectedReceipt(req.AssetID, "上架租金、押金、租期或赔付条款无效"), nil
	}
	item := map[string]any{
		"AssetId":        assetID,
		"IsCanLease":     true,
		"IsCanSold":      false,
		"LeaseDeposit":   formatFen(req.DepositFen),
		"LeaseMaxDays":   req.MaxDays,
		"LeaseUnitPrice": json.Number(formatFen(req.ShortFen)),
	}
	if req.LongFen != nil {
		item["LongLeaseUnitPrice"] = json.Number(formatFen(*req.LongFen))
	}
	if req.CompensationType != nil {
		item["CompensationType"] = *req.CompensationType
	}
	if err := applyZeroCD(item, req.ZeroCD); err != nil {
		return rejectedReceipt(req.AssetID, err.Error()), nil
	}
	body := map[string]any{
		"GameId":    youpinGameIDInt,
		"ItemInfos": []any{item},
		"Sessionid": c.session.DeviceID(),
	}
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return rejectedReceipt(req.AssetID, err.Error()), nil
		}
	}
	respBody, err := c.leaseDo(ctx, sdk.OpPublishLease(), body)
	if err != nil {
		return platform.Receipt{}, err
	}
	var resp struct {
		Code int               `json:"Code"`
		Msg  string            `json:"Msg"`
		Data []listAssetResult `json:"Data"`
	}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return platform.Receipt{}, fmt.Errorf("list asset envelope: %w", err)
	}
	// A rejected batch may still carry Msg="成功". Only report a detail
	// from the requested asset, and keep a non-zero batch code authoritative.
	for _, r := range resp.Data {
		if strconv.FormatInt(r.AssetID, 10) != req.AssetID {
			continue
		}
		if resp.Code != 0 || r.Status != 1 {
			return rejectedReceipt(req.AssetID, listingRejection(resp.Code, r.Remark, resp.Msg)), nil
		}
		receipt := acceptedReceipt(req.AssetID, strconv.FormatInt(r.CommodityID, 10))
		receipt.ZeroCD = req.ZeroCD
		return receipt, nil
	}
	if resp.Code != 0 {
		return rejectedReceipt(req.AssetID, listingRejection(resp.Code, "", resp.Msg)), nil
	}
	return unknownReceipt(req.AssetID), nil
}

func listingRejection(code int, remark, msg string) string {
	reason := "平台拒绝上架，未返回具体原因"
	for _, detail := range []string{remark, msg} {
		detail = strings.TrimSpace(detail)
		if detail != "" && detail != "成功" && !strings.EqualFold(detail, "success") {
			reason = detail
			break
		}
	}
	if code != 0 {
		return fmt.Sprintf("%s（平台错误码 %d）", reason, code)
	}
	return reason
}

// EnableSublet sends one explicitly selected order. The platform chooses the
// initial rent; a successful response still requires a separate read-back.
func (c *Client) EnableSublet(ctx context.Context, req platform.SubletRequest) (platform.Receipt, error) {
	orderID, err := strconv.ParseInt(req.OrderID, 10, 64)
	if err != nil || orderID <= 0 || req.PricingMinPercent < 1 || req.PricingMinPercent > 100 {
		return rejectedReceipt(req.OrderID, "订单 ID 或自动定价最低比例无效"), nil
	}
	c.registerDevice(ctx)
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return rejectedReceipt(req.OrderID, err.Error()), nil
		}
	}
	body := map[string]any{
		"orderIdList":  []int64{orderID},
		"subletConfig": map[string]any{"subletSwitchFlag": 1, "subletPricingFlag": 1, "pricingMinPercent": strconv.FormatInt(req.PricingMinPercent, 10)},
	}
	respBody, err := c.leaseDo(ctx, sdk.OpEnableSublet(), body)
	if err != nil {
		return platform.Receipt{}, err
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return platform.Receipt{}, fmt.Errorf("sublet open envelope: %w", err)
	}
	if resp.Code != 0 {
		return rejectedReceipt(req.OrderID, fmt.Sprintf("code=%d %s", resp.Code, resp.Msg)), nil
	}
	return acceptedReceipt(req.OrderID, ""), nil
}

func leaseResponseMsg(body []byte) string {
	var env map[string]json.RawMessage
	if json.Unmarshal(body, &env) != nil {
		return ""
	}
	for _, key := range []string{"msg", "Msg", "message", "Message"} {
		raw, ok := env[key]
		if !ok {
			continue
		}
		var msg string
		if json.Unmarshal(raw, &msg) == nil {
			if msg = strings.TrimSpace(msg); msg != "" {
				return msg
			}
		}
	}
	return ""
}

func leaseCodeReason(code int, msg string) string {
	switch code {
	case apiCodeSessionExpired:
		return uuyp.ErrSessionExpired.Error()
	case apiCodeRateLimited:
		return uuyp.ErrRateLimited.Error()
	}
	if msg != "" {
		return fmt.Sprintf("code=%d %s", code, msg)
	}
	return fmt.Sprintf("code=%d", code)
}

// checkUrgeButton runs the official per-order button check (type=3) before
// sending the urge request. A null data payload is expected; the business
// code decides whether the button is available.
func (c *Client) checkUrgeButton(ctx context.Context, orderID string) (bool, string) {
	status, body, err := c.doRequest(ctx, sdk.OpCheckLeaseButton(),
		map[string]string{"type": urgeButtonType, "orderId": orderID}, nil)
	if err != nil {
		return false, fmt.Sprintf("催发货按钮校验失败: %v", err)
	}
	if status >= 300 {
		return false, fmt.Sprintf("催发货按钮校验失败: HTTP %d", status)
	}
	code, ok := uuyp.ResponseCode(body)
	if !ok {
		return false, "催发货按钮校验响应无法解析"
	}
	if code != 0 {
		return false, leaseCodeReason(code, leaseResponseMsg(body))
	}
	return true, ""
}

// UrgeDelivery sends a delivery reminder for a sublet order waiting on the
// previous renter. The official flow checks button type=3 first and then
// posts the same /order/lease/urge/return endpoint used by the app.
func (c *Client) UrgeDelivery(ctx context.Context, req platform.UrgeDeliveryRequest) (platform.Receipt, error) {
	orderID := strings.TrimSpace(req.OrderID)
	if n, err := strconv.ParseInt(orderID, 10, 64); err != nil || n <= 0 {
		return rejectedReceipt(req.OrderID, "订单 ID 无效"), nil
	}
	c.registerDevice(ctx)
	if ok, reason := c.checkUrgeButton(ctx, orderID); !ok {
		return rejectedReceipt(orderID, reason), nil
	}
	body := map[string]any{
		"orderId":   orderID,
		"Sessionid": c.session.DeviceID(),
	}
	status, respBody, err := c.doRequest(ctx, sdk.OpUrgeLeaseReturn(), nil, body)
	if status >= http.StatusInternalServerError {
		return unknownReceipt(orderID), nil
	}
	if status >= http.StatusBadRequest {
		reason := fmt.Sprintf("HTTP %d", status)
		if err != nil {
			reason = err.Error()
		}
		if msg := leaseResponseMsg(respBody); msg != "" {
			reason += " " + msg
		}
		return rejectedReceipt(orderID, reason), nil
	}
	if status >= http.StatusMultipleChoices {
		reason := fmt.Sprintf("HTTP %d", status)
		if err != nil {
			reason = err.Error()
		}
		return rejectedReceipt(orderID, reason), nil
	}
	if err != nil {
		if errors.Is(err, httpclient.ErrRateLimitWait) {
			return rejectedReceipt(orderID, err.Error()), nil
		}
		return unknownReceipt(orderID), nil
	}
	code, ok := uuyp.ResponseCode(respBody)
	if !ok {
		return unknownReceipt(orderID), nil
	}
	if code != 0 {
		return rejectedReceipt(orderID, leaseCodeReason(code, leaseResponseMsg(respBody))), nil
	}
	return acceptedReceipt(orderID, ""), nil
}

func rejectedReceipt(key, reason string) platform.Receipt {
	return platform.Receipt{Status: platform.ReceiptRejected, Items: []platform.ItemResult{{ResourceKey: key, Status: platform.ReceiptRejected, Reason: reason}}}
}

func acceptedReceipt(key, newCommodityID string) platform.Receipt {
	return platform.Receipt{Status: platform.ReceiptAccepted, Items: []platform.ItemResult{{ResourceKey: key, Status: platform.ReceiptAccepted, NewCommodityID: newCommodityID}}}
}

func unknownReceipt(key string) platform.Receipt {
	return platform.Receipt{Status: platform.ReceiptUnknown, Items: []platform.ItemResult{{ResourceKey: key, Status: platform.ReceiptUnknown}}}
}

func formatFen(fen int64) string {
	sign := ""
	if fen < 0 {
		sign = "-"
		fen = -fen
	}
	return fmt.Sprintf("%s%d.%02d", sign, fen/100, fen%100)
}
