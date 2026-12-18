package model

import "gorm.io/gorm"

// GoodsPrice is a snapshot of csqaq /info/good detail for one item (or dpl variant).
type GoodsPrice struct {
	gorm.Model
	GoodID       int    `gorm:"not null;uniqueIndex:idx_gp_good_variant" json:"goodId"`
	ParentGoodID *int   `json:"parentGoodId"`
	VariantKey   string `gorm:"uniqueIndex:idx_gp_good_variant" json:"variantKey"`
	VariantLabel string `json:"variantLabel"`

	Name                  string `gorm:"not null" json:"name"`
	MarketHashName        string `gorm:"not null" json:"marketHashName"`
	GroupHashName         string `json:"groupHashName"`
	TypeLocalizedName     string `json:"typeLocalizedName"`
	RarityLocalizedName   string `json:"rarityLocalizedName"`
	ExteriorLocalizedName string `json:"exteriorLocalizedName"`
	Img                   string `json:"img"`

	BuffSellPrice float64 `json:"buffSellPrice"`
	BuffBuyPrice  float64 `json:"buffBuyPrice"`
	BuffSellNum   int     `json:"buffSellNum"`
	BuffBuyNum    int     `json:"buffBuyNum"`

	YyypSellPrice       float64 `json:"yyypSellPrice"`
	YyypBuyPrice        float64 `json:"yyypBuyPrice"`
	YyypSellNum         int     `json:"yyypSellNum"`
	YyypBuyNum          int     `json:"yyypBuyNum"`
	YyypLeasePrice      float64 `json:"yyypLeasePrice"`
	YyypLongLeasePrice  float64 `json:"yyypLongLeasePrice"`
	YyypLeaseNum        int     `json:"yyypLeaseNum"`
	YyypLeaseAnnual     float64 `json:"yyypLeaseAnnual"`
	YyypLongLeaseAnnual float64 `json:"yyypLongLeaseAnnual"`
	YyypTransferPrice   float64 `json:"yyypTransferPrice"`
	YyypSteamPrice      float64 `json:"yyypSteamPrice"`

	C5SellPrice      float64 `json:"c5SellPrice"`
	C5BuyPrice       float64 `json:"c5BuyPrice"`
	C5SellNum        int     `json:"c5SellNum"`
	C5BuyNum         int     `json:"c5BuyNum"`
	C5LeasePrice     float64 `json:"c5LeasePrice"`
	C5LongLeasePrice float64 `json:"c5LongLeasePrice"`

	IgxeSellPrice      float64 `json:"igxeSellPrice"`
	IgxeBuyPrice       float64 `json:"igxeBuyPrice"`
	IgxeSellNum        int     `json:"igxeSellNum"`
	IgxeBuyNum         int     `json:"igxeBuyNum"`
	IgxeLeasePrice     float64 `json:"igxeLeasePrice"`
	IgxeLongLeasePrice float64 `json:"igxeLongLeasePrice"`
	IgxeLeaseNum       int     `json:"igxeLeaseNum"`

	EcoSellPrice float64 `json:"ecoSellPrice"`
	EcoBuyPrice  float64 `json:"ecoBuyPrice"`
	EcoSellNum   int     `json:"ecoSellNum"`
	EcoBuyNum    int     `json:"ecoBuyNum"`

	SellPriceRate1   float64 `json:"sellPriceRate1"`
	SellPriceRate7   float64 `json:"sellPriceRate7"`
	SellPriceRate15  float64 `json:"sellPriceRate15"`
	SellPriceRate30  float64 `json:"sellPriceRate30"`
	SellPriceRate90  float64 `json:"sellPriceRate90"`
	SellPriceRate180 float64 `json:"sellPriceRate180"`
	SellPriceRate365 float64 `json:"sellPriceRate365"`

	Statistic        int     `json:"statistic"`
	RankNum          int     `json:"rankNum"`
	RankNumChange    int     `json:"rankNumChange"`
	TurnoverNumber   int     `json:"turnoverNumber"`
	TurnoverAvgPrice float64 `json:"turnoverAvgPrice"`
	MinFloat         float64 `json:"minFloat"`
	MaxFloat         float64 `json:"maxFloat"`

	BuffID   int    `json:"buffId"`
	YyypID   int    `json:"yyypId"`
	C5ID     int    `json:"c5Id"`
	IgxeID   int    `json:"igxeId"`
	EcoID    int    `json:"ecoId"`
	EcoSkuID string `json:"ecoSkuId"`

	DefIndex   int `json:"defIndex"`
	PaintIndex int `json:"paintIndex"`

	BestBuyPlatform  string  `json:"bestBuyPlatform"`
	BestBuyPrice     float64 `json:"bestBuyPrice"`
	BestSellPlatform string  `json:"bestSellPlatform"`
	BestSellPrice    float64 `json:"bestSellPrice"`
	MaxSpread        float64 `json:"maxSpread"`
	MaxSpreadRate    float64 `json:"maxSpreadRate"`

	IsStarred      bool   `gorm:"default:0" json:"isStarred"`
	RawJSON        string `json:"rawJson"`
	CsqaqUpdatedAt int64  `json:"csqaqUpdatedAt"`
}

func (GoodsPrice) TableName() string { return "goods_prices" }

// GoodsPriceHistory stores one snapshot per refresh for starred items.
type GoodsPriceHistory struct {
	gorm.Model
	GoodID           int     `gorm:"not null;index:idx_gph_good_time" json:"goodId"`
	VariantKey       string  `json:"variantKey"`
	BestBuyPlatform  string  `json:"bestBuyPlatform"`
	BestBuyPrice     float64 `json:"bestBuyPrice"`
	BestSellPlatform string  `json:"bestSellPlatform"`
	BestSellPrice    float64 `json:"bestSellPrice"`
	MaxSpread        float64 `json:"maxSpread"`
	MaxSpreadRate    float64 `json:"maxSpreadRate"`
	RawJSON          string  `json:"rawJson"`
	RecordedAt       string  `json:"recordedAt"`
}

func (GoodsPriceHistory) TableName() string { return "goods_price_history" }
