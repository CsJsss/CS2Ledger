package leaseauto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/factory"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

// WriterFactory builds a platform.LeaseWriter for one account.
type WriterFactory func(account *model.Account) (platform.LeaseWriter, error)

// NewWriterFactory builds writers through the platform factory.
func NewWriterFactory(f *factory.PlatformFactory, log *logfx.Logger) WriterFactory {
	return func(account *model.Account) (platform.LeaseWriter, error) {
		client, err := f.New(account.Platform, account.Cookie, log)
		if err != nil {
			return nil, err
		}
		writer, ok := client.(platform.LeaseWriter)
		if !ok {
			return nil, fmt.Errorf("平台不支持租赁写操作: %s", account.Platform)
		}
		return writer, nil
	}
}

// recheckDelays is the 1/5/15-minute backoff between reconcile attempts.
// After more rechecks than this list has entries, the action is locked for
// manual review.
var recheckDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// Executor runs the write path: claim → recheck → sending → submit →
// reconcile. The partial unique index on pending actions is the duplicate
// guard.
type Executor struct {
	log     *logfx.Logger
	orm     orm.ORMInterface
	writers WriterFactory
	readers ReaderFactory
	now     func() time.Time
}

func NewExecutor(log *logfx.Logger, o orm.ORMInterface, writers WriterFactory, readers ReaderFactory, now func() time.Time) *Executor {
	return &Executor{log: log, orm: o, writers: writers, readers: readers, now: now}
}

func (e *Executor) account(accountID uint) (*model.Account, error) {
	acc, err := e.orm.FindAccountByID(accountID)
	if err != nil {
		return nil, fmt.Errorf("account not found: %w", err)
	}
	return acc, nil
}

// Execute processes executable entries up to roundCap and returns the
// action rows recorded this round.
func (e *Executor) Execute(ctx context.Context, accountID uint, runID string,
	entries []PlanEntry, policies []model.LeasePolicy, roundCap int) ([]model.LeaseAction, error) {

	acc, err := e.account(accountID)
	if err != nil {
		return nil, err
	}
	managed := false
	for _, p := range policies {
		if p.ScopeType == model.LeaseScopeAccount && p.ScopeID == "" && p.Enabled && p.Mode == model.LeaseModeManaged {
			managed = true
			break
		}
	}
	if !managed {
		return nil, nil
	}
	writer, err := e.writers(acc)
	if err != nil {
		return nil, err
	}
	reader, err := e.readers(acc)
	if err != nil {
		return nil, err
	}

	if e.log != nil {
		e.log.Debug("lease: execute round", "account_id", accountID, "run_id", runID, "entries", len(entries), "round_cap", roundCap)
	}
	var recorded []model.LeaseAction
	for _, entry := range entries {
		if roundCap > 0 && len(recorded) >= roundCap {
			break
		}
		entry.revision = accountPolicyOf(policies).Revision
		if entry.Action == "list_asset" {
			entry.AssetID = entry.ExternalID
		}
		switch entry.Action {
		case "reprice":
			action, err := e.executeReprice(ctx, acc, reader, writer, runID, entry)
			if err != nil {
				return recorded, err
			}
			if action != nil {
				recorded = append(recorded, *action)
			}
		case "list_asset":
			action, err := e.executeListAsset(ctx, acc, reader, writer, runID, entry)
			if err != nil {
				return recorded, err
			}
			if action != nil {
				recorded = append(recorded, *action)
			}
		case "enable_sublet":
			action, err := e.executeEnableSublet(ctx, acc, reader, writer, runID, entry)
			if err != nil {
				return recorded, err
			}
			if action != nil {
				recorded = append(recorded, *action)
			}
		case "urge_delivery":
			action, err := e.executeUrgeDelivery(ctx, acc, reader, writer, runID, entry)
			if err != nil {
				return recorded, err
			}
			if action != nil {
				recorded = append(recorded, *action)
			}
		}
	}
	return recorded, nil
}

func (entry PlanEntry) zeroCDConfig() *platform.ListZeroCDConfig {
	if !entry.EnableZeroCD {
		return nil
	}
	return &platform.ListZeroCDConfig{PricingMinPercent: subletPricingMinPercent}
}

