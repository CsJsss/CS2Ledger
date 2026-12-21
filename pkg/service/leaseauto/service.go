package leaseauto

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/factory"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// LeaseInterface is the lease-automation service surface exposed to Wails.
type LeaseInterface interface {
	ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error)
	// GetLeaseActiveAnalysis returns the current leased-out snapshot for analysis.
	GetLeaseActiveAnalysis(ctx context.Context, accountID uint) (*LeaseActiveAnalysis, error)
	PreviewLeasePlan(ctx context.Context, accountID uint) (*LeasePreview, error)
	// RunLeaseOnce 执行一轮托管（先回查未决动作，再快照+计划+执行）。
	RunLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error)
	SimulateLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error)
	// SetLeasePaused 暂停或恢复单个目标的托管。
	SetLeasePaused(accountID uint, resourceKey, reason string, paused bool) error
	// ReconcilePending 回查该账号未决写操作（内部调度专用）。
	ReconcilePending(ctx context.Context, accountID uint) error
	// RefreshLeaseState 内部全量状态刷新：不取行情、不写动作。
	RefreshLeaseState(ctx context.Context, accountID uint) (*LeasePreview, error)
	GetLeaseIncome(accountID uint, fromMs, toMs int64) (*LeaseIncome, error)
	ListLeasePolicies(accountID uint) ([]model.LeasePolicy, error)
	// RecheckOrders 内部调度专用：仅订单两个来源的轻量复查。
	RecheckOrders(ctx context.Context, accountID uint) error
	SaveLeaseSettings(p model.LeasePolicy, categories, items, excludes []string, templates []model.LeasePolicy) error
	SaveLeasePolicy(p model.LeasePolicy) error
	ListLeaseActions(accountID uint, limit int) ([]model.LeaseAction, error)
	// UrgeLeaseDelivery reminds the previous renter to ship a sublet order.
	UrgeLeaseDelivery(ctx context.Context, accountID uint, orderID string) error
}

// LeasePreview is the result of one preview round.
type LeasePreview struct {
	AccountID   uint
	CollectedAt int64
	Warnings    []string
	Policies    []model.LeasePolicy
	Targets     []model.LeaseTarget
	Entries     []PlanEntry
	Actions     []model.LeaseAction // 本轮写操作记录（managed 模式）
}

// ReaderFactory builds a platform.LeaseReader for one account.
type ReaderFactory func(account *model.Account) (platform.LeaseReader, error)

// IncomeDay is the per-day rental income summary (day in policy timezone).
type IncomeDay struct {
	Day        string // "2006-01-02"
	RentFen    int64
	RenewalFen int64
	FeeFen     int64
	NetFen     int64
}

// LeaseIncome is the account rental income analysis over [fromMs, toMs).
type LeaseIncome struct {
	RentFen        int64
	RenewalFen     int64
	FeeFen         int64
	NetFen         int64
	LastBillSyncAt int64 // unix ms, 0 = 从未同步
	Days           []IncomeDay
	Bills          []model.BillRecord
}

type service struct {
	log      *logfx.Logger
	orm      orm.ORMInterface
	readers  ReaderFactory
	writers  WriterFactory
	executor *Executor
	now      func() time.Time
	mu       sync.Map // accountID → *sync.Mutex
}

// NewReaderFactory builds readers through the platform factory using the
// account's stored credential.
func NewReaderFactory(f *factory.PlatformFactory, log *logfx.Logger) ReaderFactory {
	return func(account *model.Account) (platform.LeaseReader, error) {
		client, err := f.New(account.Platform, account.Cookie, log)
		if err != nil {
			return nil, err
		}
		reader, ok := client.(platform.LeaseReader)
		if !ok {
			return nil, fmt.Errorf("平台不支持租赁自动化: %s", account.Platform)
		}
		return reader, nil
	}
}

func NewService(log *logfx.Logger, o orm.ORMInterface, readers ReaderFactory, writers WriterFactory, now func() time.Time) *service {
	return &service{
		log: log, orm: o, readers: readers, writers: writers, now: now,
		executor: NewExecutor(log, o, writers, readers, now),
	}
}

