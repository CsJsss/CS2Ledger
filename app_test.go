package main

import (
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

func TestLeaseAssetDisplayNameIncludesWear(t *testing.T) {
	item := model.InventoryItem{CS2Item: model.CS2Item{
		ItemName: "AK-47 | Redline", Exterior: "久经沙场", PaintWear: 0.23456789,
	}}
	if got, want := leaseAssetDisplayName(item), "AK-47 | Redline（久经沙场 0.23456789）"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := leaseAssetDisplayName(model.InventoryItem{CS2Item: model.CS2Item{MarketHashName: "AWP | Asiimov"}}); got != "AWP | Asiimov" {
		t.Fatalf("unexpected fallback %q", got)
	}
	if got := leaseAssetDisplayName(model.InventoryItem{CS2Item: model.CS2Item{ItemName: "AK-47 (久经沙场)", Exterior: "久经沙场", PaintWear: 0.2}}); got != "AK-47 (久经沙场)（0.20000000）" {
		t.Fatalf("exterior must not duplicate: %q", got)
	}
}
