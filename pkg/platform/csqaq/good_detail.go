package csqaq

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const goodDetailPath = "/info/good"

// GoodsDetailResponse is the full response from /info/good?id=X
type GoodsDetailResponse struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data GoodsDetailData `json:"data"`
}

type GoodsDetailData struct {
	GoodsInfo GoodsDetail `json:"goods_info"`
	Dpl       []DplItem   `json:"dpl"`
}

type GoodsDetail struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	MarketHashName string `json:"market_hash_name"`
	GroupHashName  string `json:"group_hash_name"`

	TypeLocalizedName     string `json:"type_localized_name"`
	RarityLocalizedName   string `json:"rarity_localized_name"`
	ExteriorLocalizedName string `json:"exterior_localized_name"`
	QualityLocalizedName  string `json:"quality_localized_name"`
	Img                   string `json:"img"`

	BuffID   int    `json:"buff_id"`
	YyypID   int    `json:"yyyp_id"`
	C5ID     string `json:"c5_id"`
	IgxeID   string `json:"igxe_id"`
	EcoID    string `json:"eco_id"`
	EcoSkuID string `json:"eco_sku_id"`

	BuffSellPrice float64 `json:"buff_sell_price"`
	BuffBuyPrice  float64 `json:"buff_buy_price"`
	BuffSellNum   int     `json:"buff_sell_num"`
	BuffBuyNum    int     `json:"buff_buy_num"`

	YyypSellPrice       float64 `json:"yyyp_sell_price"`
	YyypBuyPrice        float64 `json:"yyyp_buy_price"`
	YyypSellNum         int     `json:"yyyp_sell_num"`
	YyypBuyNum          int     `json:"yyyp_buy_num"`
	YyypLeasePrice      float64 `json:"yyyp_lease_price"`
	YyypLongLeasePrice  float64 `json:"yyyp_long_lease_price"`
	YyypLeaseNum        int     `json:"yyyp_lease_num"`
	YyypLeaseAnnual     float64 `json:"yyyp_lease_annual"`
	YyypLongLeaseAnnual float64 `json:"yyyp_long_lease_annual"`
	YyypTransferPrice   float64 `json:"yyyp_transfer_price"`
	YyypSteamPrice      float64 `json:"yyyp_steam_price"`

	C5SellPrice      float64 `json:"c5_sell_price"`
	C5BuyPrice       float64 `json:"c5_buy_price"`
	C5SellNum        int     `json:"c5_sell_num"`
	C5BuyNum         int     `json:"c5_buy_num"`
	C5LeasePrice     float64 `json:"c5_lease_price"`
	C5LongLeasePrice float64 `json:"c5_long_lease_price"`

	IgxeSellPrice      float64 `json:"igxe_sell_price"`
	IgxeBuyPrice       float64 `json:"igxe_buy_price"`
	IgxeSellNum        int     `json:"igxe_sell_num"`
	IgxeBuyNum         int     `json:"igxe_buy_num"`
	IgxeLeasePrice     float64 `json:"igxe_lease_price"`
	IgxeLongLeasePrice float64 `json:"igxe_long_lease_price"`
	IgxeLeaseNum       int     `json:"igxe_lease_num"`

	EcoSellPrice float64 `json:"eco_sell_price"`
	EcoBuyPrice  float64 `json:"eco_buy_price"`
	EcoSellNum   int     `json:"eco_sell_num"`
	EcoBuyNum    int     `json:"eco_buy_num"`

	SellPriceRate1   float64 `json:"sell_price_rate_1"`
	SellPriceRate7   float64 `json:"sell_price_rate_7"`
	SellPriceRate15  float64 `json:"sell_price_rate_15"`
	SellPriceRate30  float64 `json:"sell_price_rate_30"`
	SellPriceRate90  float64 `json:"sell_price_rate_90"`
	SellPriceRate180 float64 `json:"sell_price_rate_180"`
	SellPriceRate365 float64 `json:"sell_price_rate_365"`

	Statistic        int     `json:"statistic"`
	RankNum          int     `json:"rank_num"`
	RankNumChange    int     `json:"rank_num_change"`
	TurnoverNumber   int     `json:"turnover_number"`
	TurnoverAvgPrice float64 `json:"turnover_avg_price"`
	MinFloat         float64 `json:"min_float"`
	MaxFloat         float64 `json:"max_float"`
	DefIndex         int     `json:"def_index"`
	PaintIndex       int     `json:"paint_index"`
	UpdatedAt        string  `json:"updated_at"`
}

type DplItem struct {
	Key           int     `json:"key"`
	Label         string  `json:"label"`
	Value         string  `json:"value"`
	DefIndex      int     `json:"def_index"`
	PaintIndex    int     `json:"paint_index"`
	ShortNameEn   string  `json:"short_name_en"`
	BuffSellPrice float64 `json:"buff_sell_price"`
	BuffBuyPrice  float64 `json:"buff_buy_price"`
}

// FetchGoodDetail fetches a single goods detail from csqaq.
func (c *Client) FetchGoodDetail(ctx context.Context, goodID int) (*GoodsDetailResponse, error) {
	headers := http.Header{}
	headers.Set("ApiToken", c.apiToken)

	query := map[string]string{"id": fmt.Sprintf("%d", goodID)}
	status, respBody, err := c.client.DoRequest(ctx, "GET", goodDetailPath, query, nil, headers)
	if err != nil {
		return nil, fmt.Errorf("csqaq: fetch good detail id=%d: %w", goodID, err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("csqaq: fetch good detail http %d: %s", status, string(respBody))
	}

	var ar GoodsDetailResponse
	if err := json.Unmarshal(respBody, &ar); err != nil {
		return nil, fmt.Errorf("csqaq: unmarshal good detail: %w", err)
	}
	if ar.Code != 200 {
		return nil, fmt.Errorf("csqaq: good detail api error code=%d msg=%q", ar.Code, ar.Msg)
	}
	return &ar, nil
}