func (s *service) accountLock(accountID uint) *sync.Mutex {
	v, _ := s.mu.LoadOrStore(accountID, &sync.Mutex{})
	return v.(*sync.Mutex)
}

func (s *service) logSnapshot(accountID uint, snap platform.LeaseSnapshot, simulation bool) {
	if s.log == nil {
		return
	}
	s.log.Debug("lease: snapshot",
		"account_id", accountID, "simulation", simulation,
		"inventory", len(snap.Inventory), "leased_out", len(snap.LeasedOut),
		"sublet", len(snap.SubletCandidates), "listings", len(snap.Listings),
		"complete", fmt.Sprint(snap.Complete))
	for _, e := range snap.Errors {
		s.log.Warn("lease: snapshot error", "account_id", accountID, "err", e)
	}
}

func (s *service) logPlan(accountID uint, entries []PlanEntry) {
	if s.log == nil {
		return
	}
	for _, e := range entries {
		if e.Action == "none" && (e.Reason == "" || e.Reason == "未纳入范围") {
			continue
		}
		s.log.Debug("lease: plan entry",
			"account_id", accountID, "kind", e.Kind, "id", e.ExternalID, "name", e.ItemName,
			"channel", e.Channel, "action", e.Action, "reason", e.Reason, "pricing", e.PricingReason)
	}
}

func (s *service) logActions(accountID uint, actions []model.LeaseAction) {
	if s.log == nil {
		return
	}
	for _, a := range actions {
		s.log.Debug("lease: action", "account_id", accountID, "operation", a.Operation,
			"key", a.ResourceKey, "name", a.ItemName, "status", a.Status, "reason", a.Reason)
	}
}

func (s *service) PreviewLeasePlan(ctx context.Context, accountID uint) (*LeasePreview, error) {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, policies, preview, err := s.loadAccountAndPolicies(accountID)
	if err != nil || acc == nil {
		return preview, err
	}
	if preview != nil {
		return preview, nil // account disabled: no network
	}

	reader, err := s.readers(acc)
	if err != nil {
		return nil, err
	}
	snap, err := previewSnapshot(ctx, reader)
	if err != nil {
		return nil, fmt.Errorf("lease snapshot: %w", err)
	}
	s.recordTrend(accountID, &snap)
	s.logSnapshot(accountID, snap, false)
	prev, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return nil, err
	}

	planner := &Planner{Now: snap.CollectedAt, ExpiringWindowMs: model.LeaseExpiringWindowMs}
	result, err := planner.Plan(snap, prev, policies, quoteFetcher(ctx, reader))
	if err != nil {
		return nil, err
	}
	s.logPlan(accountID, result.Entries)

	actions := previewActions(accountID, accountPolicyOf(policies).Revision, result.Entries)
	if err := s.orm.SaveLeaseRound(result.Targets, actions); err != nil {
		return nil, fmt.Errorf("persist round: %w", err)
	}

	warnings := snapshotWarnings(snap)
	return &LeasePreview{
		AccountID:   accountID,
		CollectedAt: snap.CollectedAt,
		Warnings:    warnings,
		Policies:    policies,
		Targets:     result.Targets,
		Entries:     previewEntries(result.Entries, snap.OrderTodos),
		Actions:     actions,
	}, nil
}

// RunLeaseOnce runs one managed round: reconcile pending first, then
// snapshot + plan + execute. Preview-mode accounts behave like
// PreviewLeasePlan (no market writes).
func (s *service) RunLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error) {
	return s.runRound(ctx, accountID, false)
}

// SimulateLeaseOnce cannot fall through to live execution after a mode change.
func (s *service) SimulateLeaseOnce(ctx context.Context, accountID uint) (*LeasePreview, error) {
	return s.runRound(ctx, accountID, true)
}

