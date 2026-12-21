package orm

import (
	"database/sql"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

func TestCreateBillIsIdempotent(t *testing.T) {
	o, cleanup := setupTestDB(t)
	defer cleanup()

	for range 3 {
		for _, rec := range []model.BillRecord{
			{AccountID: 1, Platform: "youpin", TypeID: model.BillTypeRentalIncome, TypeName: "收取租金", ThisMoney: 2112, OrderNo: "600000005778171877", AddTime: 1000},
			{AccountID: 1, Platform: "youpin", TypeID: model.BillTypeRentalFee, TypeName: "租赁服务费", ThisMoney: -422, OrderNo: "600000005778171877", AddTime: 1000},
		} {
			if err := o.CreateBill(&rec); err != nil {
				t.Fatalf("create bill: %v", err)
			}
		}
	}

	bills, err := o.ListBillsByAccount(1, 50, 0, BillFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(bills) != 2 {
		t.Fatalf("expected 2 unique bills, got %d: %+v", len(bills), bills)
	}
}

func TestBillDedupeMigration(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	files := repoFSForTest(t)
	if _, _, err := NewORM(db, migrationsBefore{files, "013_"}); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO bill_records(account_id,platform,type_id,type_name,this_money,order_no,add_time,created_at,updated_at)
		VALUES(1,'youpin',?,?,?,'600000005778171877',1000,datetime('now'),datetime('now'))`
	for range 7 {
		if _, err := db.Exec(insert, model.BillTypeRentalIncome, "收取租金", 2112); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(insert, model.BillTypeRentalFee, "租赁服务费", -422); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO bill_records(account_id,platform,type_id,type_name,this_money,order_no,add_time,created_at,updated_at)
		VALUES(1,'youpin',3,'收取租金',2112,'other-order',1000,datetime('now'),datetime('now'))`); err != nil {
		t.Fatal(err)
	}

	o, _, err := NewORM(db, files)
	if err != nil {
		t.Fatal(err)
	}
	bills, err := o.ListBillsByAccount(1, 50, 0, BillFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(bills) != 3 {
		t.Fatalf("expected 3 unique bills after migration, got %d: %+v", len(bills), bills)
	}
}
