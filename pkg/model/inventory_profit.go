package model

// Amounts are in fen, rates in basis points. Nil means the platform supplied no value.
type InventoryProfit struct {
	AccountID   uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	ItemKey     string `gorm:"primaryKey" json:"itemKey"`
	Name        string `json:"name"`
	Quantity    int32  `json:"quantity"`
	Owned       int32  `json:"owned"`
	Rented      int32  `json:"rented"`
	BuyPrice    *int64 `json:"buyPrice,omitempty"`
	MarketPrice *int64 `json:"marketPrice,omitempty"`
	Change      *int64 `json:"change,omitempty"`
	ChangeBP    *int64 `json:"changeBp,omitempty"`
}

type InventoryProfitSnapshot struct {
	AccountID   uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Day         string `gorm:"primaryKey" json:"day"`
	SyncedAt    int64  `json:"syncedAt"`
	Cost        *int64 `json:"cost,omitempty"`
	MarketValue *int64 `json:"marketValue,omitempty"`
	Profit      *int64 `json:"profit,omitempty"`
	ProfitBP    *int64 `json:"profitBp,omitempty"`
	MissingCost int32  `json:"missingCost"`
}

type InventoryProfitReport struct {
	Items   []InventoryProfit         `json:"items"`
	History []InventoryProfitSnapshot `json:"history"`
}
