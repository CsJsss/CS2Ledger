package analytics

import (
	"context"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
)

// Config holds user-configurable settings.
type Config struct {
	NameRegexList []string           `json:"nameRegexList"`
	PlatformFees  map[string]float64 `json:"platformFees"`
}

// AnalyticsInterface defines the public API for the analytics service.
type AnalyticsInterface interface {
	Refresh(ctx context.Context) error
	Query(filter orm.GoodsPriceFilter) (*orm.GoodsPriceQueryResult, error)
	ToggleStar(goodID int, variantKey string) error
	GetPriceHistory(goodID int, variantKey string) ([]model.GoodsPriceHistory, error)
	GetConfig() (*Config, error)
	SaveConfig(cfg Config) error
}

// DefaultConfig returns the default analytics configuration.
func DefaultConfig() Config {
	return Config{
		NameRegexList: []string{
			"*爪子刀*", "*M9*", "*蝴蝶刀*", "*折叠刀*",
			"*AK-47*", "*M4A4*", "*M4A1*", "*AWP*",
			"*手套*", "*运动手套*", "*驾驶手套*",
		},
		PlatformFees: map[string]float64{
			"buff": 0.015,
			"yyyp": 0.01,
			"c5":   0.01,
			"igxe": 0.01,
			"eco":  0.01,
		},
	}
}
