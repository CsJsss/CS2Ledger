package orm

import (
	"database/sql"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

func TestInventoryProfitSnapshots(t *testing.T) {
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
	o, _, err := NewORM(db, repoFSForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	s := model.InventoryProfitSnapshot{AccountID: 1, Day: "2026-01-01", SyncedAt: 1}
	save := func(key string) {
		t.Helper()
		if err := o.SaveInventoryProfits(s, []model.InventoryProfit{{ItemKey: key, Quantity: 1, ChangeBP: ptr(int64(-143))}}); err != nil {
			t.Fatal(err)
		}
	}
	save("a")
	s.SyncedAt = 2
	save("b")
	s.Day = "2026-01-02"
	save("c")
	s.AccountID = 2
	save("d")
	s.AccountID = 1
	s.SyncedAt = 3
	if err := o.SaveInventoryProfits(s, []model.InventoryProfit{{ItemKey: "e"}, {ItemKey: "e"}}); err == nil {
		t.Fatal("expected duplicate key error")
	}
	report, err := o.GetInventoryProfits(1)
	if err != nil || len(report.History) != 2 || report.History[0].SyncedAt != 2 || report.History[1].SyncedAt != 2 || len(report.Items) != 1 || report.Items[0].ItemKey != "c" || *report.Items[0].ChangeBP != -143 {
		t.Fatal(report, err)
	}
	if err := o.SaveInventoryProfits(s, nil); err != nil {
		t.Fatal(err)
	}
	report, err = o.GetInventoryProfits(1)
	if err != nil || len(report.Items) != 0 || len(report.History) != 2 {
		t.Fatal(report, err)
	}
}
