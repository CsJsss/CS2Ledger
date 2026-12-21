package leaseauto

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// fakeClock is a manually advanced clock.
type fakeClock struct {
	mu      sync.Mutex
	t       time.Time
	waiters []waiter
}

type waiter struct {
	deadline time.Time
	ch       chan time.Time
}

func newFakeClock(start time.Time) *fakeClock { return &fakeClock{t: start} }

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) After(d time.Duration) <-chan time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	f.waiters = append(f.waiters, waiter{deadline: f.t.Add(d), ch: ch})
	return ch
}

// waitWaiters blocks until at least n waiters are registered on the clock,
// so tests advance only after the scheduler is actually waiting.
func (f *fakeClock) waitWaiters(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		f.mu.Lock()
		cnt := len(f.waiters)
		f.mu.Unlock()
		if cnt >= 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("clock waiters never registered (have %d)", cnt)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
	var remaining []waiter
	for _, w := range f.waiters {
		if !f.t.Before(w.deadline) {
			w.ch <- f.t
			close(w.ch)
		} else {
			remaining = append(remaining, w)
		}
	}
	f.waiters = remaining
}

// mockSvc counts scheduler-triggered calls.
type mockSvc struct {
	simulateCh     chan struct{}
	mu             sync.Mutex
	refreshCalls   int
	recheckCalls   int
	runOnceCalls   int
	reconcileCalls int
	refreshCh      chan struct{}
	recheckCh      chan struct{}
	runOnceCh      chan struct{}
	reconcileCh    chan struct{}
	blockRefresh   bool
	blockRefreshCh chan struct{}
}

func newMockSvc() *mockSvc {
	return &mockSvc{simulateCh: make(chan struct{}, 64),
		refreshCh: make(chan struct{}, 64), recheckCh: make(chan struct{}, 64),
		runOnceCh: make(chan struct{}, 64), reconcileCh: make(chan struct{}, 64),
	}
}

func (m *mockSvc) PreviewLeasePlan(ctx context.Context, accountID uint) (*LeasePreview, error) {
	return nil, nil
}

func (m *mockSvc) SimulateLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error) {
	m.simulateCh <- struct{}{}
	return &LeasePreview{AccountID: accountID, CollectedAt: nowMs}, nil
}
func (m *mockSvc) RunLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error) {
	m.mu.Lock()
	m.runOnceCalls++
	m.mu.Unlock()
	m.runOnceCh <- struct{}{}
	return &LeasePreview{AccountID: accountID, CollectedAt: nowMs}, nil
}

func (m *mockSvc) SetLeasePaused(accountID uint, resourceKey, reason string, paused bool) error {
	return nil
}

func (m *mockSvc) ReconcilePending(ctx context.Context, accountID uint) error {
	m.mu.Lock()
	m.reconcileCalls++
	m.mu.Unlock()
	m.reconcileCh <- struct{}{}
	return nil
}

func (m *mockSvc) RefreshLeaseState(ctx context.Context, accountID uint) (*LeasePreview, error) {
	m.mu.Lock()
	if m.blockRefresh {
		m.mu.Unlock()
		<-m.blockRefreshCh
		return &LeasePreview{AccountID: accountID, CollectedAt: nowMs}, nil
	}
	m.refreshCalls++
	m.mu.Unlock()
	m.refreshCh <- struct{}{}
	return &LeasePreview{AccountID: accountID, CollectedAt: nowMs}, nil
}

func (m *mockSvc) GetLeaseIncome(accountID uint, fromMs, toMs int64) (*LeaseIncome, error) {
	return nil, nil
}

func (m *mockSvc) GetLeaseActiveAnalysis(ctx context.Context, accountID uint) (*LeaseActiveAnalysis, error) {
	return nil, nil
}

func (m *mockSvc) ListLeasePolicies(accountID uint) ([]model.LeasePolicy, error) {
	return nil, nil
}

func (m *mockSvc) RecheckOrders(ctx context.Context, accountID uint) error {
	m.mu.Lock()
	m.recheckCalls++
	m.mu.Unlock()
	m.recheckCh <- struct{}{}
	return nil
}

func (m *mockSvc) SaveLeasePolicy(p model.LeasePolicy) error { return nil }

func (m *mockSvc) SaveLeaseSettings(p model.LeasePolicy, categories, items, excludes []string, templates []model.LeasePolicy) error {
	return nil
}

func (m *mockSvc) ListLeaseActions(accountID uint, limit int) ([]model.LeaseAction, error) {
	return nil, nil
}

func (m *mockSvc) ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error) {
	return nil, nil
}

func (m *mockSvc) UrgeLeaseDelivery(ctx context.Context, accountID uint, orderID string) error {
	return nil
}

func (m *mockSvc) counts() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.refreshCalls, m.recheckCalls
}