func (e *Executor) executeReprice(ctx context.Context, acc *model.Account, reader platform.LeaseReader,
	writer platform.LeaseWriter, runID string, entry PlanEntry) (*model.LeaseAction, error) {

	if entry.SuggestedShortFen == nil || entry.CurrentShortFen == nil {
		return nil, nil
	}
	beforeJSON := mustJSON(map[string]any{"short": entry.CurrentShortFen, "long": entry.CurrentLongFen, "deposit": entry.DepositFen, "maxDays": entry.MaxDays, "canSell": entry.CanSell, "channel": entry.Channel})
	desiredLong := entry.SuggestedLongFen
	if desiredLong == nil {
		desiredLong = entry.CurrentLongFen
	}
	desiredJSON := mustJSON(map[string]any{"zeroCD": entry.EnableZeroCD, "short": entry.SuggestedShortFen, "long": desiredLong, "maxDays": entry.desiredMaxDays})

	// 1. Claim：pending 插入，部分唯一索引拦截重复在途操作
	action := &model.LeaseAction{
		ActionID: uuid.NewString(), RunID: runID,
		AccountID: acc.ID, ResourceKey: entry.ExternalID, ItemName: entry.ItemName, AssetID: entry.AssetID, PolicyRevision: entry.revision,
		Operation: "reprice", Status: "pending",
		BeforeJSON: beforeJSON, DesiredJSON: desiredJSON,
	}
	if claimed, err := e.claimAction(action); err != nil {
		return nil, err
	} else if !claimed {
		return nil, nil // 已有在途操作 → 本轮跳过
	}

	if reason := recheckLeaseEntry(ctx, reader, entry, false, e.now().UnixMilli()); reason != "" {
		return e.finishAction(action, "expired", reason)
	}
	// 3. sending 持久化后提交（网络期间无 DB 事务）
	if ok, err := e.beginSend(action, entry); err != nil {
		return nil, err
	} else if !ok {
		return e.finishAction(action, "expired", "策略、授权或报价已失效")
	}

	preserve := platform.RepriceTerms{IsCanLease: true, CurrentShortFen: *entry.CurrentShortFen, CurrentLongFen: entry.CurrentLongFen}
	if entry.DepositFen != nil {
		preserve.DepositFen = *entry.DepositFen
	}
	if entry.MaxDays != nil {
		preserve.MaxDays = *entry.MaxDays
	}
	preserve.CanSell = entry.CanSell

	receipt, err := writer.Reprice(ctx, platform.RepriceRequest{ZeroCD: entry.zeroCDConfig(),
		Channel: entry.Channel,
		BeforeSubmit: func() error {
			valid, err := e.authorized(action, entry)
			if err != nil {
				return err
			}
			if !valid {
				return fmt.Errorf("策略、授权或报价已失效")
			}
			return ctx.Err()
		},
		CommodityID:     entry.ExternalID,
		DesiredShortFen: *entry.SuggestedShortFen,
		DesiredLongFen:  entry.SuggestedLongFen,
		DesiredMaxDays:  entry.desiredMaxDays,
		Preserve:        preserve,
	})
	// 4. accepted → 立即回查确认（不计入退避次数）
	return e.finishSubmission(ctx, reader, action, receipt, err, nil, func(updated *model.LeaseAction) {
		e.recordConfirmedPrice(updated)
	})
}

// executeListAsset runs the listing write path:
// claim → recheck inventory + no existing listing → sending → submit →
// reconcile by asset listing (new commodity id).
func (e *Executor) executeListAsset(ctx context.Context, acc *model.Account, reader platform.LeaseReader,
	writer platform.LeaseWriter, runID string, entry PlanEntry) (*model.LeaseAction, error) {

	if entry.SuggestedShortFen == nil || entry.DepositFen == nil {
		return nil, nil
	}
	beforeJSON := mustJSON(map[string]any{"asset": entry.ExternalID})
	desired := map[string]any{"zeroCD": entry.EnableZeroCD, "short": entry.SuggestedShortFen, "long": entry.SuggestedLongFen, "deposit": entry.DepositFen, "maxDays": entry.MaxDays}
	if cfg := entry.zeroCDConfig(); cfg != nil {
		desired["zeroCDPricingType"] = cfg.PricingType
		desired["zeroCDMinCoefficient"] = cfg.PricingMinPercent
	}
	desiredJSON := mustJSON(desired)

	action := &model.LeaseAction{
		ActionID: uuid.NewString(), RunID: runID,
		AccountID: acc.ID, ResourceKey: entry.ExternalID, ItemName: entry.ItemName, AssetID: entry.AssetID, PolicyRevision: entry.revision,
		Operation: "list_asset", Status: "pending",
		BeforeJSON: beforeJSON, DesiredJSON: desiredJSON,
	}
	if claimed, err := e.claimAction(action); err != nil {
		return nil, err
	} else if !claimed {
		return nil, nil // 已有在途操作
	}

	if reason := recheckLeaseEntry(ctx, reader, entry, false, e.now().UnixMilli()); reason != "" {
		return e.finishAction(action, "expired", reason)
	}
	if ok, err := e.beginSend(action, entry); err != nil {
		return nil, err
	} else if !ok {
		return e.finishAction(action, "expired", "策略、授权或报价已失效")
	}
	req := platform.ListRequest{ZeroCD: entry.zeroCDConfig(),
		AssetID: entry.ExternalID, ShortFen: *entry.SuggestedShortFen,
		LongFen: entry.SuggestedLongFen, DepositFen: *entry.DepositFen,
		BeforeSubmit: func() error {
			return e.guardSubmit(ctx, reader, action, entry)
		},
	}
	if entry.MaxDays != nil {
		req.MaxDays = *entry.MaxDays
	}
	req.CompensationType = entry.CompensationType
	receipt, err := writer.ListAsset(ctx, req)
	return e.finishSubmission(ctx, reader, action, receipt, err,
		func(a *model.LeaseAction) {
			if len(receipt.Items) > 0 {
				a.ReceiptCommodityID = receipt.Items[0].NewCommodityID
			}
		},
		func(updated *model.LeaseAction) {
			if updated.ReceiptCommodityID != "" {
				e.confirmListingTarget(updated, updated.ReceiptCommodityID)
			}
		})
}

