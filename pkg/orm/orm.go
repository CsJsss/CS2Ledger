package orm

import (
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

type MigrationFS interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
}

type ormImpl struct {
	db *gorm.DB
}

type GormDB = gorm.DB

func NewORM(sqlDB *sql.DB, migrations MigrationFS) (ORMInterface, *GormDB, error) {
	gormDB, err := gorm.Open(sqlite.Dialector{Conn: sqlDB}, &gorm.Config{
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("orm: gorm open: %w", err)
	}

	if err := runMigrations(gormDB, migrations); err != nil {
		return nil, nil, fmt.Errorf("orm: migrate: %w", err)
	}

	return &ormImpl{db: gormDB}, gormDB, nil
}

func NewTestORM() (ORMInterface, *GormDB, error) {
	sqlDB, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return nil, nil, fmt.Errorf("orm test: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)

	gormDB, err := gorm.Open(sqlite.Dialector{Conn: sqlDB}, &gorm.Config{
		SkipDefaultTransaction: true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("orm: gorm open: %w", err)
	}

	if err := gormDB.AutoMigrate(
		&model.Account{},
		&model.TradeRecord{},
		&model.InventoryItem{},
		&model.InventoryProfit{}, &model.InventoryProfitSnapshot{},
		&model.RentalRecord{},
		&model.PnlDaily{},
		&model.BillRecord{},
		&model.GoodsPrice{},
		&model.GoodsPriceHistory{},
		&model.LeasePolicy{},
		&model.LeaseTarget{},
		&model.LeaseAction{},
		&model.LeaseTrendPoint{},
		&model.LeaseReferencePrice{},
	); err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("orm: automigrate: %w", err)
	}

	// AutoMigrate can't create composite unique indexes spanning parent and embedded struct fields.
	// These indexes are defined in migrations/001_initial.sql for the production path.
	if err := gormDB.Exec(
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_inventory_asset ON inventory(account_id, asset_id)",
	).Error; err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("orm: create index: %w", err)
	}

	if err := gormDB.Exec(
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_bill_unique ON bill_records(account_id, platform, type_id, type_name, this_money, order_no, add_time)",
	).Error; err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("orm: create bill index: %w", err)
	}

	if err := gormDB.Exec("CREATE TABLE market_prices (market_hash_name TEXT UNIQUE, youpin_price REAL, updated_at INTEGER NOT NULL)").Error; err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	// Lease indexes mirror migrations/006_lease_auto.sql (partial unique
	// indexes are not supported by AutoMigrate).
	leaseIndexes := []string{
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_lease_actions_asset ON lease_actions(account_id,asset_id) WHERE asset_id <> '' AND status IN ('pending','sending','accepted','unknown')",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_lease_policies_scope ON lease_policies(account_id, scope_type, scope_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_lease_targets_key ON lease_targets(account_id, kind, external_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_lease_actions_action ON lease_actions(action_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_lease_actions_pending ON lease_actions(account_id, resource_key) WHERE status IN ('pending','sending','accepted','unknown')",
	}
	for _, stmt := range leaseIndexes {
		if err := gormDB.Exec(stmt).Error; err != nil {
			_ = sqlDB.Close()
			return nil, nil, fmt.Errorf("orm: create lease index: %w", err)
		}
	}

	return &ormImpl{db: gormDB}, gormDB, nil
}

func runMigrations(db *gorm.DB, migrations MigrationFS) error {
	var currentVersion int
	if db.Migrator().HasTable("schema_version") {
		row := db.Raw("SELECT COALESCE(MAX(version), 0) FROM schema_version").Row()
		if err := row.Scan(&currentVersion); err != nil {
			return err
		}
	}

	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, f := range files {
		var version int
		if _, err := fmt.Sscanf(f, "%d_", &version); err != nil {
			continue
		}
		if version <= currentVersion {
			continue
		}

		content, err := migrations.ReadFile("migrations/" + f)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", f, err)
		}

		if err := db.Transaction(func(tx *gorm.DB) error {
			for _, stmt := range strings.Split(string(content), ";") {
				stmt = strings.TrimSpace(stmt)
				if stmt == "" || strings.HasPrefix(stmt, "--") {
					continue
				}
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("%s: %w", f, err)
				}
			}
			return tx.Exec(
				"INSERT INTO schema_version (version, applied_at) VALUES (?, unixepoch())",
				version,
			).Error
		}); err != nil {
			return err
		}
	}

	return nil
}
