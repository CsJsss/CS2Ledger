package configfx

import (
	"os"

	"go.uber.org/fx"
	"gopkg.in/yaml.v3"
)

const DefaultAutoSyncMinutes = 30

type Config struct {
	AutoSyncIntervalMin int       `yaml:"auto_sync_interval_min"`
	Log                 LogConfig `yaml:"log"`
	DB                  DBConfig  `yaml:"db"`
	PriceSource         string    `yaml:"price_source"`
	PriceCacheTTL       int       `yaml:"price_cache_ttl_min"`
}

type LogConfig struct {
	Level string `yaml:"level"`
	Path  string `yaml:"path"`
}

type DBConfig struct {
	DSN         string `yaml:"dsn"`
	WALMode     bool   `yaml:"wal_mode"`
	BusyTimeout int    `yaml:"busy_timeout"`
}

func DefaultConfig() Config {
	return Config{
		AutoSyncIntervalMin: DefaultAutoSyncMinutes,
		Log:                 LogConfig{Level: "info"},
		DB: DBConfig{
			DSN:         "file:data.db",
			WALMode:     true,
			BusyTimeout: 5000,
		},
		PriceSource:   "buff",
		PriceCacheTTL: 30,
	}
}

func loadConfig(path string) (Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return Config{}, err
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.AutoSyncIntervalMin < 1 || cfg.AutoSyncIntervalMin > 1440 {
		cfg.AutoSyncIntervalMin = DefaultAutoSyncMinutes
	}
	return cfg, nil
}

func ProvideConfig() (Config, error) {
	return loadConfig("config.yaml")
}

func (c *Config) UpdateSettings(source string, ttl, interval int) error {
	next := *c
	next.PriceSource = source
	next.PriceCacheTTL = ttl
	next.AutoSyncIntervalMin = interval

	data, err := yaml.Marshal(next)
	if err != nil {
		return err
	}
	if err := os.WriteFile("config.yaml", data, 0644); err != nil {
		return err
	}
	*c = next
	return nil
}

var Module = fx.Module("configfx",
	fx.Provide(ProvideConfig),
)