func (s *service) runRound(ctx context.Context, accountID uint, simulationOnly bool) (*LeasePreview, error) {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, policies, preview, err := s.loadAccountAndPolicies(accountID)
	if err != nil || preview != nil {
		return preview, err
	}
	policy := accountPolicyOf(policies)
	simulation := policy.Mode == model.LeaseModeSimulation
	if simulationOnly && !simulation {
		return nil, errors.New("策略已切换，已取消模拟")
	}
	if !simulation {
		if err := s.executor.ReconcilePending(ctx, accountID); err != nil {
			return nil, fmt.Errorf("reconcile pending: %w", err)
		}
	}
	reader, err := s.readers(acc)
	if err != nil {
		return nil, err
	}
	snap, err := previewSnapshot(ctx, reader)
	if err != nil {
		return nil, fmt.Errorf("lease snapshot: %w", err)
	}
	s.recordTrend(accountID, &snap)
	s.logSnapshot(accountID, snap, simulation)
	prev, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return nil, err
	}

	gate, verified := reader.(interface{ LeaseWritesVerified() bool })
	if accountManaged(policies) && (!verified || !gate.LeaseWritesVerified()) {
		planner := Planner{Now: snap.CollectedAt}
		result, err := planner.Plan(snap, prev, policies, nil)
		if err != nil {
			return nil, err
		}
		if err := s.orm.SaveLeaseRound(result.Targets, nil); err != nil {
			return nil, err
		}
		return &LeasePreview{AccountID: accountID, CollectedAt: snap.CollectedAt, Policies: policies, Targets: result.Targets, Entries: previewEntries(result.Entries, snap.OrderTodos),
			Warnings: append(snapshotWarnings(snap), "平台写入契约尚未验证，本轮仅同步状态")}, nil
	}
	planner := &Planner{Executing: simulation || accountManaged(policies), Now: snap.CollectedAt, ExpiringWindowMs: model.LeaseExpiringWindowMs}
	result, err := planner.Plan(snap, prev, policies, quoteFetcher(ctx, reader))
	if err != nil {
		return nil, err
	}
	s.logPlan(accountID, result.Entries)

	roundCap := int(policy.RoundCap)
	if roundCap <= 0 {
		roundCap = int(model.LeaseDefaultRoundCap)
	}
	var actions []model.LeaseAction
	if simulation {
		actions, err = s.simulate(ctx, reader, *policy, result.Entries, roundCap)
		if err != nil {
			return nil, err
		}
		if err := s.orm.SaveLeaseRound(result.Targets, actions); err != nil {
			return nil, fmt.Errorf("persist simulation: %w", err)
		}
	} else if accountManaged(policies) {
		if err := s.orm.SaveLeaseRound(result.Targets, nil); err != nil {
			return nil, fmt.Errorf("persist observations: %w", err)
		}
		actions, err = s.executor.Execute(ctx, accountID, uuid.NewString(), result.Entries, policies, roundCap)
		if err != nil {
			return nil, fmt.Errorf("execute: %w", err)
		}
		result.Targets, err = s.orm.FindLeaseTargetsByAccount(accountID)
		if err != nil {
			return nil, err
		}
	} else {
		actions = previewActions(accountID, accountPolicyOf(policies).Revision, result.Entries)
		if err := s.orm.SaveLeaseRound(result.Targets, actions); err != nil {
			return nil, fmt.Errorf("persist round: %w", err)
		}
	}

	s.logActions(accountID, actions)
	return &LeasePreview{
		AccountID:   accountID,
		CollectedAt: snap.CollectedAt,
		Warnings:    snapshotWarnings(snap),
		Policies:    policies,
		Targets:     result.Targets,
		Entries:     previewEntries(result.Entries, snap.OrderTodos),
		Actions:     actions,
	}, nil
}

