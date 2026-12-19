package orm

import (
	"database/sql"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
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
	files := repoFSForTest(t)
	_, _, err = NewORM(db, migrationsBefore{files, "007_"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO accounts(name,platform,cookie,created_at,updated_at) VALUES('old','buff','secret',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)"); err != nil {
		t.Fatal(err)
	}
	accounts, _, err := NewORM(db, files)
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
