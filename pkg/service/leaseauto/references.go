package leaseauto

import (
	"strings"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

const referenceMaxAge = 24 * time.Hour

// Capture prices during existing reads, including when the trend uses platform totals.
func (s *service) recordReferences(snap *platform.LeaseSnapshot) {
	if snap.CollectedAt <= 0 {
		return
	}
	latest := map[string]model.LeaseReferencePrice{}
	add := func(name string, price int64, source platform.LeaseSource) {
		name = strings.TrimSpace(name)
		if name == "" || price <= 0 {
			return
		}
		latest[name] = model.LeaseReferencePrice{
			Platform: model.LeasePricePlatformUUYP, ItemName: name,
			PriceFen: price, Source: string(source), ObservedAt: snap.CollectedAt,
		}
	}
	for _, v := range snap.Inventory {
		add(v.ItemName, v.MarkPrice, platform.LeaseSourceInventory)
	}
	for _, v := range snap.Listings {
		add(v.ItemName, v.ReferencePrice, platform.LeaseSourceListings)
	}
	if len(latest) == 0 {
		return
	}
	rows := make([]model.LeaseReferencePrice, 0, len(latest))
	for _, v := range latest {
		rows = append(rows, v)
	}
	if err := s.orm.SaveLeaseReferencePrices(rows); err != nil && s.log != nil {
		s.log.Warn("lease: save item prices failed", "err", err)
	}
}

func (s *service) recentReferences() referencePrices {
	refs := referencePrices{byItemName: map[string]int64{}}
	rows, err := s.orm.LeaseReferencePricesSince(model.LeasePricePlatformUUYP, s.now().Add(-referenceMaxAge).UnixMilli())
	if err != nil {
		if s.log != nil {
			s.log.Warn("lease: load item prices failed", "err", err)
		}
		return refs
	}
	for _, v := range rows {
		refs.byItemName[v.ItemName] = v.PriceFen
	}
	return refs
}

type referencePrices struct {
	byItemName   map[string]int64
	byMarketHash map[string]int64
}

func (refs referencePrices) resolve(o platform.LeaseOrder) int64 {
	if o.ReferencePrice > 0 {
		return o.ReferencePrice
	}
	if price := refs.byItemName[strings.TrimSpace(o.ItemName)]; price > 0 {
		return price
	}
	return refs.byMarketHash[strings.TrimSpace(o.MarketHashName)]
}

func (s *service) fallbackReferencePrices(orders []platform.LeaseOrder) referencePrices {
	refs := s.recentReferences()
	var names []string
	seen := map[string]bool{}
	for _, o := range orders {
		name := strings.TrimSpace(o.MarketHashName)
		if name == "" || seen[name] || refs.resolve(o) > 0 || o.PendingDelivery || o.SubletPendingDelivery {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return refs
	}
	prices, err := s.orm.LeaseMarketPrices(names)
	if err != nil {
		if s.log != nil {
			s.log.Warn("lease: market price lookup failed", "err", err)
		}
		return refs
	}
	refs.byMarketHash = prices
	return refs
}