// subletPricingMinPercent is the platform 0CD pricing floor sent on
// sublet-open. The platform's final pricing for the opened listing is still
// verified by readback and manual check.
const subletPricingMinPercent = 95

// executeEnableSublet runs the sublet-open write path with the eligibility
// re-check. The order-level open is the verified way to enable 0CD; the
// platform sets the listing price (floor = subletPricingMinPercent).
func (e *Executor) executeEnableSublet(ctx context.Context, acc *model.Account, reader platform.LeaseReader,
	writer platform.LeaseWriter, runID string, entry PlanEntry) (*model.LeaseAction, error) {

	action := &model.LeaseAction{
		ActionID: uuid.NewString(), RunID: runID,
		AccountID: acc.ID, ResourceKey: entry.ExternalID, ItemName: entry.ItemName, AssetID: entry.AssetID, PolicyRevision: entry.revision,
		Operation: "enable_sublet", Status: "pending",
		BeforeJSON:  mustJSON(map[string]any{"order": entry.ExternalID}),
		DesiredJSON: "{}",
	}
	if claimed, err := e.claimAction(action); err != nil {
		return nil, err
	} else if !claimed {
		return nil, nil
	}
	if reason := recheckLeaseEntry(ctx, reader, entry, false, e.now().UnixMilli()); reason != "" {
		return e.finishAction(action, "expired", reason)
	}
	if ok, err := e.beginSend(action, entry); err != nil {
		return nil, err
	} else if !ok {
		return e.finishAction(action, "expired", "策略、授权或报价已失效")
	}
	receipt, err := writer.EnableSublet(ctx, platform.SubletRequest{
		OrderID:           entry.ExternalID,
		PricingMinPercent: subletPricingMinPercent,
		BeforeSubmit: func() error {
			return e.guardSubmit(ctx, reader, action, entry)
		},
	})
	return e.finishSubmission(ctx, reader, action, receipt, err, nil, nil)
}

// executeUrgeDelivery sends the automatic delivery reminder for a sublet
// order waiting on the previous renter, recording the attempt time so the
// configured interval is respected across rounds and manual clicks.
func (e *Executor) executeUrgeDelivery(ctx context.Context, acc *model.Account, reader platform.LeaseReader,
	writer platform.LeaseWriter, runID string, entry PlanEntry) (*model.LeaseAction, error) {

	action := &model.LeaseAction{
		ActionID: uuid.NewString(), RunID: runID,
		AccountID: acc.ID, ResourceKey: entry.ExternalID, ItemName: entry.ItemName, AssetID: entry.AssetID, PolicyRevision: entry.revision,
		Operation: "urge_delivery", Status: "pending",
		BeforeJSON:  mustJSON(map[string]any{"order": entry.ExternalID}),
		DesiredJSON: mustJSON(map[string]any{"urge": true}),
	}
	if claimed, err := e.claimAction(action); err != nil {
		return nil, err
	} else if !claimed {
		return nil, nil
	}
	urger, ok := writer.(platform.LeaseUrger)
	if !ok {
		return e.finishAction(action, "expired", "平台不支持催发货")
	}
	if reason := recheckLeaseEntry(ctx, reader, entry, false, e.now().UnixMilli()); reason != "" {
		return e.finishAction(action, "expired", reason)
	}
	if ok, err := e.beginSend(action, entry); err != nil {
		return nil, err
	} else if !ok {
		return e.finishAction(action, "expired", "策略、授权或报价已失效")
	}
	receipt, err := urger.UrgeDelivery(ctx, platform.UrgeDeliveryRequest{OrderID: entry.ExternalID})
	recordAttempt := func(a *model.LeaseAction) {
		if uerr := e.orm.UpdateLeaseTargetLastUrgeAt(a.AccountID, a.ResourceKey, e.now().UnixMilli()); uerr != nil && e.log != nil {
			e.log.Warn("lease: update last urge failed", "account_id", a.AccountID, "order_id", a.ResourceKey, "err", uerr)
		}
	}
	updated, finishErr := e.finishSubmission(ctx, reader, action, receipt, err, nil, recordAttempt)
	if finishErr == nil && updated != nil && (updated.Status == "rejected" || updated.Status == "unknown") {
		recordAttempt(updated)
	}
	return updated, finishErr
}

