package leaseauto

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

// LeaseActiveOrder is one currently leased-out order in the current snapshot.
// Pending-delivery and sublet-pending orders are excluded.
type LeaseActiveOrder struct {
	OrderID       string
	AssetID       string
	TemplateID    string
	ItemName      string
	Category      string
	OrderStatus   string // 平台订单状态文案，例如 租赁中/白玩中/归还中
	SubletEnabled *bool  // 0CD 转租开关；nil = platform did not specify
	LeaseDays     int    // 订单租期（天），0 表示未知
	DailyRentFen  *int64 // nil = platform did not provide a contracted daily rent
	ReferenceFen  int64  // 0 = missing, including local market fallback
	ExpiresAt     int64  // unix ms, 0 = unknown
}

// LeaseActiveAnalysis describes the account's current leased-out orders.
// It is a point-in-time snapshot, not historical realized rental income.
type LeaseActiveAnalysis struct {
	AccountID       uint
	CollectedAt     int64
	Orders          []LeaseActiveOrder
	PendingExcluded int                         // pending-delivery / sublet-pending orders not counted
	PlatformSummary *platform.LeaseOrderSummary // Entire query, potentially including pending orders.
}

// GetLeaseActiveAnalysis reads the current leased-out order list and returns
// its per-order items for the income analysis tab. The source list must be
// complete; partial pagination is rejected instead of showing a partial ranking.
func (s *service) GetLeaseActiveAnalysis(ctx context.Context, accountID uint) (*LeaseActiveAnalysis, error) {
	lock := s.accountLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	acc, err := s.orm.FindAccountByID(accountID)
	if err != nil {
		return nil, fmt.Errorf("account not found: %w", err)
	}
	reader, err := s.readers(acc)
	if err != nil {
		return nil, err
	}
	snap, err := reader.OrderSnapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("lease order snapshot: %w", err)
	}
	if !snap.Complete[platform.LeaseSourceLeasedOut] {
		if len(snap.Errors) > 0 {
			return nil, fmt.Errorf("在租订单列表不完整: %s", strings.Join(snap.Errors, "；"))
		}
		return nil, errors.New("在租订单列表不完整")
	}

	refs := s.fallbackReferencePrices(snap.LeasedOut)
	out := &LeaseActiveAnalysis{
		AccountID:       accountID,
		PlatformSummary: snap.LeasedOutSummary,
		CollectedAt:     snap.CollectedAt,
		Orders:          make([]LeaseActiveOrder, 0, len(snap.LeasedOut)),
	}
	for _, o := range snap.LeasedOut {
		if o.PendingDelivery || o.SubletPendingDelivery {
			out.PendingExcluded++
			continue
		}
		name := strings.TrimSpace(o.ItemName)
		if name == "" {
			name = "未知饰品"
		}
		category := o.Category
		if category == "" {
			category = platform.LeaseCategory(name)
		}
		ref := refs.resolve(o)
		var rent *int64
		if o.DailyRentFen != nil {
			v := *o.DailyRentFen
			rent = &v
		}
		var subletEnabled *bool
		if o.SubletEnabled != nil {
			v := *o.SubletEnabled
			subletEnabled = &v
		}
		out.Orders = append(out.Orders, LeaseActiveOrder{
			OrderID:       o.OrderID,
			AssetID:       o.AssetID,
			TemplateID:    o.TemplateID,
			ItemName:      name,
			Category:      category,
			OrderStatus:   o.OrderStatus,
			SubletEnabled: subletEnabled,
			LeaseDays:     o.LeaseDays,
			DailyRentFen:  rent,
			ReferenceFen:  ref,
			ExpiresAt:     o.ExpiresAt,
		})
	}

	sort.SliceStable(out.Orders, func(i, j int) bool {
		a, b := out.Orders[i], out.Orders[j]
		ar, br := int64(-1), int64(-1)
		if a.DailyRentFen != nil {
			ar = *a.DailyRentFen
		}
		if b.DailyRentFen != nil {
			br = *b.DailyRentFen
		}
		if ar != br {
			return ar > br
		}
		if a.ReferenceFen != b.ReferenceFen {
			return a.ReferenceFen > b.ReferenceFen
		}
		if a.ItemName != b.ItemName {
			return a.ItemName < b.ItemName
		}
		return a.OrderID < b.OrderID
	})
	return out, nil
}
