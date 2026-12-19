package model

import "gorm.io/gorm"

type Account struct {
	gorm.Model
	Name             string `gorm:"not null;uniqueIndex" json:"name"`
	Platform         string `gorm:"not null" json:"platform"`
	Cookie           string `gorm:"not null" json:"-"`
	AvailableBalance int64  `gorm:"not null;default:0" json:"availableBalance"`
	FrozenBalance    int64  `gorm:"not null;default:0" json:"frozenBalance"`
	InstantBalance   int64  `gorm:"not null;default:0" json:"instantBalance"`
	PurchaseBalance  int64  `gorm:"not null;default:0" json:"purchaseBalance"`
	Remark           string `json:"remark"`
	Status           string `gorm:"not null;default:active" json:"status"`
	AutoSync         bool   `gorm:"not null;default:false" json:"autoSync"`
	LastSyncAt       *int64 `json:"lastSyncAt"`
	BillLastSyncAt   *int64 `json:"billLastSyncAt"`
}

func (Account) TableName() string { return "accounts" }