// SetLeasePaused pauses or resumes one target; pending actions for the
// resource are expired on pause.
func (s *service) SetLeasePaused(accountID uint, resourceKey, reason string, paused bool) error {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	targets, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return err
	}
	found := false
	for i := range targets {
		t := &targets[i]
		// 历史挂单与库存共用资产 ID，恢复库存时不能让已消失的挂单再次参与判断。
		if t.PausedReason == "gone" {
			continue
		}
		if t.ExternalID != resourceKey && t.CommodityID != resourceKey && t.AssetID != resourceKey {
			continue
		}
		found = true
		if paused {
			if !isManualPause(reason) {
				reason = "用户手动暂停"
			}
			t.PausedReason = reason
			t.NextCheckAt = 0
		} else {
			if t.PausedReason == manualOverrideReason {
				// Explicit resume acknowledges the platform price. Keep the cooldown.
				t.LastConfirmedPrice = 0
				t.LastConfirmedLongPrice = nil
			}
			t.PausedReason = ""
		}
		if err := s.orm.UpsertLeaseTarget(t); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("目标不存在: %s", resourceKey)
	}
	if paused {
		actions, err := s.orm.FindLeaseActionsByAccount(accountID, 0)
		if err != nil {
			return err
		}
		for i := range actions {
			a := &actions[i]
			if a.ResourceKey != resourceKey || a.Status != "pending" {
				continue
			}
			a.Status = "expired"
			a.Reason = "用户暂停托管"
			if err := s.orm.UpdateLeaseAction(a); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReconcilePending delegates to the executor (same per-account queue).
func (s *service) ReconcilePending(ctx context.Context, accountID uint) error {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()
	return s.executor.ReconcilePending(ctx, accountID)
}

func accountManaged(policies []model.LeasePolicy) bool {
	for _, p := range policies {
		if p.ScopeType == model.LeaseScopeAccount && p.ScopeID == "" && p.Enabled && p.Mode == model.LeaseModeManaged {
			return true
		}
	}
	return false
}

// RefreshLeaseState syncs state and expiring targets without quotes and
// without writing actions.
func (s *service) RefreshLeaseState(ctx context.Context, accountID uint) (*LeasePreview, error) {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, policies, preview, err := s.loadAccountAndPolicies(accountID)
	if err != nil || preview != nil {
		return nil, err
	}
	reader, err := s.readers(acc)
	if err != nil {
		return nil, err
	}
	snap, err := previewSnapshot(ctx, reader)
	if err != nil {
		return nil, fmt.Errorf("lease snapshot: %w", err)
	}
	s.recordTrend(accountID, &snap)
	prev, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return nil, err
	}

	planner := &Planner{Now: snap.CollectedAt, ExpiringWindowMs: model.LeaseExpiringWindowMs}
	result, err := planner.Plan(snap, prev, policies, nil)
	if err != nil {
		return nil, err
	}
	if err := s.orm.SaveLeaseRound(result.Targets, nil); err != nil {
		return nil, err
	}
	return &LeasePreview{
		AccountID: accountID, CollectedAt: snap.CollectedAt,
		Policies: policies, Entries: previewEntries(result.Entries, snap.OrderTodos), Targets: result.Targets,
		Warnings: append(snapshotWarnings(snap), "后台仅同步状态，点击「立即预览」可查询租赁行情。"),
	}, nil
}

// RecheckOrders merges the order-only snapshot into existing targets.
// No full planner, no quotes, no actions; unknown fields preserved.
func (s *service) RecheckOrders(ctx context.Context, accountID uint) error {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, _, preview, err := s.loadAccountAndPolicies(accountID)
	if err != nil || preview != nil {
		return err
	}
	reader, err := s.readers(acc)
	if err != nil {
		return err
	}
	snap, err := reader.OrderSnapshot(ctx)
	if err != nil {
		return fmt.Errorf("lease order snapshot: %w", err)
	}
	s.recordTrend(accountID, &snap)
	prev, err := s.orm.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return err
	}
	prevByID := map[string]*model.LeaseTarget{}
	for i := range prev {
		if prev[i].Kind == "order" {
			prevByID[prev[i].ExternalID] = &prev[i]
		}
	}

	complete := snap.Complete
	now := s.now().UnixMilli()
	candidateIDs := map[string]bool{}
	for _, c := range snap.SubletCandidates {
		candidateIDs[c.OrderID] = true
	}

	var updates []model.LeaseTarget
	for _, o := range snap.LeasedOut {
		t := prevByID[o.OrderID]
		if t == nil {
			t = &model.LeaseTarget{AccountID: accountID, Kind: "order", ExternalID: o.OrderID}
		}
		t.AssetID = o.AssetID
		t.TemplateID = o.TemplateID
		t.ObservedAt = now
		if complete[platform.LeaseSourceLeasedOut] {
			t.ExpiresAt = o.ExpiresAt
		}
		if complete[platform.LeaseSourceSublet] {
			e := candidateIDs[o.OrderID]
			t.Eligible = &e
		}
		if t.ExpiresAt > 0 && t.ExpiresAt-now > 0 && t.ExpiresAt-now <= model.LeaseExpiringWindowMs {
			t.NextCheckAt = now + model.LeaseExpiringRecheckMs
		}
		updates = append(updates, *t)
	}
	// candidates not in leased-out (unknown state) are left untouched
	return s.orm.SaveLeaseRound(updates, nil)
}

