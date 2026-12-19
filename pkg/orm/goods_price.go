package orm

import (
	"fmt"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"gorm.io/gorm"
)

func (o *ormImpl) UpsertGoodsPrice(gp *model.GoodsPrice) error {
	return o.db.Where("good_id = ? AND variant_key = ?", gp.GoodID, gp.VariantKey).
		Assign(gp).
		FirstOrCreate(gp).Error
}

func (o *ormImpl) BulkUpsertGoodsPrices(items []model.GoodsPrice) error {
	if len(items) == 0 {
		return nil
	}
	return o.db.Transaction(func(tx *gorm.DB) error {
		for i := range items {
			if err := tx.Where("good_id = ? AND variant_key = ?", items[i].GoodID, items[i].VariantKey).
				Assign(&items[i]).
				FirstOrCreate(&items[i]).Error; err != nil {
				return fmt.Errorf("upsert good_id=%d variant=%s: %w", items[i].GoodID, items[i].VariantKey, err)
			}
		}
		return nil
	})
}

func (o *ormImpl) QueryGoodsPrices(f GoodsPriceFilter) (*GoodsPriceQueryResult, error) {
	q := o.db.Model(&model.GoodsPrice{})

	if f.BuyPriceMin != nil {
		q = q.Where("best_buy_price >= ?", *f.BuyPriceMin)
	}
	if f.BuyPriceMax != nil {
		q = q.Where("best_buy_price <= ?", *f.BuyPriceMax)
	}
	if f.SellPriceMin != nil {
		q = q.Where("best_sell_price >= ?", *f.SellPriceMin)
	}
	if f.SellPriceMax != nil {
		q = q.Where("best_sell_price <= ?", *f.SellPriceMax)
	}
	if f.SpreadMin != nil {
		q = q.Where("max_spread >= ?", *f.SpreadMin)
	}
	if f.SpreadMax != nil {
		q = q.Where("max_spread <= ?", *f.SpreadMax)
	}
	if f.SpreadRateMin != nil {
		q = q.Where("max_spread_rate >= ?", *f.SpreadRateMin)
	}
	if f.SpreadRateMax != nil {
		q = q.Where("max_spread_rate <= ?", *f.SpreadRateMax)
	}

	if f.SellNumMin != nil {
		q = q.Where("best_sell_price > 0 AND (buff_sell_num + yyyp_sell_num + c5_sell_num + igxe_sell_num + eco_sell_num) >= ?", *f.SellNumMin)
	}
	if f.BuyNumMin != nil {
		q = q.Where("best_buy_price > 0 AND (buff_buy_num + yyyp_buy_num + c5_buy_num + igxe_buy_num + eco_buy_num) >= ?", *f.BuyNumMin)
	}

	if f.LeaseAnnualMin != nil {
		q = q.Where("yyyp_lease_annual >= ?", *f.LeaseAnnualMin)
	}
	if f.LeaseAnnualMax != nil {
		q = q.Where("yyyp_lease_annual <= ?", *f.LeaseAnnualMax)
	}
	if f.LeaseNumMin != nil {
		q = q.Where("yyyp_lease_num >= ?", *f.LeaseNumMin)
	}

	if len(f.Types) > 0 {
		q = q.Where("type_localized_name IN ?", f.Types)
	}
	if len(f.Rarities) > 0 {
		q = q.Where("rarity_localized_name IN ?", f.Rarities)
	}
	if len(f.Exteriors) > 0 {
		q = q.Where("exterior_localized_name IN ?", f.Exteriors)
	}

	if f.IsStarred != nil {
		q = q.Where("is_starred = ?", *f.IsStarred)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, fmt.Errorf("count goods_prices: %w", err)
	}

	sortBy := "max_spread_rate"
	switch f.SortBy {
	case "spread":
		sortBy = "max_spread"
	case "buy_price":
		sortBy = "best_buy_price"
	case "sell_price":
		sortBy = "best_sell_price"
	case "rank_num":
		sortBy = "rank_num"
	case "updated":
		sortBy = "csqaq_updated_at"
	case "lease_annual":
		sortBy = "yyyp_lease_annual"
	case "turnover_number":
		sortBy = "turnover_number"
	}
	sortDir := "DESC"
	if f.SortDir == "asc" {
		sortDir = "ASC"
	}
	order := sortBy + " " + sortDir

	page := f.Page
	if page < 1 {
		page = 1
	}
	pageSize := f.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize

	var items []model.GoodsPrice
	if err := q.Order(order).Limit(pageSize).Offset(offset).Find(&items).Error; err != nil {
		return nil, fmt.Errorf("query goods_prices: %w", err)
	}

	return &GoodsPriceQueryResult{Items: items, Total: total}, nil
}

func (o *ormImpl) FindGoodsPricesByYyypIDs(ids []int) ([]model.GoodsPrice, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var items []model.GoodsPrice
	err := o.db.Where("yyyp_id IN ?", ids).Find(&items).Error
	return items, err
}

func (o *ormImpl) FindStarredGoodsPrices() ([]model.GoodsPrice, error) {
	var items []model.GoodsPrice
	err := o.db.Where("is_starred = 1").Find(&items).Error
	return items, err
}

func (o *ormImpl) SetStarred(goodID int, variantKey string, starred bool) error {
	return o.db.Model(&model.GoodsPrice{}).
		Where("good_id = ? AND variant_key = ?", goodID, variantKey).
		Update("is_starred", starred).Error
}

func (o *ormImpl) InsertHistory(h *model.GoodsPriceHistory) error {
	return o.db.Create(h).Error
}

func (o *ormImpl) QueryHistory(goodID int, variantKey string) ([]model.GoodsPriceHistory, error) {
	var records []model.GoodsPriceHistory
	err := o.db.Where("good_id = ? AND variant_key = ?", goodID, variantKey).
		Order("recorded_at DESC").
		Find(&records).Error
	return records, err
}
