package leaseauto

import (
	"math"
	"strconv"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

func (s *service) ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error) {
	return s.orm.ListLeaseTrend(accountID)
}

func (s *service) recordTrend(accountID uint, snap *platform.LeaseSnapshot) {
	if !snap.Complete[platform.LeaseSourceLeasedOut] || snap.CollectedAt <= 0 {
		return
	}
	point := s.leaseTrendPoint(accountID, *snap)
	if err := s.orm.SaveLeaseTrend(&point); err != nil {
		snap.Errors = append(snap.Errors, "已租出趋势保存失败："+err.Error())
		if s.log != nil {
			s.log.Warn("lease: trend save failed", "account_id", accountID, "err", err)
		}
	}
}

// fallbackReferencePrices resolves reference value from the local Youpin
// market snapshot (goods_prices.yyyp_sell_price) when out/list omits it.
// It matches by Youpin template ID (goods_prices.yyyp_id).
func (s *service) fallbackReferencePrices(orders []platform.LeaseOrder) map[string]int64 {
	ids := make([]int, 0)
	seen := map[int]bool{}
	for _, o := range orders {
		if o.ReferencePrice > 0 || o.TemplateID == "" {
			continue
		}
		id, err := strconv.Atoi(o.TemplateID)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	prices, err := s.orm.FindGoodsPricesByYyypIDs(ids)
	if err != nil {
		if s.log != nil {
			s.log.Warn("lease: trend market price lookup failed", "err", err)
		}
		return nil
	}
	out := make(map[string]int64, len(prices))
	for _, p := range prices {
		if p.YyypSellPrice > 0 {
			out[strconv.Itoa(p.YyypID)] = int64(math.Round(p.YyypSellPrice * 100))
		}
	}
	return out
}

func (s *service) leaseTrendPoint(accountID uint, snap platform.LeaseSnapshot) model.LeaseTrendPoint {
	if snap.LeasedOutSummary != nil {
		return leaseTrendPointWithRefs(accountID, snap, nil)
	}
	return leaseTrendPointWithRefs(accountID, snap, s.fallbackReferencePrices(snap.LeasedOut))
}

func leaseTrendPoint(accountID uint, snap platform.LeaseSnapshot) model.LeaseTrendPoint {
	return leaseTrendPointWithRefs(accountID, snap, nil)
}

func leaseTrendPointWithRefs(accountID uint, snap platform.LeaseSnapshot, fallbackRefs map[string]int64) model.LeaseTrendPoint {
	point := model.LeaseTrendPoint{AccountID: accountID, Hour: snap.CollectedAt / time.Hour.Milliseconds(), CollectedAt: snap.CollectedAt}
	// Prefer the platform's own summary (out/list statisticsDataDesc): it
	// covers the full query and matches the Youpin app's daily rent/value.
	if s := snap.LeasedOutSummary; s != nil {
		point.Orders = s.Orders
		point.RentCount = s.Orders
		point.RentFen = s.RentFen
		point.ValueFen = s.ValueFen
		if s.ValueFen > 0 {
			point.ValueCount = s.Orders
			point.MatchedCount = s.Orders
			ratio := 1000 * float64(s.RentFen) / float64(s.ValueFen)
			point.Permille = &ratio
		}
		return point
	}
	var rent, value int64
	for _, o := range snap.LeasedOut {
		if o.PendingDelivery || o.SubletPendingDelivery {
			continue
		}
		ref := o.ReferencePrice
		if ref <= 0 && o.TemplateID != "" {
			ref = fallbackRefs[o.TemplateID]
		}
		point.Orders++
		if ref > 0 {
			point.ValueCount++
			point.ValueFen += ref
		}
		if o.DailyRentFen != nil {
			point.RentCount++
			point.RentFen += *o.DailyRentFen
			if ref > 0 {
				point.MatchedCount++
				rent += *o.DailyRentFen
				value += ref
			}
		}
	}
	if value > 0 {
		ratio := 1000 * float64(rent) / float64(value)
		point.Permille = &ratio
	}
	return point
}
