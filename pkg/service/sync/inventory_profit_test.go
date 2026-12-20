package sync

import (
	"context"
	"errors"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
)

type stubProfitReader struct{ err error }

func (r stubProfitReader) GetInventoryProfits(context.Context) (model.InventoryProfitSnapshot, []model.InventoryProfit, error) {
	return model.InventoryProfitSnapshot{}, []model.InventoryProfit{{ItemKey: "one", Quantity: 1}}, r.err
}

func TestSyncInventoryProfitsKeepsLastSuccess(t *testing.T) {
	db, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatal(err)
	}
	e := Engine{orm: db}
	if err := e.syncInventoryProfits(context.Background(), 7, stubProfitReader{}); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("incomplete page")
	if err := e.syncInventoryProfits(context.Background(), 7, stubProfitReader{failure}); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	report, err := db.GetInventoryProfits(7)
	if err != nil || len(report.Items) != 1 || len(report.History) != 1 || report.History[0].SyncedAt == 0 || report.History[0].Day == "" {
		t.Fatal(report, err)
	}
}