// confirmListingTarget marks the listing target as auto-listed once the new
// commodity is verified. The planner may have already inserted the listing
// target (keyed by commodity ID) while the action was awaiting confirmation;
// converting the obsolete asset row in place would then collide with the
// (account_id, kind, external_id) unique index, so mark the listing row
// instead and leave the asset row as an observation.
func (e *Executor) confirmListingTarget(a *model.LeaseAction, commodityID string) {
	targets, err := e.orm.FindLeaseTargetsByAccount(a.AccountID)
	if err != nil {
		return
	}
	var asset, listing *model.LeaseTarget
	for i := range targets {
		t := &targets[i]
		switch {
		case t.Kind == "listing" && t.ExternalID == commodityID:
			listing = t
		case t.Kind == "asset" && t.ExternalID == a.ResourceKey:
			asset = t
		}
	}
	if listing != nil {
		if listing.AutoListed && listing.AssetID != "" {
			return
		}
		listing.AutoListed = true
		if listing.AssetID == "" {
			listing.AssetID = a.ResourceKey
		}
		if err := e.orm.UpsertLeaseTarget(listing); err != nil && e.log != nil {
			e.log.Warn("lease: confirm listing target failed", "err", err)
		}
		return
	}
	if asset == nil {
		return
	}
	asset.Kind = "listing"
	asset.AutoListed = true
	asset.AssetID = a.ResourceKey
	asset.ExternalID = commodityID
	asset.CommodityID = commodityID
	asset.Channel = "lease"
	asset.PausedReason = ""
	if err := e.orm.UpdateLeaseTargetByID(asset); err != nil && e.log != nil {
		e.log.Warn("lease: confirm listing target failed", "err", err)
	}
}

// finishAction persists a terminal or unknown status.
func (e *Executor) finishAction(action *model.LeaseAction, status, reason string) (*model.LeaseAction, error) {
	action.Status = status
	action.Reason = reason
	if err := e.orm.UpdateLeaseAction(action); err != nil {
		return nil, err
	}
	if e.log != nil {
		e.log.Debug("lease: action finished", "operation", action.Operation, "key", action.ResourceKey,
			"name", action.ItemName, "status", action.Status, "reason", action.Reason)
	}
	return action, nil
}

// guardSubmit re-validates authorization, policy revision, entry state and
// context immediately before the platform request is sent.
func (e *Executor) guardSubmit(ctx context.Context, reader platform.LeaseReader, action *model.LeaseAction, entry PlanEntry) error {
	valid, err := e.authorized(action, entry)
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("策略、授权或报价已失效")
	}
	if reason := recheckLeaseEntry(ctx, reader, entry, false, e.now().UnixMilli()); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	return ctx.Err()
}

func receiptRejectReason(receipt platform.Receipt) string {
	if len(receipt.Items) > 0 && receipt.Items[0].Reason != "" {
		return receipt.Items[0].Reason
	}
	return "平台拒绝"
}

// finishSubmission maps a writer receipt to the action state and, when
// accepted, reconciles the action and persists the result.
func (e *Executor) finishSubmission(ctx context.Context, reader platform.LeaseReader, action *model.LeaseAction,
	receipt platform.Receipt, submitErr error,
	onAccepted, onConfirmed func(*model.LeaseAction)) (*model.LeaseAction, error) {
	if submitErr != nil {
		return e.finishAction(action, "unknown", "提交结果未知："+submitErr.Error())
	}
	switch receipt.Status {
	case platform.ReceiptRejected:
		updated, err := e.finishAction(action, "rejected", receiptRejectReason(receipt))
		if err != nil {
			return nil, err
		}
		if action.Operation == "reprice" && updated.Reason == platform.ZeroCDCustomPricingReason {
			if err := e.orm.PauseLeaseTarget(action.AccountID, action.ResourceKey, updated.Reason); err != nil {
				return nil, err
			}
		}
		return updated, nil
	case platform.ReceiptUnknown:
		return e.finishAction(action, "unknown", "平台未确认结果")
	}
	if receipt.ZeroCD != nil {
		var desired map[string]any
		if json.Unmarshal([]byte(action.DesiredJSON), &desired) == nil {
			desired["zeroCDPricingType"] = receipt.ZeroCD.PricingType
			desired["zeroCDMinCoefficient"] = receipt.ZeroCD.PricingMinPercent
			action.DesiredJSON = mustJSON(desired)
		}
	}
	if onAccepted != nil {
		onAccepted(action)
	}
	action.Status = "accepted"
	if err := e.orm.UpdateLeaseAction(action); err != nil {
		return nil, err
	}
	updated := e.reconcileAction(ctx, reader, action)
	if err := e.orm.UpdateLeaseAction(updated); err != nil {
		return nil, err
	}
	if e.log != nil {
		e.log.Debug("lease: action reconciled", "operation", action.Operation, "key", action.ResourceKey,
			"name", action.ItemName, "status", updated.Status, "reason", updated.Reason)
	}
	if updated.Status == "rejected" && updated.Reason == manualOverrideReason {
		if err := e.orm.PauseLeaseTarget(action.AccountID, updated.ResourceKey, manualOverrideReason); err != nil {
			return nil, err
		}
	}
	if updated.Status == "confirmed" && onConfirmed != nil {
		onConfirmed(updated)
	}
	return updated, nil
}

