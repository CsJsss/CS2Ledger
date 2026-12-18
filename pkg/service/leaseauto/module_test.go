package leaseauto

import (
	"database/sql"
	"io/fs"
	"testing"

	"go.uber.org/fx"

	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/factory"
	"github.com/CsJsss/CS2Ledger/pkg/utils/configfx"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// emptyMigrationsFS satisfies orm.MigrationFS with no migrations.
type emptyMigrationsFS struct{}

func (emptyMigrationsFS) ReadFile(string) ([]byte, error)       { return nil, nil }
func (emptyMigrationsFS) ReadDir(string) ([]fs.DirEntry, error) { return nil, nil }

// TestModuleFX validates the complete leaseauto dependency graph the way
// main.go wires it: logfx, orm, factory and leaseauto modules together.
func TestModuleFX(t *testing.T) {
	app := fx.New(
		logfx.Module,
		orm.Module,
		factory.Module,
		platform.Module,
		fx.Provide(func() *sql.DB {
			db, err := sql.Open("sqlite3", ":memory:")
			if err != nil {
				t.Fatalf("sql open: %v", err)
			}
			db.SetMaxOpenConns(1)
			return db
		}),
		fx.Provide(func() orm.MigrationFS { return emptyMigrationsFS{} }),
		fx.Provide(func() configfx.Config { return configfx.Config{} }),
		Module,
		fx.Invoke(func(*Scheduler, LeaseInterface) {}),
	)
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("fx start: %v", err)
	}
	defer func() { _ = app.Stop(t.Context()) }()
}
