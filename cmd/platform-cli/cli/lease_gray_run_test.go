package cli

import (
	"context"
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

type grayUnderlyingWriter struct {
	platform.LeaseWriter
	calls int
}

func (w *grayUnderlyingWriter) Reprice(_ context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	if err := req.BeforeSubmit(); err != nil {
		return grayRefused(req.CommodityID, err.Error()), nil
	}
	w.calls++
	return platform.Receipt{Status: platform.ReceiptAccepted}, nil
}

func TestGrayManagedWriter_ExactTargetAndTerms(t *testing.T) {
	underlying := &grayUnderlyingWriter{}
	long := int64(399)
	state := platform.LiveState{Found: true, SourceComplete: true, CommodityID: "123", AssetID: "asset-1", Channel: platform.LeaseChannelNormal,
		ShortDailyRent: 423, LongDailyRent: &long, Deposit: 500000, MaxDays: 30}
	reader := &grayReader{states: []platform.LiveState{state}}
	w := grayManagedWriter{LeaseWriter: underlying, reader: reader, commodityID: "123", assetID: "asset-1",
		expectedShort: 423, desiredShort: 381, expectedLong: 399, desiredLong: 360}
	desiredLong := int64(360)
	req := platform.RepriceRequest{CommodityID: "123", DesiredShortFen: 381, DesiredLongFen: &desiredLong,
		Preserve: platform.RepriceTerms{CurrentShortFen: 423, CurrentLongFen: &long, DepositFen: 500000, MaxDays: 30}}
	if receipt, err := w.Reprice(context.Background(), req); err != nil || receipt.Status != platform.ReceiptAccepted || underlying.calls != 1 {
		t.Fatalf("expected one approved write: %+v %v calls=%d", receipt, err, underlying.calls)
	}
	req.DesiredShortFen = 380
	if receipt, err := w.Reprice(context.Background(), req); err != nil || receipt.Status != platform.ReceiptRejected || underlying.calls != 1 {
		t.Fatalf("changed plan must block write: %+v %v calls=%d", receipt, err, underlying.calls)
	}
	req.DesiredShortFen = 381
	reader.states[0].AssetID = "other-asset"
	if receipt, err := w.Reprice(context.Background(), req); err != nil || receipt.Status != platform.ReceiptRejected || underlying.calls != 1 {
		t.Fatalf("changed asset must block write: %+v %v calls=%d", receipt, err, underlying.calls)
	}
}

func TestValidGrayDecrease(t *testing.T) {
	if !validGrayDecrease(423, 381) || !validGrayDecrease(399, 360) || validGrayDecrease(423, 380) || validGrayDecrease(423, 424) || validGrayDecrease(0, 0) {
		t.Fatal("gray price delta guard failed")
	}
}