// ReconcilePending re-checks all unresolved actions for one account.
// Backoff: first recheck free, then 1/5/15 minutes between rechecks; more
// than 3 rechecks leave the action locked for manual review.
func (e *Executor) ReconcilePending(ctx context.Context, accountID uint) error {
	acc, err := e.account(accountID)
	if err != nil {
		return err
	}
	reader, err := e.readers(acc)
	if err != nil {
		return err
	}
	actions, err := e.orm.FindLeaseActionsByAccount(accountID, 0)
	if err != nil {
		return err
	}
	now := e.now()
	for i := range actions {
		a := &actions[i]
		switch a.Status {
		case "pending":
			if _, err := e.finishAction(a, "expired", "未发送的旧计划已失效"); err != nil {
				return err
			}
			continue
		case "sending", "accepted", "unknown":
		default:
			continue
		}
		if a.Attempts > model.LeaseMaxRecheckAttempts {
			continue // 已转人工，保持锁定
		}
		if a.Attempts > 0 && a.Attempts-1 < len(recheckDelays) {
			delay := recheckDelays[a.Attempts-1]
			if now.Sub(a.UpdatedAt) < delay {
				continue // 冷却中
			}
		}
		a.Attempts++
		updated := e.reconcileAction(ctx, reader, a)
		updated.Attempts = a.Attempts
		if updated.Status == "unknown" && a.Attempts > model.LeaseMaxRecheckAttempts {
			updated.Reason = "回查超限，转人工核对"
		}
		if err := e.orm.UpdateLeaseAction(updated); err != nil {
			return err
		}
		if e.log != nil {
			e.log.Debug("lease: reconcile", "operation", updated.Operation, "key", updated.ResourceKey,
				"status", updated.Status, "attempts", updated.Attempts, "reason", updated.Reason)
		}
		if updated.Status == "confirmed" {
			switch updated.Operation {
			case "list_asset":
				if updated.ReceiptCommodityID != "" {
					e.confirmListingTarget(updated, updated.ReceiptCommodityID)
				}
			default:
				e.recordConfirmedPrice(updated)
			}
		}
		if updated.Status == "rejected" && updated.Reason == manualOverrideReason {
			if err := e.orm.PauseLeaseTarget(accountID, updated.ResourceKey, manualOverrideReason); err != nil {
				return err
			}
		}
	}
	return nil
}

// reconcileAction re-checks one unresolved action by operation. It does
// not persist.
func (e *Executor) reconcileAction(ctx context.Context, reader platform.LeaseReader, a *model.LeaseAction) *model.LeaseAction {
	switch a.Operation {
	case "list_asset":
		return e.reconcileListAsset(ctx, reader, a)
	case "enable_sublet":
		return e.reconcileEnableSublet(ctx, reader, a)
	case "urge_delivery":
		return e.reconcileUrgeDelivery(a)
	default:
		return e.reconcileReprice(ctx, reader, a)
	}
}

func (e *Executor) reconcileUrgeDelivery(a *model.LeaseAction) *model.LeaseAction {
	if a.Status == "accepted" {
		a.Status = "confirmed"
		a.ConfirmedAt = e.now().UnixMilli()
		a.Reason = ""
		return a
	}
	a.Status = "unknown"
	a.Reason = "催发货结果未知，请先在悠悠核对"
	return a
}

func verifyZeroCD(ctx context.Context, reader platform.LeaseReader, state platform.LiveState,
	wantType, wantCoefficient *int64) bool {
	checker, ok := reader.(interface {
		RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error)
	})
	if !ok {
		return false
	}
	terms, err := checker.RepricePrecheckChannel(ctx, state.CommodityID, state.Channel)
	if err != nil || terms == nil || terms.ZeroCD == nil || terms.ZeroCD.Switch != 1 ||
		!terms.ZeroCD.HasPricingType || !terms.ZeroCD.HasMinCoefficient ||
		terms.ZeroCD.PricingType != 0 || terms.ZeroCD.PricingMinPercent <= 0 {
		return false
	}
	if wantType != nil && *wantType != terms.ZeroCD.PricingType {
		return false
	}
	if wantCoefficient != nil && *wantCoefficient != terms.ZeroCD.PricingMinPercent {
		return false
	}
	return true
}