func waitFor(t *testing.T, ch chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

type schedEnv struct {
	t     *testing.T
	orm   orm.ORMInterface
	svc   *mockSvc
	clock *fakeClock
	sched *Scheduler
}

func newSchedEnv(t *testing.T, fullInterval time.Duration) *schedEnv {
	t.Helper()
	o, _, err := orm.NewTestORM()
	if err != nil {
		t.Fatalf("orm: %v", err)
	}
	svc := newMockSvc()
	clock := newFakeClock(time.UnixMilli(nowMs))
	sched := NewScheduler(logfx.NewNop(), o, svc, clock, fullInterval, 5*time.Minute, 0)
	return &schedEnv{t: t, orm: o, svc: svc, clock: clock, sched: sched}
}

func (e *schedEnv) addEnabledAccount(cycleMinutes int64) {
	e.addAccountWithMode(cycleMinutes, model.LeaseModePreview)
}

func (e *schedEnv) addAccountWithMode(cycleMinutes int64, mode string) {
	acc := &model.Account{Name: "acc", Platform: "youpin", Cookie: "x"}
	if err := e.orm.CreateAccount(acc); err != nil {
		e.t.Fatalf("account: %v", err)
	}
	p := &model.LeasePolicy{
		AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: true, Mode: mode, CycleMinutes: cycleMinutes,
		Timezone: "Asia/Shanghai",
	}
	if err := e.orm.CreateLeasePolicy(p); err != nil {
		e.t.Fatalf("policy: %v", err)
	}
}

func (e *schedEnv) addDisabledAccount() {
	acc := &model.Account{Name: "acc-disabled", Platform: "youpin", Cookie: "x"}
	if err := e.orm.CreateAccount(acc); err != nil {
		e.t.Fatalf("account: %v", err)
	}
	p := &model.LeasePolicy{
		AccountID: acc.ID, ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Enabled: false, CycleMinutes: 30, Timezone: "Asia/Shanghai",
	}
	if err := e.orm.CreateLeasePolicy(p); err != nil {
		e.t.Fatalf("policy: %v", err)
	}
}

func TestScheduler_CatchUpOnStart(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up refresh")
	time.Sleep(50 * time.Millisecond)
	if r, _ := e.svc.counts(); r != 1 {
		t.Fatalf("expected exactly 1 catch-up refresh, got %d", r)
	}
}

func TestScheduler_FullInterval(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(30 * time.Minute)
	waitFor(t, e.svc.refreshCh, "full interval refresh")
	time.Sleep(50 * time.Millisecond)
	if r, _ := e.svc.counts(); r != 2 {
		t.Fatalf("expected 2 refreshes after full interval, got %d", r)
	}
}

func TestScheduler_ExpiringRecheck(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	// seed an expiring order target for the enabled account
	accs, _ := e.orm.ListAccounts()
	if len(accs) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accs))
	}
	acc := accs[0]
	expires := nowMs + 20*3600*1000
	if err := e.orm.UpsertLeaseTarget(&model.LeaseTarget{
		AccountID: acc.ID, Kind: "order", ExternalID: "o-1",
		ExpiresAt: expires, PausedReason: "",
	}); err != nil {
		t.Fatalf("target: %v", err)
	}

	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(5 * time.Minute)
	waitFor(t, e.svc.recheckCh, "expiring recheck")
	_, rc := e.svc.counts()
	if rc != 1 {
		t.Fatalf("expected 1 recheck, got %d", rc)
	}
}

func TestScheduler_DisabledAccountSkipped(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addDisabledAccount()
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	e.clock.Advance(35 * time.Minute)
	time.Sleep(100 * time.Millisecond)
	if r, rc := e.svc.counts(); r != 0 || rc != 0 {
		t.Fatalf("disabled account must be skipped: refresh=%d recheck=%d", r, rc)
	}
}

func TestScheduler_Stop(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	e.sched.Start(context.Background(), nil)
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.sched.Stop()
	before, _ := e.svc.counts()
	e.clock.Advance(60 * time.Minute)
	time.Sleep(100 * time.Millisecond)
	after, _ := e.svc.counts()
	if before != after {
		t.Fatalf("no calls after Stop: %d → %d", before, after)
	}
}

func TestScheduler_FullAndRecheckCoincide(t *testing.T) {
	// 同时到期仅全量执行
	e := newSchedEnv(t, 5*time.Minute)
	e.addEnabledAccount(5)
	accs, _ := e.orm.ListAccounts()
	acc := accs[0]
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{
		AccountID: acc.ID, Kind: "order", ExternalID: "o-1",
		ExpiresAt: nowMs + 20*3600*1000,
	})
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(5 * time.Minute)
	waitFor(t, e.svc.refreshCh, "full at expiring tick")
	time.Sleep(100 * time.Millisecond)
	r, rc := e.svc.counts()
	if r != 2 || rc != 0 {
		t.Fatalf("expected only full run when both due: refresh=%d recheck=%d", r, rc)
	}
}

