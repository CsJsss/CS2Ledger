package leaseauto

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

func TestGetLeaseActiveAnalysis(t *testing.T) {
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{
		CollectedAt:      nowMs,
		LeasedOutSummary: &platform.LeaseOrderSummary{Orders: 5, RentFen: 1320, ValueFen: 60000},
		Complete:         map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true},
		LeasedOut: []platform.LeaseOrder{
			{OrderID: "o-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", OrderStatus: "租赁中", SubletEnabled: boolp(true), LeaseDays: 8, DailyRentFen: int64p(120), ReferencePrice: 12000, ExpiresAt: nowMs + 3600_000},
			{OrderID: "o-2", AssetID: "a-2", TemplateID: "42", MarketHashName: "Karambit", ItemName: "爪子刀（★） | 自动化", OrderStatus: "白玩中", SubletEnabled: boolp(false), DailyRentFen: int64p(200)},
			{OrderID: "o-3", AssetID: "a-3", ItemName: "待发货", OrderStatus: "待发货", DailyRentFen: int64p(500), PendingDelivery: true},
			{OrderID: "o-4", AssetID: "a-4", ItemName: "转交中", OrderStatus: "转交中", DailyRentFen: int64p(500), SubletPendingDelivery: true},
			{OrderID: "o-5", AssetID: "a-5", ItemName: "USP-S | Kill Confirmed", OrderStatus: "归还中", ReferencePrice: 5000},
		},
	}}
	svc, o, db := mkServiceDB(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	seedLeaseMarket(t, db, "Karambit", 100.5)
	got, err := svc.GetLeaseActiveAnalysis(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetLeaseActiveAnalysis: %v", err)
	}
	if got.AccountID != acc.ID || got.CollectedAt != nowMs || got.PendingExcluded != 2 {
		t.Fatalf("unexpected header: %+v", got)
	}
	if got.PlatformSummary == nil || *got.PlatformSummary != *reader.orderSnap.LeasedOutSummary {
		t.Fatalf("missing full platform totals: %+v", got.PlatformSummary)
	}
	if len(got.Orders) != 3 {
		t.Fatalf("expected 3 active orders, got %d: %+v", len(got.Orders), got.Orders)
	}
	// Sorted by daily rent descending; missing daily rent goes last.
	if got.Orders[0].OrderID != "o-2" || got.Orders[0].ReferenceFen != 10050 || got.Orders[0].Category != platform.LeaseCategoryKnife ||
		got.Orders[0].OrderStatus != "白玩中" || got.Orders[0].SubletEnabled == nil || *got.Orders[0].SubletEnabled {
		t.Fatalf("expected fallback reference, knife category, status and 0CD flag: %+v", got.Orders[0])
	}
	if got.Orders[1].OrderID != "o-1" || got.Orders[1].Category != platform.LeaseCategoryRifle ||
		got.Orders[1].LeaseDays != 8 || got.Orders[1].DailyRentFen == nil || *got.Orders[1].DailyRentFen != 120 ||
		got.Orders[1].OrderStatus != "租赁中" || got.Orders[1].SubletEnabled == nil || !*got.Orders[1].SubletEnabled {
		t.Fatalf("unexpected second order: %+v", got.Orders[1])
	}
	if got.Orders[2].OrderID != "o-5" || got.Orders[2].DailyRentFen != nil || got.Orders[2].Category != platform.LeaseCategoryUnknown ||
		got.Orders[2].OrderStatus != "归还中" || got.Orders[2].SubletEnabled != nil {
		t.Fatalf("expected nil daily rent, unknown category and unknown 0CD flag: %+v", got.Orders[2])
	}
	// Returned values must not alias the snapshot pointer.
	if got.Orders[0].DailyRentFen == nil || *reader.orderSnap.LeasedOut[1].DailyRentFen != 200 {
		t.Fatal("daily rent pointer mutated")
	}
	if got.Orders[0].SubletEnabled == nil || *reader.orderSnap.LeasedOut[1].SubletEnabled {
		t.Fatal("sublet enabled pointer aliased or mutated")
	}
}

func TestGetLeaseActiveAnalysisRejectsIncompleteSnapshot(t *testing.T) {
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete:    map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: false},
		Errors:      []string{"leased_out: boom"},
		LeasedOut:   []platform.LeaseOrder{{OrderID: "o-1", DailyRentFen: int64p(120)}},
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	if _, err := svc.GetLeaseActiveAnalysis(context.Background(), acc.ID); err == nil ||
		!strings.Contains(err.Error(), "在租订单列表不完整") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected incomplete error, got %v", err)
	}
}

