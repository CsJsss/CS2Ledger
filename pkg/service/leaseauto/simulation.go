package leaseauto

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// Share one fresh order recheck across this read-only round. A failed
// read also applies to all candidates. Real submissions never use this cache.
type simulationChecks struct {
	platform.LeaseReader
	orders  func() (platform.LeaseSnapshot, error)
	inspect func(context.Context, platform.TargetRef) (platform.LiveState, error)
}

func (c simulationChecks) Inspect(ctx context.Context, ref platform.TargetRef) (platform.LiveState, error) {
	return c.inspect(ctx, ref)
}

func (c simulationChecks) OrderSnapshot(context.Context) (platform.LeaseSnapshot, error) {
	return c.orders()
}

// simulate stops at the last read. No writer, claim, price confirmation,
// artificial cooldown or simulated listing is created.
func (s *service) simulate(ctx context.Context, reader platform.LeaseReader, policy model.LeasePolicy, entries []PlanEntry, limit int) ([]model.LeaseAction, error) {
	pending, err := s.orm.UnresolvedLeaseActions(policy.AccountID)
	if err != nil {
		return nil, err
	}
	resources, assets := map[string]bool{}, map[string]bool{}
	for _, a := range pending {
		resources[a.ResourceKey] = true
		if a.AssetID != "" {
			assets[a.AssetID] = true
		}
	}
	var selected []PlanEntry
	var indices []int
	for i := range entries {
		e := &entries[i]
		switch e.Action {
		case "list_asset", "reprice", "enable_sublet", "urge_delivery":
		default:
			continue
		}
		if resources[e.ExternalID] || assets[e.AssetID] {
			e.Action, e.Reason = "none", "同一对象已有未决操作或已纳入本轮"
			continue
		}
		if len(selected) >= limit {
			e.Action, e.Reason = "none", "超过本轮模拟上限，下轮重新评估"
			continue
		}
		resources[e.ExternalID] = true
		if e.AssetID != "" {
			assets[e.AssetID] = true
		}
		selected = append(selected, *e)
		indices = append(indices, i)
	}
	inspect := reader.Inspect
	if provider, ok := reader.(interface {
		SimulationInspector() func(context.Context, platform.TargetRef) (platform.LiveState, error)
	}); ok {
		inspect = provider.SimulationInspector()
	}
	checks := simulationChecks{LeaseReader: reader, inspect: inspect, orders: sync.OnceValues(func() (platform.LeaseSnapshot, error) {
		return reader.OrderSnapshot(ctx)
	})}
	actions := previewActions(policy.AccountID, policy.Revision, selected)
	for i := range actions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entry := &entries[indices[i]]
		a := &actions[i]
		a.Status = "simulated"
		reason := recheckLeaseEntry(ctx, checks, *entry, true, s.executor.now().UnixMilli())
		if reason == "" && entry.Action == "reprice" {
			reason = simulateRepricePrecheck(ctx, reader, *entry)
		}
		if reason == "" && entry.Action != "enable_sublet" && entry.Action != "urge_delivery" {
			age := s.executor.now().UnixMilli() - entry.QuotedAt
			if entry.QuotedAt <= 0 || age < 0 || age > DefaultPricingConfig().QuoteMaxAgeMs {
				reason = "行情已失效"
			}
		}
		if reason != "" {
			a.Status, a.Reason = "simulation_blocked", reason
			entry.Action, entry.Reason = "none", "模拟未通过："+reason
		} else {
			a.Reason = "模拟通过，未提交"
			if (entry.Action == "list_asset" || entry.desiredMaxDays != nil) && entry.Reason != "" {
				a.Reason = "模拟通过，未提交。" + entry.Reason
			}
			if entry.Action == "enable_sublet" {
				a.Reason = "0CD 资格复查通过，未验证平台定价，未提交"
			}
			if entry.Action == "urge_delivery" {
				a.Reason = "催发货条件复查通过，未提交"
			}
			entry.Reason = a.Reason
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	current, err := s.orm.FindLeasePoliciesByAccount(policy.AccountID)
	if err != nil {
		return nil, err
	}
	p := accountPolicyOf(current)
	if p == nil || p.Mode != model.LeaseModeSimulation || !p.Enabled || p.ID != policy.ID || p.Revision != policy.Revision {
		return nil, errors.New("策略已变化，本轮模拟作废")
	}
	if len(actions) == 0 {
		actions = append(actions, model.LeaseAction{ActionID: uuid.NewString(), RunID: uuid.NewString(), AccountID: policy.AccountID, Operation: "simulation_round", Status: "simulated", ResourceKey: "—", PolicyRevision: policy.Revision, Reason: fmt.Sprintf("检查 %d 个对象，无可执行动作", len(entries))})
	}
	return actions, nil
}

func simulateRepricePrecheck(ctx context.Context, reader platform.LeaseReader, e PlanEntry) string {
	var terms *platform.RepriceTerms
	var err error
	switch pc := reader.(type) {
	case interface {
		RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error)
	}:
		terms, err = pc.RepricePrecheckChannel(ctx, e.ExternalID, e.Channel)
	case interface {
		RepricePrecheck(context.Context, string) (*platform.RepriceTerms, error)
	}:
		terms, err = pc.RepricePrecheck(ctx, e.ExternalID)
	default:
		return "平台不支持只读调价预检"
	}
	if err != nil || terms == nil {
		return "未取得调价预检条款"
	}
	if !terms.IsCanLease || e.CurrentShortFen == nil || terms.CurrentShortFen != *e.CurrentShortFen || !platform.SameOptionalInt64(terms.CurrentLongFen, e.CurrentLongFen) || e.DepositFen == nil || terms.DepositFen != *e.DepositFen || e.MaxDays == nil || terms.MaxDays != *e.MaxDays || e.CanSell != terms.CanSell {
		return "预检条款已变化"
	}
	if terms.CanSell && (terms.SellPriceFen == nil || *terms.SellPriceFen <= 0) {
		return "无法保留售价"
	}
	return ""
}
