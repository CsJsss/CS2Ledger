package orm

import (
	"github.com/CsJsss/CS2Ledger/pkg/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (o *ormImpl) SaveInventoryProfits(snapshot model.InventoryProfitSnapshot, items []model.InventoryProfit) error {
	for i := range items {
		items[i].AccountID = snapshot.AccountID
	}
	return o.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("account_id = ?", snapshot.AccountID).Delete(&model.InventoryProfit{}).Error; err != nil {
			return err
		}
		if len(items) > 0 {
			if err := tx.CreateInBatches(items, 80).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&snapshot).Error
	})
}

func (o *ormImpl) GetInventoryProfits(accountID uint) (*model.InventoryProfitReport, error) {
	var report model.InventoryProfitReport
	err := o.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("account_id = ?", accountID).Order("market_price DESC, item_key").Find(&report.Items).Error; err != nil {
			return err
		}
		return tx.Where("account_id = ?", accountID).Order("day").Find(&report.History).Error
	})
	return &report, err
}