func TestGetLeaseActiveAnalysisUnsupportedPlatform(t *testing.T) {
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{Complete: map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true}}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformBuff)
	if _, err := svc.GetLeaseActiveAnalysis(context.Background(), acc.ID); err == nil ||
		!strings.Contains(err.Error(), "平台不支持租赁自动化") {
		t.Fatalf("expected unsupported platform error, got %v", err)
	}
}

func TestActiveReferenceUsesMarketHashAndIgnoresRanking(t *testing.T) {
	const claw = "爪子刀（★） | 自由之手 (久经沙场)"
	const m9 = "M9 刺刀（★） | 黑色层压板 (久经沙场)"
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{
		Complete: map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true},
		LeasedOut: []platform.LeaseOrder{
			{OrderID: "1", MarketHashName: "★ Karambit | Freehand (Field-Tested)", ItemName: claw, DailyRentFen: int64p(324)},
			{OrderID: "2", MarketHashName: "★ M9 Bayonet | Black Laminate (Field-Tested)", ItemName: " " + m9 + " ", DailyRentFen: int64p(286)},
			{OrderID: "3", MarketHashName: "★ Karambit | Freehand (Field-Tested)", ItemName: claw, DailyRentFen: int64p(323)},
			{OrderID: "4", ItemName: "爪子刀（★） | 自由之手 (略有磨损)"},
			{OrderID: "5", ItemName: "仅排行榜"},
		},
	}}
	svc, o, db := mkServiceDB(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	seedLeaseMarket(t, db, "★ Karambit | Freehand (Field-Tested)", 3343.99)
	seedLeaseMarket(t, db, "★ M9 Bayonet | Black Laminate (Field-Tested)", 3243)
	if err := o.UpsertGoodsPrice(&model.GoodsPrice{GoodID: 3, Name: "仅排行榜", YyypSellPrice: 200}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetLeaseActiveAnalysis(t.Context(), acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"1": 334399, "2": 324300, "3": 334399, "4": 0, "5": 0}
	if len(got.Orders) != len(want) {
		t.Fatal(got.Orders)
	}
	for _, order := range got.Orders {
		if order.ReferenceFen != want[order.OrderID] {
			t.Errorf("order %s reference = %d", order.OrderID, order.ReferenceFen)
		}
	}
	point := svc.(*service).leaseTrendPoint(acc.ID, reader.orderSnap)
	if point.MatchedCount != 3 || point.ValueFen != 993098 {
		t.Fatalf("trend: %+v", point)
	}
}

func TestActiveAnalysisReusesYoupinPrices(t *testing.T) {
	const claw = "爪子刀（★） | 自由之手 (久经沙场)"
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{
		CollectedAt: nowMs, Complete: map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true},
		LeasedOut: []platform.LeaseOrder{{MarketHashName: "★ Karambit | Freehand (Field-Tested)", ItemName: claw, DailyRentFen: int64p(324)}, {ItemName: "挂单", DailyRentFen: int64p(286)}},
	}}
	svc, o, db := mkServiceDB(t, reader)
	seedLeaseMarket(t, db, "★ Karambit | Freehand (Field-Tested)", 2900)
	acc := mkAccount(o, platform.PlatformYoupin)
	if err := o.UpsertGoodsPrice(&model.GoodsPrice{GoodID: 1, Name: claw, YyypID: 5465, YyypSellPrice: 3343.99}); err != nil {
		t.Fatal(err)
	}
	s := svc.(*service)
	snap := platform.LeaseSnapshot{CollectedAt: nowMs, Complete: reader.orderSnap.Complete, LeasedOutSummary: &platform.LeaseOrderSummary{Orders: 2, ValueFen: 500000},
		Inventory: []platform.LeaseInventoryItem{{ItemName: claw, MarkPrice: 277000}, {ItemName: "挂单", MarkPrice: 111000}},
		Listings:  []platform.LeaseListing{{TemplateID: "109892", ItemName: "挂单", ReferencePrice: 183900}}}
	s.recordTrend(acc.ID, &snap)
	snap.CollectedAt--
	snap.Inventory[0].MarkPrice = 100
	s.recordReferences(&snap)
	got, err := s.GetLeaseActiveAnalysis(t.Context(), acc.ID)
	if err != nil || len(got.Orders) != 2 || got.Orders[0].ReferenceFen != 277000 || got.Orders[1].ReferenceFen != 183900 {
		t.Fatalf("cached prices: %+v %v", got, err)
	}
	s.now = func() time.Time { return time.UnixMilli(nowMs).Add(25 * time.Hour) }
	got, err = s.GetLeaseActiveAnalysis(t.Context(), acc.ID)
	if err != nil || got.Orders[0].ReferenceFen != 290000 || got.Orders[1].ReferenceFen != 0 {
		t.Fatalf("expired prices: %+v %v", got, err)
	}
}
