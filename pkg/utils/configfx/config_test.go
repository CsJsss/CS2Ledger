package configfx

import (
	"os"
	"testing"
)

func TestAutoSyncInterval(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, data := range []string{"price_source: buff", "auto_sync_interval_min: -1", "auto_sync_interval_min: 1441"} {
		if err := os.WriteFile("config.yaml", []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := ProvideConfig()
		if err != nil || cfg.AutoSyncIntervalMin != 30 {
			t.Fatalf("default interval = %d, err = %v", cfg.AutoSyncIntervalMin, err)
		}
	}
	cfg := DefaultConfig()
	if err := cfg.UpdateSettings("steam", 15, 45); err != nil {
		t.Fatal(err)
	}
	saved, err := ProvideConfig()
	if err != nil || saved.AutoSyncIntervalMin != 45 || saved.PriceCacheTTL != 15 || saved.PriceSource != "steam" {
		t.Fatalf("settings round trip failed: %v", err)
	}
}