func (e *Executor) reconcileReprice(ctx context.Context, reader platform.LeaseReader, a *model.LeaseAction) *model.LeaseAction {
	var before, desired struct {
		ZeroCD                 bool
		ZeroCDPricingType      *int64 `json:"zeroCDPricingType"`
		ZeroCDMinCoefficient   *int64 `json:"zeroCDMinCoefficient"`
		Short                  *int64 `json:"short"`
		Long, Deposit, MaxDays *int64
		CanSell                bool
		Channel                platform.LeaseChannel
	}
	_ = json.Unmarshal([]byte(a.BeforeJSON), &before)
	_ = json.Unmarshal([]byte(a.DesiredJSON), &desired)

	state, err := reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: a.ResourceKey})
	if err != nil || !state.Found || !state.SourceComplete || (a.AssetID != "" && (state.AssetID != a.AssetID || state.Channel != before.Channel)) {
		a.Status = "unknown"
		a.Reason = "回查未找到商品"
		return a
	}
	if desired.MaxDays == nil {
		desired.MaxDays = before.MaxDays
	}
	atTarget := termsMatch(state, before.Deposit, desired.MaxDays, before.CanSell)
	switch {
	case !atTarget && !termsMatch(state, before.Deposit, before.MaxDays, before.CanSell):
		a.Status, a.Reason = "rejected", manualOverrideReason
		return a
	case atTarget && desired.Short != nil && state.ShortDailyRent == *desired.Short && platform.SameOptionalInt64(state.LongDailyRent, desired.Long):
		if desired.ZeroCD && !verifyZeroCD(ctx, reader, state, desired.ZeroCDPricingType, desired.ZeroCDMinCoefficient) {
			a.Status, a.Reason = "unknown", "0CD 开关或定价系数尚未确认"
			return a
		}
		a.Reason = ""
		a.Status = "confirmed"
		a.ConfirmedAt = e.now().UnixMilli()
		return a
	case before.Short != nil && desired.Short != nil && (state.ShortDailyRent == *before.Short || state.ShortDailyRent == *desired.Short) && (platform.SameOptionalInt64(state.LongDailyRent, before.Long) || platform.SameOptionalInt64(state.LongDailyRent, desired.Long)):
		a.Status = "unknown"
		a.Reason = "平台价格尚未生效"
		if !atTarget {
			a.Reason = "平台租期尚未生效"
		}
		return a
	default:
		// 人工改价：标记拒绝；暂停由调用方以 PauseLeaseTarget 施加（保留
		// 目标的价格记忆与冷却状态）
		a.Status = "rejected"
		a.Reason = manualOverrideReason
		return a
	}
}

// manualOverrideReason marks an action rejected because the platform price
// no longer matches either the before or the desired value.
const manualOverrideReason = "检测到人工改价，暂停托管"

func (e *Executor) reconcileListAsset(ctx context.Context, reader platform.LeaseReader, a *model.LeaseAction) *model.LeaseAction {
	state, err := reader.Inspect(ctx, platform.TargetRef{Kind: "asset_listing", AssetID: a.ResourceKey})
	if err != nil || !state.Found || !state.SourceComplete || state.CommodityID == "" || state.AssetID != a.ResourceKey {
		// 挂单延迟出现：保持 unknown 退避再查
		a.Status = "unknown"
		a.Reason = "挂单尚未出现"
		return a
	}
	var desired struct {
		ZeroCD                        bool
		ZeroCDPricingType             *int64 `json:"zeroCDPricingType"`
		ZeroCDMinCoefficient          *int64 `json:"zeroCDMinCoefficient"`
		Short, Long, Deposit, MaxDays *int64
	}
	if json.Unmarshal([]byte(a.DesiredJSON), &desired) != nil || desired.Short == nil || state.ShortDailyRent != *desired.Short || !platform.SameOptionalInt64(state.LongDailyRent, desired.Long) || !termsMatch(state, desired.Deposit, desired.MaxDays, false) || state.Channel != platform.LeaseChannelNormal {
		a.Status, a.Reason = "unknown", "挂单条款尚未确认"
		return a
	}
	expected := a.ReceiptCommodityID
	if expected != "" && state.CommodityID != expected {
		a.Status = "unknown"
		a.Reason = "商品 ID 与资产不匹配，转人工核对"
		return a
	}
	if desired.ZeroCD && !verifyZeroCD(ctx, reader, state, desired.ZeroCDPricingType, desired.ZeroCDMinCoefficient) {
		a.Status, a.Reason = "unknown", "0CD 开关或定价系数尚未确认"
		return a
	}
	a.Status = "confirmed"
	a.ConfirmedAt = e.now().UnixMilli()
	a.ReceiptCommodityID = state.CommodityID
	a.Reason = ""
	return a
}