func TestScheduler_ExpiredWindowSkipsRecheck(t *testing.T) {
	// 续租移出窗口 / 已过期(gone) 不触发复查
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	accs, _ := e.orm.ListAccounts()
	acc := accs[0]
	// 过期订单 + gone 订单：都不应触发
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: acc.ID, Kind: "order", ExternalID: "o-gone", ExpiresAt: nowMs - 1000, PausedReason: "gone"})
	_ = e.orm.UpsertLeaseTarget(&model.LeaseTarget{AccountID: acc.ID, Kind: "order", ExternalID: "o-past", ExpiresAt: nowMs - 1000})
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(5 * time.Minute)
	time.Sleep(150 * time.Millisecond)
	if _, rc := e.svc.counts(); rc != 0 {
		t.Fatalf("expected no recheck outside expiring window, got %d", rc)
	}
}

func TestScheduler_CustomCycle(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(15)
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(15 * time.Minute)
	waitFor(t, e.svc.refreshCh, "15m cycle refresh")
	time.Sleep(50 * time.Millisecond)
	if r, _ := e.svc.counts(); r != 2 {
		t.Fatalf("expected refresh at 15m custom cycle, got %d", r)
	}
}

func TestScheduler_IdempotentStart(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	e.sched.Start(context.Background(), nil)
	e.sched.Start(context.Background(), nil) // second start must not double-run
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	time.Sleep(100 * time.Millisecond)
	if r, _ := e.svc.counts(); r != 1 {
		t.Fatalf("expected single catch-up after double Start, got %d", r)
	}
}

func TestScheduler_ManagedRunsOnce(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addAccountWithMode(30, model.LeaseModeManaged)
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.runOnceCh, "managed catch-up run")
	e.clock.waitWaiters(t)
	e.clock.Advance(30 * time.Minute)
	waitFor(t, e.svc.runOnceCh, "managed full interval run")
	time.Sleep(50 * time.Millisecond)
	e.svc.mu.Lock()
	defer e.svc.mu.Unlock()
	if e.svc.runOnceCalls != 2 || e.svc.refreshCalls != 0 {
		t.Fatalf("managed account must use RunLeaseOnce: runOnce=%d refresh=%d", e.svc.runOnceCalls, e.svc.refreshCalls)
	}
}

func TestScheduler_PendingReconcileTick(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addEnabledAccount(30)
	accs, _ := e.orm.ListAccounts()
	acc := accs[0]
	_ = e.orm.CreateLeaseAction(&model.LeaseAction{
		ActionID: "u1", RunID: "r0", AccountID: acc.ID,
		ResourceKey: "c-1", Operation: "reprice", Status: "unknown",
	})
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.refreshCh, "catch-up")
	e.clock.waitWaiters(t)
	e.clock.Advance(5 * time.Minute)
	waitFor(t, e.svc.reconcileCh, "startup reconcile")
	waitFor(t, e.svc.reconcileCh, "pending reconcile tick")
	time.Sleep(50 * time.Millisecond)
	e.svc.mu.Lock()
	defer e.svc.mu.Unlock()
	if e.svc.reconcileCalls != 2 || e.svc.recheckCalls != 0 {
		t.Fatalf("expected only reconcile on unresolved actions: reconcile=%d recheck=%d", e.svc.reconcileCalls, e.svc.recheckCalls)
	}
}

func TestRecoveryWhileDisabled(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addDisabledAccount()
	accs, _ := e.orm.ListAccounts()
	if err := e.orm.CreateLeaseAction(&model.LeaseAction{ActionID: "sent", AccountID: accs[0].ID, Operation: "list_asset", ResourceKey: "a", Status: "sending"}); err != nil {
		t.Fatal(err)
	}
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.reconcileCh, "disabled account recovery")
	e.clock.waitWaiters(t)
	e.clock.Advance(time.Minute)
	waitFor(t, e.svc.reconcileCh, "recovery after one minute")
	e.svc.mu.Lock()
	defer e.svc.mu.Unlock()
	if e.svc.runOnceCalls != 0 || e.svc.refreshCalls != 0 {
		t.Fatal("disabled account started a new round")
	}
}

func TestScheduler_Simulation(t *testing.T) {
	e := newSchedEnv(t, 30*time.Minute)
	e.addAccountWithMode(30, model.LeaseModeSimulation)
	e.sched.Start(context.Background(), nil)
	defer e.sched.Stop()
	waitFor(t, e.svc.simulateCh, "startup simulation")
	e.clock.waitWaiters(t)
	e.clock.Advance(30 * time.Minute)
	waitFor(t, e.svc.simulateCh, "scheduled simulation")
}

func TestSchedulerPublishesFullPreview(t *testing.T) {
	for _, mode := range []string{model.LeaseModeManaged, model.LeaseModeSimulation, model.LeaseModePreview} {
		t.Run(mode, func(t *testing.T) {
			e := newSchedEnv(t, 30*time.Minute)
			e.addAccountWithMode(30, mode)
			got := make(chan *LeasePreview, 1)
			e.sched.Start(context.Background(), func(p *LeasePreview) { got <- p })
			defer e.sched.Stop()
			select {
			case p := <-got:
				if p.AccountID == 0 || p.CollectedAt != nowMs {
					t.Fatalf("unexpected preview: %+v", p)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("missing scheduled preview")
			}
		})
	}
}
