package sync

import (
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

func TestPersistBillsIsIdempotent(t *testing.T) {
	db, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatal(err)
	}
	acc := &model.Account{Name: "bill-account", Platform: platform.PlatformYoupin}
	if err := db.CreateAccount(acc); err != nil {
		t.Fatal(err)
	}
	e := &Engine{orm: db, log: logfx.NewNop()}
	bills := []platform.BillRecord{
		{TypeID: model.BillTypeRentalIncome, TypeName: "收取租金", ThisMoney: 2112, OrderNo: "600000005778171877", AddTime: 1000},
		{TypeID: model.BillTypeRentalFee, TypeName: "租赁服务费", ThisMoney: -422, OrderNo: "600000005778171877", AddTime: 1000},
	}
	for range 7 {
		e.persistBills(acc.ID, acc.Platform, bills)
	}

	records, err := db.ListBillsByAccount(acc.ID, 50, 0, orm.BillFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 unique bills after repeated syncs, got %d: %+v", len(records), records)
	}
}