func (e *Executor) reconcileEnableSublet(ctx context.Context, reader platform.LeaseReader, a *model.LeaseAction) *model.LeaseAction {
	snap, err := reader.OrderSnapshot(ctx)
	if err != nil || !snap.Complete[platform.LeaseSourceLeasedOut] {
		a.Status = "unknown"
		a.Reason = "订单回查失败"
		return a
	}
	var order *platform.LeaseOrder
	for i := range snap.LeasedOut {
		if snap.LeasedOut[i].OrderID == a.ResourceKey {
			order = &snap.LeasedOut[i]
			break
		}
	}
	if order == nil {
		a.Status = "expired"
		a.Reason = "订单已终结"
		return a
	}
	if order.SubletEnabled != nil && *order.SubletEnabled {
		a.Status = "confirmed"
		a.ConfirmedAt = e.now().UnixMilli()
		return a
	}
	a.Status = "unknown"
	a.Reason = "订单开关尚未生效"
	return a
}

// recordConfirmedPrice updates the target's confirmed prices after a
// successful reprice confirmation.
func (e *Executor) recordConfirmedPrice(a *model.LeaseAction) {
	var desired struct {
		Short *int64 `json:"short"`
		Long  *int64 `json:"long"`
	}
	_ = json.Unmarshal([]byte(a.DesiredJSON), &desired)
	if desired.Short == nil {
		return
	}
	targets, err := e.orm.FindLeaseTargetsByAccount(a.AccountID)
	if err != nil {
		return
	}
	for i := range targets {
		t := &targets[i]
		if t.Kind != "listing" || t.ExternalID != a.ResourceKey {
			continue
		}
		nowMs := e.now().UnixMilli()
		t.LastConfirmedPrice = *desired.Short
		if desired.Long != nil {
			v := *desired.Long
			t.LastConfirmedLongPrice = &v
		}
		loc := policyLocation(nil)
		if policies, err := e.orm.FindLeasePoliciesByAccount(a.AccountID); err == nil {
			loc = policyLocation(accountPolicyOf(policies))
		}
		if t.FirstConfirmedPrice == 0 || t.FirstConfirmedAt < dayStartOf(nowMs, loc) {
			t.FirstConfirmedLongPrice = nil
			t.FirstConfirmedLongAt = 0
			t.FirstConfirmedPrice = *desired.Short
			t.FirstConfirmedAt = nowMs
			if desired.Long != nil {
				v := *desired.Long
				t.FirstConfirmedLongPrice = &v
				t.FirstConfirmedLongAt = nowMs
			}
		}
		t.LastPriceChangeAt = nowMs
		if err := e.orm.UpsertLeaseTarget(t); err != nil && e.log != nil {
			e.log.Warn("lease: update confirmed price failed", "err", err)
		}
		return
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func termsMatch(state platform.LiveState, deposit, days *int64, sell bool) bool {
	return (deposit == nil || *deposit == state.Deposit) && (days == nil || *days == state.MaxDays) && state.CanSell == sell
}

// claimAction creates the pending action row. A partial unique index rejects
// a second unresolved action for the same resource; callers skip that entry.
// Any other error must abort the round.
func (e *Executor) claimAction(action *model.LeaseAction) (bool, error) {
	err := e.orm.CreateLeaseAction(action)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, orm.ErrLeaseActionInFlight) {
		return false, nil
	}
	return false, err
}

func (e *Executor) beginSend(a *model.LeaseAction, entry PlanEntry) (bool, error) {
	if ok, err := e.authorized(a, entry); err != nil || !ok {
		return false, err
	}
	return e.orm.BeginLeaseSend(a)
}

func (e *Executor) authorized(a *model.LeaseAction, entry PlanEntry) (bool, error) {
	policies, err := e.orm.FindLeasePoliciesByAccount(a.AccountID)
	if err != nil {
		return false, err
	}
	p := accountPolicyOf(policies)
	if p == nil || p.Revision != a.PolicyRevision || !accountManaged(policies) {
		return false, nil
	}
	if entry.EnableZeroCD && !p.AuthEnableSublet {
		return false, nil
	}
	switch entry.Action {
	case "list_asset":
		if !p.AuthListNormal {
			return false, nil
		}
	case "enable_sublet":
		if !p.AuthEnableSublet {
			return false, nil
		}
	case "urge_delivery":
		// Automatic under managed mode; no extra permission bit.
	case "reprice":
		normalOK := entry.Channel == platform.LeaseChannelNormal && (p.AuthRepriceNormal || (entry.Expiring && p.AuthRepriceSublet))
		subletOK := entry.Channel == platform.LeaseChannelZeroCD && p.AuthRepriceSublet
		if entry.desiredMaxDays != nil && (!subletOK || !p.LongEnabled || p.MaxDays != *entry.desiredMaxDays) {
			return false, nil
		}
		if !normalOK && !subletOK {
			return false, nil
		}
	}
	if entry.Action != "enable_sublet" && entry.Action != "urge_delivery" {
		age := e.now().UnixMilli() - entry.QuotedAt
		if entry.QuotedAt <= 0 || age < 0 || age > DefaultPricingConfig().QuoteMaxAgeMs {
			return false, nil
		}
	}
	return true, nil
}

// recheckLeaseEntry performs the same read-only checks for live and simulated rounds.
func recheckLeaseEntry(ctx context.Context, reader platform.LeaseReader, entry PlanEntry, dryRun bool, nowMs int64) string {
	switch entry.Action {
	case "reprice":
		// 2. 发送前复查：现价必须仍是 before
		state, err := reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: entry.ExternalID})
		if err != nil || !state.Found || !state.SourceComplete {
			return "发送前复查失败或来源不完整"
		}
		if (entry.Expiring && !state.SoonDue) || state.ShortDailyRent != *entry.CurrentShortFen || !platform.SameOptionalInt64(state.LongDailyRent, entry.CurrentLongFen) || !termsMatch(state, entry.DepositFen, entry.MaxDays, entry.CanSell) || (entry.AssetID != "" && (state.AssetID != entry.AssetID || state.Channel != entry.Channel)) {
			return "状态已变化"
		}

	case "list_asset":
		// 发送前复查：资产仍在库存且无既有挂单
		inv, err := reader.Inspect(ctx, platform.TargetRef{Kind: "asset", AssetID: entry.ExternalID})
		if err != nil {
			return "库存复查失败：" + err.Error()
		}
		if !inv.Found || !inv.SourceComplete {
			return "资产不在库存或来源不完整"
		}
		it := inv.Inventory
		if it == nil || inventoryBlock(*it, dryRun, nowMs) != "" || it.AssetID != entry.ExternalID || it.TemplateID != entry.TemplateID {
			return "可租资格或资产信息已变化"
		}
		if it.MarkPrice <= 0 || it.MarkPrice != entry.ReferenceFen {
			return "参考售价已变化，请重新计算押金"
		}
		if entry.DepositRange == nil || entry.DepositFen == nil || *entry.DepositFen <= 0 || *entry.DepositFen < entry.DepositRange.MinFen || *entry.DepositFen > entry.DepositRange.MaxFen {
			return "押金不在策略区间"
		}
		dup, err := reader.Inspect(ctx, platform.TargetRef{Kind: "asset_listing", AssetID: entry.ExternalID})
		if err != nil {
			return "复查挂单失败"
		}
		if !dup.SourceComplete {
			return "挂单来源不完整，禁止上架"
		}
		if dup.Found {
			return "资产已有挂单，禁止重复上架"
		}

	case "enable_sublet":
		// 发送前复查：订单仍在可开启列表且仍在租，未开启
		snap, err := reader.OrderSnapshot(ctx)
		if err != nil {
			return "订单复查失败"
		}
		var order *platform.LeaseOrder
		for i := range snap.LeasedOut {
			if snap.LeasedOut[i].OrderID == entry.ExternalID {
				order = &snap.LeasedOut[i]
				break
			}
		}
		candidate := false
		for _, c := range snap.SubletCandidates {
			if c.OrderID == entry.ExternalID {
				if entry.AssetID != "" && c.AssetID != "" && c.AssetID != entry.AssetID {
					return "转租候选资产已变化"
				}
				candidate = true
				break
			}
		}
		if order != nil && order.PendingDelivery {
			return "订单待发货"
		}
		if order == nil || !candidate {
			return "资格已消失"
		}
		if entry.AssetID != "" && order.AssetID != "" && order.AssetID != entry.AssetID {
			return "在租资产已变化"
		}
		if entry.ExpiresAt > 0 && (order.ExpiresAt != entry.ExpiresAt || order.ExpiresAt <= snap.CollectedAt) {
			return "租期已变化或已结束"
		}
		if order.SubletEnabled != nil && *order.SubletEnabled {
			return "订单已开启转租"
		}
		if !snap.Complete[platform.LeaseSourceLeasedOut] || !snap.Complete[platform.LeaseSourceSublet] {
			return "快照不完整"
		}

	case "urge_delivery":
		snap, err := reader.OrderSnapshot(ctx)
		if err != nil {
			return "订单复查失败"
		}
		if !snap.Complete[platform.LeaseSourceLeasedOut] {
			return "订单来源不完整"
		}
		for _, o := range snap.LeasedOut {
			if o.OrderID != entry.ExternalID {
				continue
			}
			if !o.SubletPendingDelivery {
				return "订单当前不是待老租客发货状态"
			}
			return ""
		}
		return "订单不存在或已结束"

	default:
		return "未知操作"
	}
	return ""
}
