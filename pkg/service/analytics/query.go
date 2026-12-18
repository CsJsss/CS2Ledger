package analytics

import (
	"encoding/json"
	"fmt"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
)

// Query filters and returns goods prices.
func (s *service) Query(filter orm.GoodsPriceFilter) (*orm.GoodsPriceQueryResult, error) {
	result, err := s.ormIntf.QueryGoodsPrices(filter)
	if err != nil {
		return nil, fmt.Errorf("analytics: query: %w", err)
	}
	return result, nil
}

// ToggleStar toggles the starred state of a goods_price record and cleans up history on unstar.
func (s *service) ToggleStar(goodID int, variantKey string) error {
	var gp model.GoodsPrice
	if err := s.db.Where("good_id = ? AND variant_key = ?", goodID, variantKey).First(&gp).Error; err != nil {
		return fmt.Errorf("analytics: find goods_price: %w", err)
	}
	newState := !gp.IsStarred

	// If unstarring, delete history records (cleanup)
	if !newState {
		if err := s.db.Where("good_id = ? AND variant_key = ?", goodID, variantKey).
			Delete(&model.GoodsPriceHistory{}).Error; err != nil {
			return fmt.Errorf("analytics: delete history: %w", err)
		}
	}

	return s.ormIntf.SetStarred(goodID, variantKey, newState)
}

// GetPriceHistory returns price history for a specific item.
func (s *service) GetPriceHistory(goodID int, variantKey string) ([]model.GoodsPriceHistory, error) {
	return s.ormIntf.QueryHistory(goodID, variantKey)
}

// GetConfig loads the analytics config from the user_config table.
func (s *service) GetConfig() (*Config, error) {
	var row struct {
		Value string
	}
	if err := s.db.Table("user_config").Where("key = ?", "analytics_config").First(&row).Error; err != nil {
		s.config = DefaultConfig()
		return &s.config, nil
	}
	var cfg Config
	if err := json.Unmarshal([]byte(row.Value), &cfg); err != nil {
		s.config = DefaultConfig()
		return &s.config, nil
	}
	s.config = cfg
	return &s.config, nil
}

// SaveConfig persists the analytics config to the user_config table.
func (s *service) SaveConfig(cfg Config) error {
	for _, plat := range platformKeys {
		if _, ok := cfg.PlatformFees[plat]; !ok {
			cfg.PlatformFees[plat] = 0.01
		}
	}
	s.config = cfg

	data, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("analytics: marshal config: %w", err)
	}

	sql := `INSERT INTO user_config (key, value) VALUES ('analytics_config', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`
	return s.db.Exec(sql, string(data)).Error
}
