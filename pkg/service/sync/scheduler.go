package sync

import (
	"context"
	"sync"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/service/account"
	"github.com/CsJsss/CS2Ledger/pkg/utils/configfx"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// Scheduler runs one account at a time and waits a full interval between rounds.
type Scheduler struct {
	log  *logfx.Logger
	list func() ([]model.Account, error)
	run  func(context.Context, uint) (*SyncResult, error)

	mu       sync.Mutex
	interval time.Duration
	timer    *time.Timer
	cancel   context.CancelFunc
	done     chan struct{}
}

func NewScheduler(log *logfx.Logger, accounts account.AccountInterface, engine *Engine, cfg configfx.Config) *Scheduler {
	s := &Scheduler{log: log, list: accounts.List, run: engine.autoSyncAccount}
	s.SetInterval(cfg.AutoSyncIntervalMin)
	return s
}

func (s *Scheduler) SetInterval(minutes int) {
	if minutes < 1 || minutes > 1440 {
		minutes = configfx.DefaultAutoSyncMinutes
	}
	interval := time.Duration(minutes) * time.Minute
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interval == interval {
		return
	}
	s.interval = interval
	if s.timer != nil {
		s.timer.Reset(interval)
	}
}

func (s *Scheduler) Start(parent context.Context, notify func(uint)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.done = make(chan struct{})
	s.timer = time.NewTimer(s.interval)
	go s.loop(ctx, notify)
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	if s.cancel == nil {
		s.mu.Unlock()
		return
	}
	s.cancel()
	done := s.done
	s.mu.Unlock()
	<-done
}

func (s *Scheduler) loop(ctx context.Context, notify func(uint)) {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.timer.Stop()
		s.timer = nil
		s.cancel = nil
		close(s.done)
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.timer.C:
			s.syncEnabledAccounts(ctx, notify)
			s.mu.Lock()
			s.timer.Reset(s.interval)
			s.mu.Unlock()
		}
	}
}

func eligibleForAutoSync(acc *model.Account) bool {
	return acc.AutoSync && acc.Status == orm.AccountStatusActive && acc.Platform != platform.PlatformCsqaq
}

func (s *Scheduler) syncEnabledAccounts(ctx context.Context, notify func(uint)) {
	accounts, err := s.list()
	if err != nil {
		s.log.Warn("list accounts for auto sync failed", "err", err)
		return
	}
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !eligibleForAutoSync(&acc) {
			continue
		}
		result, err := s.run(ctx, acc.ID)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Warn("auto sync failed", "account_id", acc.ID, "err", err)
		} else if result == nil {
			continue
		}
		if notify != nil {
			notify(acc.ID)
		}
	}
}
