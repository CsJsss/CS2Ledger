package main

import (
	"context"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func runAutoSync(ctx context.Context, settings func() *UserSettings, changed <-chan struct{}, run func(context.Context)) {
	for {
		timer := time.NewTimer(time.Duration(settings().AutoSyncIntervalMin) * time.Minute)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-changed:
			timer.Stop()
		case <-timer.C:
			run(ctx)
		}
	}
}

func (a *App) syncEnabledAccounts(ctx context.Context) {
	accounts, err := a.GetAccounts()
	if err != nil {
		a.log.Warn("list accounts for auto sync failed", "err", err)
		return
	}
	for _, account := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !account.AutoSync {
			continue
		}
		result, err := a.syncEngine.AutoSyncAccount(account.ID)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			a.log.Warn("auto sync failed", "account_id", account.ID, "err", err)
		} else if result == nil {
			continue
		}
		runtime.EventsEmit(a.ctx, "account-auto-sync", account.ID)
	}
}
