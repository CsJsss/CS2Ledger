package leaseauto

import (
	"context"
	"strings"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

func TestGetLeaseActiveAnalysis(t *testing.T) {
	reader := &mockReader{orderSnap: platform.LeaseSnapshot{
		CollectedAt: nowMs,
		Complete:    map[platform.LeaseSource]bool{platform.LeaseSourceLeasedOut: true},
		LeasedOut: []platform.LeaseOrder{
			{OrderID: "o-1", AssetID: "a-1", TemplateID: "tpl-1", ItemName: "AK-47 | Redline", OrderStatus: "租赁中", SubletEnabled: boolp(true), DailyRentFen: int64p(120), ReferencePrice: 12000, ExpiresAt: nowMs + 3600_000},
			{OrderID: "o-2", AssetID: "a-2", TemplateID: "42", ItemName: "爪子刀（★） | 自动化", OrderStatus: "白玩中", SubletEnabled: boolp(false), DailyRentFen: int64p(200)},
			{OrderID: "o-3", AssetID: "a-3", ItemName: "待发货", OrderStatus: "待发货", DailyRentFen: int64p(500), PendingDelivery: true},
			{OrderID: "o-4", AssetID: "a-4", ItemName: "转交中", OrderStatus: "转交中", DailyRentFen: int64p(500), SubletPendingDelivery: true},
			{OrderID: "o-5", AssetID: "a-5", ItemName: "USP-S | Kill Confirmed", OrderStatus: "归还中", ReferencePrice: 5000},
		},
	}}
	svc, o := mkService(t, reader)
	acc := mkAccount(o, platform.PlatformYoupin)
	if err := o.UpsertGoodsPrice(&model.GoodsPrice{
		GoodID: 1, VariantKey: "v1", Name: "爪子刀（★） | 自动化",
		YyypID: 42, YyypSellPrice: 100.5,
	}); err != nil {
		t.Fatalf("goods price: %v", err)
	}

	got, err := svc.GetLeaseActiveAnalysis(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetLeaseActiveAnalysis: %v", err)
	}
	if got.AccountID != acc.ID || got.CollectedAt != nowMs || got.PendingExcluded != 2 {
		t.Fatalf("unexpected header: %+v", got)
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
		got.Orders[1].DailyRentFen == nil || *got.Orders[1].DailyRentFen != 120 ||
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
