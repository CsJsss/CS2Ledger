package leaseauto

import (
	"context"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// Clock is the injectable time source for the scheduler.
type Clock interface {
	Now() time.Time
	After(time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Scheduler runs per-account lease state refresh and expiring-order
// rechecks. Manual and scheduled runs share the service's per-account
// queue. Sleep recovery does not chase old rounds: deadlines are held in
// memory and a past deadline simply fires once on wake.
type Scheduler struct {
	log              *logfx.Logger
	orm              orm.ORMInterface
	svc              LeaseInterface
	clock            Clock
	fullInterval     time.Duration
	expiringInterval time.Duration
	jitter           time.Duration

	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	started   atomic.Bool
	onPreview func(*LeasePreview)
}

// NewScheduler builds a scheduler with explicit timing parameters.
func NewScheduler(log *logfx.Logger, o orm.ORMInterface, svc LeaseInterface,
	clock Clock, fullInterval, expiringInterval, jitter time.Duration) *Scheduler {
	return &Scheduler{
		log: log, orm: o, svc: svc, clock: clock,
		fullInterval: fullInterval, expiringInterval: expiringInterval, jitter: jitter,
	}
}

// NewDefaultScheduler wires production timing: 30-minute full checks,
// 5-minute expiring rechecks, 30-second jitter.
func NewDefaultScheduler(log *logfx.Logger, o orm.ORMInterface, svc LeaseInterface) *Scheduler {
	return NewScheduler(log, o, svc, realClock{}, 30*time.Minute, 5*time.Minute, 30*time.Second)
}

// Start begins the background loop. It is idempotent.
func (s *Scheduler) Start(ctx context.Context, onPreview func(*LeasePreview)) {
	if !s.started.CompareAndSwap(false, true) {
		return
	}
	s.onPreview = onPreview
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.wg.Add(1)
	go s.loop()
}

// Stop cancels the loop and waits for it to exit.
func (s *Scheduler) Stop() {
	if s.started.CompareAndSwap(true, false) {
		s.cancel()
		s.wg.Wait()
	}
}

func (s *Scheduler) enabledPolicies() []model.LeasePolicy {
	policies, err := s.orm.ListEnabledLeaseAccountPolicies()
	if err != nil && s.log != nil {
		s.log.Warn("lease scheduler: list enabled policies failed", "err", err)
	}
	return policies
}

func (s *Scheduler) jittered() time.Duration {
	if s.jitter <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(int64(s.jitter)))
}

func (s *Scheduler) loop() {
	defer s.wg.Done()

	// deadlines per account: next full refresh time
	s.reconcileOutstanding()
	deadlines := map[uint]time.Time{}
	revisions := map[uint]int64{}
	now := s.clock.Now()
	for _, p := range s.enabledPolicies() {
		// 重启只按当前状态补查一次
		s.runRefresh(p.AccountID)
		revisions[p.AccountID] = p.Revision
		cycle := time.Duration(p.CycleMinutes) * time.Minute
		if cycle <= 0 {
			cycle = s.fullInterval
		}
		deadlines[p.AccountID] = now.Add(cycle + s.jittered())
	}
	nextRecovery := now.Add(time.Minute)
	nextExpiring := now.Add(s.expiringInterval)

	for {
		if s.ctx.Err() != nil {
			return
		}
		now = s.clock.Now()

		// reconcile policy changes: drop removed accounts, add new ones
		active := map[uint]bool{}
		for _, p := range s.enabledPolicies() {
			active[p.AccountID] = true
			if _, ok := deadlines[p.AccountID]; !ok || revisions[p.AccountID] != p.Revision {
				revisions[p.AccountID] = p.Revision
				if p.Mode == model.LeaseModeSimulation {
					// 保存时由界面立即模拟，调度器从下一个周期开始。
					deadlines[p.AccountID] = now.Add(time.Duration(p.CycleMinutes)*time.Minute + s.jittered())
				} else if !ok {
					deadlines[p.AccountID] = now
				}
			}
		}
		for id := range deadlines {
			if !active[id] {
				delete(deadlines, id)
			}
		}

		// compute the next wake time
		nextFull := time.Time{}
		for _, d := range deadlines {
			if nextFull.IsZero() || d.Before(nextFull) {
				nextFull = d
			}
		}
		nextEvent := nextFull
		if nextEvent.IsZero() || nextExpiring.Before(nextEvent) {
			nextEvent = nextExpiring
		}
		if nextEvent.IsZero() {
			nextEvent = now.Add(s.fullInterval)
		}

		if nextRecovery.Before(nextEvent) {
			nextEvent = nextRecovery
		}
		select {
		case <-s.clock.After(nextEvent.Sub(now)):
		case <-s.ctx.Done():
			return
		}
		now = s.clock.Now()

		if !now.Before(nextRecovery) {
			s.reconcileOutstanding()
			nextRecovery = now.Add(time.Minute)
		}
		// recompute due full runs after the wake (sleep recovery does not
		// chase old rounds: a past deadline fires once here)
		var due []uint
		for id, d := range deadlines {
			if !now.Before(d) {
				due = append(due, id)
			}
		}

		// run due fulls
		freshPolicies := s.enabledPolicies()
		cycleByAccount := map[uint]time.Duration{}
		for _, p := range freshPolicies {
			cycle := time.Duration(p.CycleMinutes) * time.Minute
			if cycle <= 0 {
				cycle = s.fullInterval
			}
			cycleByAccount[p.AccountID] = cycle
			if p.Mode == model.LeaseModeSimulation && revisions[p.AccountID] != p.Revision {
				deadlines[p.AccountID] = now.Add(cycle + s.jittered())
				revisions[p.AccountID] = p.Revision
			}
		}
		ranFull := map[uint]bool{}
		for _, id := range due {
			if deadlines[id].After(now) {
				continue
			}
			if _, ok := cycleByAccount[id]; !ok {
				delete(deadlines, id)
				continue
			}
			s.runRefresh(id)
			deadlines[id] = now.Add(cycleByAccount[id] + s.jittered())
			ranFull[id] = true
		}

		// Expiring recheck: skip accounts that just
		// ran a full refresh
		if !now.Before(nextExpiring) {
			nextExpiring = now.Add(s.expiringInterval)
			for id := range cycleByAccount {
				if ranFull[id] {
					continue
				}
				if s.hasExpiringOrders(id) {
					s.runRecheck(id)
				}
			}
		}
	}
}

func (s *Scheduler) hasExpiringOrders(accountID uint) bool {
	targets, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		if s.log != nil {
			s.log.Warn("lease scheduler: find targets failed", "account_id", accountID, "err", err)
		}
		return false
	}
	nowMs := s.clock.Now().UnixMilli()
	for _, t := range targets {
		if t.Kind != "order" || t.PausedReason == "gone" {
			continue
		}
		if t.ExpiresAt > nowMs && t.ExpiresAt-nowMs <= model.LeaseExpiringWindowMs {
			return true
		}
	}
	return false
}

func (s *Scheduler) runRefresh(accountID uint) {
	managed := false
	simulation := false
	policies, err := s.orm.FindLeasePoliciesByAccount(accountID)
	if err == nil {
		if p := accountPolicyOf(policies); p != nil && p.Enabled {
			simulation = p.Mode == model.LeaseModeSimulation
			managed = p.Mode == model.LeaseModeManaged
		}
	}
	var preview *LeasePreview
	var runErr error
	if simulation {
		preview, runErr = s.svc.SimulateLeaseOnce(s.ctx, accountID)
	} else if managed {
		preview, runErr = s.svc.RunLeaseOnce(s.ctx, accountID)
	} else {
		preview, runErr = s.svc.RefreshLeaseState(s.ctx, accountID)
	}
	if runErr == nil && preview != nil && s.onPreview != nil {
		s.onPreview(preview)
	}
	if runErr != nil && s.log != nil {
		s.log.Warn("lease scheduler: run failed", "account_id", accountID, "err", runErr)
	}
}

func (s *Scheduler) reconcileOutstanding() {
	ids, err := s.orm.PendingLeaseAccounts()
	if err != nil {
		if s.log != nil {
			s.log.Warn("lease: pending accounts", "err", err)
		}
		return
	}
	for _, id := range ids {
		s.runReconcile(id)
	}
}

func (s *Scheduler) runReconcile(accountID uint) {
	if err := s.svc.ReconcilePending(s.ctx, accountID); err != nil && s.log != nil {
		s.log.Warn("lease scheduler: reconcile failed", "account_id", accountID, "err", err)
	}
}

func (s *Scheduler) runRecheck(accountID uint) {
	if err := s.svc.RecheckOrders(s.ctx, accountID); err != nil && s.log != nil {
		s.log.Warn("lease scheduler: recheck failed", "account_id", accountID, "err", err)
	}
}
