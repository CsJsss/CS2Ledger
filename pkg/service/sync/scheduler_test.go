package sync

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/utils/configfx"
)

func scheduledAccounts() ([]model.Account, error) {
	accounts := []model.Account{
		{Status: orm.AccountStatusActive},
		{AutoSync: true, Status: orm.AccountStatusActive, Platform: platform.PlatformBuff},
		{AutoSync: true, Status: orm.AccountStatusExpired},
		{AutoSync: true, Status: orm.AccountStatusActive, Platform: platform.PlatformCsqaq},
	}
	for i := range accounts {
		accounts[i].ID = uint(i + 1)
	}
	return accounts, nil
}

func TestSchedulerIntervalChangeAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var calls, events []uint
		s := &Scheduler{list: scheduledAccounts, run: func(_ context.Context, id uint) (*SyncResult, error) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, id)
			return &SyncResult{}, nil
		}}
		s.SetInterval(configfx.DefaultAutoSyncMinutes)
		s.Start(t.Context(), func(id uint) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, id)
		})
		defer s.Stop()
		s.Start(t.Context(), nil)
		check := func(after time.Duration, want ...uint) {
			t.Helper()
			time.Sleep(after)
			synctest.Wait()
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(calls, want) || !slices.Equal(events, want) {
				t.Fatalf("calls %v, events %v, want %v", calls, events, want)
			}
		}
		check(29 * time.Minute)
		s.SetInterval(5)
		check(4 * time.Minute)
		s.SetInterval(5)
		check(time.Minute, 2)
		check(5*time.Minute, 2, 2)
		s.Stop()
		check(6*time.Minute, 2, 2)
	})
}

func TestSchedulerStopCancelsActiveSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		s := &Scheduler{list: scheduledAccounts, run: func(ctx context.Context, _ uint) (*SyncResult, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}}
		s.SetInterval(1)
		s.Start(t.Context(), func(uint) { t.Error("received event after cancellation") })
		<-started
		s.Stop()
	})
}
