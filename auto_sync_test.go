package main

import (
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
)

func TestAutoSyncMigrationAndToggle(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	db.SetMaxOpenConns(1)
	before := fstest.MapFS{}
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() >= "007_" {
			continue
		}
		name := "migrations/" + entry.Name()
		data, err := migrationsFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: data}
	}
	_, _, err = orm.NewORM(db, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO accounts(name,platform,cookie,created_at,updated_at) VALUES('old','buff','secret',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)"); err != nil {
		t.Fatal(err)
	}
	accounts, _, err := orm.NewORM(db, migrationsFS)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.CreateAccount(&model.Account{Name: "new", Platform: "buff", Cookie: "secret"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint{1, 2} {
		for i, enabled := range []bool{false, true, false} {
			if i > 0 {
				if err := accounts.SetAccountAutoSync(id, enabled); err != nil {
					t.Fatal(err)
				}
			}
			acc, err := accounts.FindAccountByID(id)
			if err != nil {
				t.Fatal(err)
			}
			if acc.AutoSync != enabled || acc.Cookie != "secret" {
				t.Fatalf("unexpected toggle or credential change for account %d", id)
			}
		}
	}
}