// UrgeLeaseDelivery sends a manual delivery reminder for one sublet order
// that is still waiting for the previous renter to ship.
func (s *service) UrgeLeaseDelivery(ctx context.Context, accountID uint, orderID string) error {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return errors.New("订单 ID 不能为空")
	}
	acc, err := s.orm.FindAccountByID(accountID)
	if err != nil {
		return fmt.Errorf("account not found: %w", err)
	}
	writer, err := s.writers(acc)
	if err != nil {
		return err
	}
	urger, ok := writer.(platform.LeaseUrger)
	if !ok {
		return fmt.Errorf("平台不支持催发货")
	}
	receipt, err := urger.UrgeDelivery(ctx, platform.UrgeDeliveryRequest{OrderID: orderID})
	if err != nil {
		return fmt.Errorf("催发货结果未知，请先在悠悠核对: %w", err)
	}
	if receipt.Status == platform.ReceiptAccepted || receipt.Status == platform.ReceiptRejected || receipt.Status == platform.ReceiptUnknown {
		if uerr := s.orm.UpdateLeaseTargetLastUrgeAt(accountID, orderID, s.now().UnixMilli()); uerr != nil && s.log != nil {
			s.log.Warn("lease: update last urge failed", "account_id", accountID, "order_id", orderID, "err", uerr)
		}
	}
	switch receipt.Status {
	case platform.ReceiptAccepted:
		return nil
	case platform.ReceiptRejected:
		reason := "平台拒绝"
		if len(receipt.Items) > 0 && receipt.Items[0].Reason != "" {
			reason = receipt.Items[0].Reason
		}
		return fmt.Errorf("催发货未执行: %s", reason)
	default:
		return errors.New("催发货结果未知，请先在悠悠核对")
	}
}

