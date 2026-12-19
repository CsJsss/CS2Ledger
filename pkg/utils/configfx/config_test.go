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

func TestLogConfigDefaultsAndValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg := DefaultConfig()
	if cfg.Log.Path != DefaultLogPath || cfg.Log.MaxSizeMB != DefaultLogMaxSizeMB ||
		cfg.Log.MaxBackups != DefaultLogMaxBackups || cfg.Log.MaxAgeDays != DefaultLogMaxAgeDays || !cfg.Log.Compress {
		t.Fatalf("unexpected log defaults: %+v", cfg.Log)
	}

	if err := os.WriteFile("config.yaml", []byte("log:\n  level: debug\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ProvideConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.Log.Level != "debug" || got.Log.Path != DefaultLogPath ||
		got.Log.MaxSizeMB != DefaultLogMaxSizeMB || got.Log.MaxBackups != DefaultLogMaxBackups ||
		got.Log.MaxAgeDays != DefaultLogMaxAgeDays || !got.Log.Compress {
		t.Fatalf("missing log fields must keep defaults: %+v", got.Log)
	}

	if err := os.WriteFile("config.yaml", []byte("log:\n  path: \"\"\n  max_size_mb: 0\n  max_backups: -1\n  max_age_days: 0\n  compress: false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = ProvideConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.Log.Path != "" || got.Log.Compress ||
		got.Log.MaxSizeMB != DefaultLogMaxSizeMB || got.Log.MaxBackups != DefaultLogMaxBackups ||
		got.Log.MaxAgeDays != DefaultLogMaxAgeDays {
		t.Fatalf("explicit overrides/invalid rotation values not applied: %+v", got.Log)
	}
}
