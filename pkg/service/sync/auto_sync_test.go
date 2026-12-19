package sync

import (
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

func TestAutoSyncSkipsIneligibleAccounts(t *testing.T) {
	db, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatal(err)
	}
	engine := &Engine{orm: db}
	for _, acc := range []model.Account{
		{Name: "disabled", Platform: platform.PlatformBuff},
		{Name: "expired", Platform: platform.PlatformBuff, AutoSync: true, Status: orm.AccountStatusExpired},
		{Name: "prices", Platform: platform.PlatformCsqaq, AutoSync: true},
	} {
		if err := db.CreateAccount(&acc); err != nil {
			t.Fatal(err)
		}
		if result, err := engine.autoSyncAccount(t.Context(), acc.ID); err != nil || result != nil {
			t.Fatalf("%s should be skipped: %v", acc.Name, err)
		}
	}
}

func TestSyncSkipsBusyAccount(t *testing.T) {
	engine := &Engine{}
	engine.syncing.Store(uint(1), struct{}{})
	if _, err := engine.autoSyncAccount(t.Context(), 1); err == nil {
		t.Fatal("auto sync should reject concurrent run")
	}
	if _, err := engine.SyncAccount(1); err == nil {
		t.Fatal("manual sync should reject concurrent run")
	}
}