func (s *service) GetLeaseIncome(accountID uint, fromMs, toMs int64) (*LeaseIncome, error) {
	bills, err := s.orm.ListLeaseBills(accountID, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	var policies []model.LeasePolicy
	if accountID != 0 {
		policies, err = s.orm.FindLeasePoliciesByAccount(accountID)
		if err != nil {
			return nil, err
		}
	}
	loc := policyLocation(accountPolicyOf(policies))

	inc := &LeaseIncome{}
	dayMap := map[string]*IncomeDay{}
	var dayOrder []string
	for _, b := range bills {
		switch b.TypeID {
		case model.BillTypeRentalIncome:
			inc.RentFen += b.ThisMoney
		case model.BillTypeRenewalRental:
			inc.RenewalFen += b.ThisMoney
		case model.BillTypeRentalFee:
			inc.FeeFen += b.ThisMoney
		default:
			continue
		}
		inc.Bills = append(inc.Bills, b)
		day := time.UnixMilli(b.AddTime).In(loc).Format("2006-01-02")
		d, ok := dayMap[day]
		if !ok {
			d = &IncomeDay{Day: day}
			dayMap[day] = d
			dayOrder = append(dayOrder, day)
		}
		switch b.TypeID {
		case model.BillTypeRentalIncome:
			d.RentFen += b.ThisMoney
		case model.BillTypeRenewalRental:
			d.RenewalFen += b.ThisMoney
		case model.BillTypeRentalFee:
			d.FeeFen += b.ThisMoney
		}
	}
	inc.NetFen = inc.RentFen + inc.RenewalFen + inc.FeeFen
	for _, day := range dayOrder {
		d := dayMap[day]
		d.NetFen = d.RentFen + d.RenewalFen + d.FeeFen
		inc.Days = append(inc.Days, *d)
	}

	if accountID == 0 {
		return inc, nil
	}
	if acc, err := s.orm.FindAccountByID(accountID); err == nil && acc != nil && acc.BillLastSyncAt != nil {
		inc.LastBillSyncAt = *acc.BillLastSyncAt * 1000
	}
	return inc, nil
}

func (s *service) ListLeasePolicies(accountID uint) ([]model.LeasePolicy, error) {
	return s.orm.FindLeasePoliciesByAccount(accountID)
}

func (s *service) ListLeaseActions(accountID uint, limit int) ([]model.LeaseAction, error) {
	return s.orm.FindLeaseActionsByAccount(accountID, limit)
}

func (s *service) SaveLeasePolicy(p model.LeasePolicy) error {
	if err := normalizeAndValidatePolicy(&p); err != nil {
		return err
	}
	if p.ID == 0 {
		if p.Revision != 0 {
			return errors.New("新建策略 revision 必须为 0")
		}
		if err := s.orm.CreateLeasePolicy(&p); err != nil {
			return fmt.Errorf("create lease policy: %w", err)
		}
		return nil
	}
	if err := s.orm.UpdateLeasePolicyWithRevision(&p); err != nil {
		return err
	}
	return nil
}

func applyDepositDefaults(p *model.LeasePolicy) {
	if p.DepositMinBP == 0 && p.DepositMaxBP == 0 {
		p.DepositMinBP, p.DepositMaxBP = model.LeaseDefaultDepositMinBP, model.LeaseDefaultDepositMaxBP
	}
}

// normalizeAndValidatePolicy applies shared defaults and validation to an
// account/scoped policy before persistence.
func normalizeAndValidatePolicy(p *model.LeasePolicy) error {
	if err := validateManagedActivation(*p); err != nil {
		return err
	}
	if p.MaxChangeBP == 0 {
		p.MaxChangeBP = DefaultPricingConfig().MaxChangeBP
	}
	if p.ScopeType == model.LeaseScopeAccount && p.LongLeaseDays == 0 {
		p.LongLeaseDays = model.LeaseDefaultLongLeaseDays
	}
	if p.ScopeType == model.LeaseScopeAccount && p.UrgeIntervalMinutes == 0 {
		p.UrgeIntervalMinutes = model.LeaseDefaultUrgeIntervalMin
	}
	applyDepositDefaults(p)
	return validatePolicy(*p)
}

func validPricingMode(mode string) bool {
	switch mode {
	case "", model.LeasePricingMedian5, model.LeasePricingLowestMinusOne:
		return true
	default:
		return false
	}
}

func validatePolicy(p model.LeasePolicy) error {
	applyDepositDefaults(&p)
	if p.DepositMinBP <= 0 || p.DepositMaxBP < p.DepositMinBP {
		return errors.New("押金倍数须大于零，且下限不能高于上限")
	}
	seen := map[string]bool{}
	for _, r := range p.DepositOverrides {
		if r.AssetID == "" || strings.TrimSpace(r.AssetID) != r.AssetID || seen[r.AssetID] {
			return errors.New("单品押金规则的资产 ID 不能为空或重复")
		}
		seen[r.AssetID] = true
		if r.MinBP <= 0 || r.MaxBP < r.MinBP || r.PositionBP < 0 || r.PositionBP > 10000 {
			return fmt.Errorf("资产 %s 的押金倍数或区间位置无效", r.AssetID)
		}
	}

	if p.MaxChangeBP != 0 && !validPriceCutBP(p.MaxChangeBP) {
		return errors.New("单次降价上限应为 1 至 50 的整数百分比")
	}
	for asset, bp := range p.RentRatioOverrides {
		if asset == "" || strings.TrimSpace(asset) != asset || bp < 1 || bp > 10000 {
			return errors.New("单件日租售比需要有效资产 ID 和万分之 1 至 10000 的下限")
		}
	}
	if p.MinRentBP < 0 || p.MinRentBP > 10000 {
		return errors.New("日租售比应在万分之 0 至 10000 之间")
	}
	if p.CoefficientBP < 0 || p.CoefficientBP > 100000 {
		return errors.New("价格系数应在 0 到 1000% 之间")
	}
	switch p.ScopeType {
	case model.LeaseScopeAccount:
		if p.ScopeID != "" {
			return errors.New("account 级策略 scope_id 必须为空")
		}
	case model.LeaseScopeItem, model.LeaseScopeTemplate, model.LeaseScopeCategory, model.LeaseScopeExclude:
		if p.ScopeID == "" {
			return fmt.Errorf("%s 级策略 scope_id 不能为空", p.ScopeType)
		}
	default:
		return fmt.Errorf("未知 scope 类型 %q", p.ScopeType)
	}
	if p.Timezone == "" {
		p.Timezone = model.LeaseDefaultTimezone
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return fmt.Errorf("无效时区 %q", p.Timezone)
	}
	if p.CycleMinutes < 5 {
		return errors.New("周期不能小于 5 分钟")
	}
	if !validPricingMode(p.PricingMode) {
		return fmt.Errorf("未知定价策略 %q", p.PricingMode)
	}
	if p.DepositPositionBP != nil && (*p.DepositPositionBP < 0 || *p.DepositPositionBP > 10000) {
		return errors.New("押金位置必须在 0..10000")
	}
	if p.ScopeType == model.LeaseScopeAccount && p.LongLeaseDays != 0 &&
		(p.LongLeaseDays < 22 || p.LongLeaseDays > 100) {
		return errors.New("长租天数必须在 22–100 之间")
	}
	if p.ScopeType == model.LeaseScopeAccount {
		if p.UrgeIntervalMinutes == 0 {
			p.UrgeIntervalMinutes = model.LeaseDefaultUrgeIntervalMin
		}
		if p.UrgeIntervalMinutes <= model.LeaseUrgeCooldownMinutes {
			return errors.New("自动催发货间隔必须大于 30 分钟")
		}
	}
	return nil
}

// loadAccountAndPolicies loads the account and policies. It returns
// (acc, policies, disabled, err): disabled=true with a warning preview when
// the account policy is missing or not enabled.
func (s *service) loadAccountAndPolicies(accountID uint) (*model.Account, []model.LeasePolicy, *LeasePreview, error) {
	acc, err := s.orm.FindAccountByID(accountID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("account not found: %w", err)
	}
	policies, err := s.orm.FindLeasePoliciesByAccount(accountID)
	if err != nil {
		return nil, nil, nil, err
	}
	enabled := false
	for _, p := range policies {
		if p.ScopeType == model.LeaseScopeAccount && p.ScopeID == "" && p.Enabled {
			enabled = true
			break
		}
	}
	if !enabled {
		return acc, policies, &LeasePreview{
			AccountID: accountID,
			Warnings:  []string{"账号未开启预览"},
			Policies:  policies,
		}, nil
	}
	return acc, policies, nil, nil
}

func snapshotWarnings(snap platform.LeaseSnapshot) []string {
	var warnings []string
	for source, ok := range snap.Complete {
		if !ok {
			warnings = append(warnings, fmt.Sprintf("快照来源不完整: %s", source))
		}
	}
	warnings = append(warnings, snap.Errors...)
	return warnings
}

func (s *service) SaveLeaseSettings(p model.LeasePolicy, categories, items, excludes []string, templates []model.LeasePolicy) error {
	if p.AccountID == 0 || p.ScopeType != model.LeaseScopeAccount || (p.ID == 0 && p.Revision != 0) {
		return errors.New("账号或策略版本无效")
	}
	if p.Mode != model.LeaseModeSimulation && p.Mode != model.LeaseModeManaged && p.Mode != model.LeaseModePreview {
		return errors.New("运行模式无效")
	}
	if p.RoundCap <= 0 || p.MinDailyRentFen < 0 || p.MaxDailyRentFen < 0 || (p.MaxDailyRentFen > 0 && p.MinDailyRentFen > p.MaxDailyRentFen) {
		return errors.New("请检查每轮上限和租金范围")
	}
	if err := normalizeAndValidatePolicy(&p); err != nil {
		return err
	}
	var rows []model.LeasePolicy
	for _, t := range templates {
		t.AccountID = p.AccountID
		t.Enabled = true
		if t.ScopeType != model.LeaseScopeTemplate || strings.TrimSpace(t.ScopeID) == "" {
			return errors.New("模板定价覆盖无效")
		}
		if !validPricingMode(t.PricingMode) {
			return errors.New("模板定价策略无效")
		}
		rows = append(rows, t)
	}
	for kind, ids := range map[string][]string{model.LeaseScopeCategory: categories, model.LeaseScopeItem: items, model.LeaseScopeExclude: excludes} {
		seen := map[string]bool{}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if kind == model.LeaseScopeCategory && !platform.IsLeaseCategory(id) {
				return errors.New("未知出租类型")
			}
			seen[id] = true
			rows = append(rows, model.LeasePolicy{AccountID: p.AccountID, ScopeType: kind, ScopeID: id, Enabled: true})
		}
	}
	return s.orm.SaveLeaseSettings(&p, rows)
}

func validateManagedActivation(p model.LeasePolicy) error {
	if !p.Enabled || p.Mode != model.LeaseModeManaged {
		return nil
	}
	if !p.AuthListNormal && !p.AuthRepriceNormal && !p.AuthRepriceSublet && !p.AuthEnableSublet {
		return errors.New("真实托管至少需要授权一项租赁操作")
	}
	if p.AuthListNormal && p.CompensationType == nil {
		return errors.New("真实自动上架需要明确选择赔付代码")
	}
	return nil
}

func quoteFetcher(ctx context.Context, reader platform.LeaseReader) func(platform.QuoteKey) ([]platform.Quote, bool) {
	return func(key platform.QuoteKey) ([]platform.Quote, bool) {
		qs, err := reader.Quotes(ctx, key)
		if err != nil {
			return nil, false
		}
		return qs, true
	}
}

// A preview records proposed actions only. Skipped rows remain visible
// in the preview without creating a market operation or income record.
func previewActions(accountID uint, revision int64, entries []PlanEntry) []model.LeaseAction {
	runID := uuid.NewString()
	var actions []model.LeaseAction
	for _, e := range entries {
		switch e.Action {
		case "reprice", "enable_sublet", "list_asset", "urge_delivery":
			actions = append(actions, model.LeaseAction{
				ActionID: uuid.NewString(), RunID: runID, AccountID: accountID, ItemName: e.ItemName, AssetID: e.AssetID,
				ResourceKey: e.ExternalID, Operation: e.Action, Status: "preview", PolicyRevision: revision,
				BeforeJSON:  mustJSON(map[string]any{"short": e.CurrentShortFen, "long": e.CurrentLongFen, "maxDays": e.MaxDays}),
				DesiredJSON: mustJSON(map[string]any{"zeroCD": e.EnableZeroCD, "short": e.SuggestedShortFen, "long": e.SuggestedLongFen, "maxDays": e.desiredMaxDays, "deposit": e.DepositFen, "reference": e.ReferenceFen, "floor": e.RentFloorFen}),
			})
		}
	}
	return actions
}

// Only full preview rounds request account-wide reminders.
func previewSnapshot(ctx context.Context, reader platform.LeaseReader) (platform.LeaseSnapshot, error) {
	if r, ok := reader.(interface {
		PreviewSnapshot(context.Context) (platform.LeaseSnapshot, error)
	}); ok {
		return r.PreviewSnapshot(ctx)
	}
	return reader.Snapshot(ctx)
}

// Attach reminders after planning and execution. They never become lease targets or actions.
func previewEntries(entries []PlanEntry, todos []platform.OrderTodo) []PlanEntry {
	for _, todo := range todos {
		entries = append(entries, PlanEntry{Kind: "todo", ExternalID: todo.OrderNo, ItemName: todo.ItemName, Action: "none", Reason: todo.Message})
	}
	return entries
}
