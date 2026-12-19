package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

type grayReader struct {
	platform.LeaseReader
	states []platform.LiveState
	calls  int
}

func (r *grayReader) Inspect(_ context.Context, _ platform.TargetRef) (platform.LiveState, error) {
	i := r.calls
	r.calls++
	if i >= len(r.states) {
		i = len(r.states) - 1
	}
	return r.states[i], nil
}

type grayPrechecker struct{ terms *platform.RepriceTerms }

func (p grayPrechecker) RepricePrecheck(context.Context, string) (*platform.RepriceTerms, error) {
	return p.terms, nil
}

type grayWriter struct {
	platform.LeaseWriter
	calls int
	req   platform.RepriceRequest
}

func (w *grayWriter) Reprice(_ context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	w.calls++
	w.req = req
	if err := req.BeforeSubmit(); err != nil {
		return platform.Receipt{Status: platform.ReceiptRejected}, nil
	}
	return platform.Receipt{Status: platform.ReceiptAccepted}, nil
}

func TestGrayReprice_DryRunAndSingleWrite(t *testing.T) {
	comp := int64(0)
	terms := &platform.RepriceTerms{IsCanLease: true, CurrentShortFen: 424, DepositFen: 500000, MaxDays: 30, CompensationType: &comp}
	before := platform.LiveState{Found: true, SourceComplete: true, Kind: "listing", CommodityID: "123", AssetID: "asset", Channel: platform.LeaseChannelNormal, ShortDailyRent: 424, Deposit: 500000, MaxDays: 30}
	after := before
	after.ShortDailyRent = 423
	reader := &grayReader{states: []platform.LiveState{before, before, after}}
	writer := &grayWriter{}
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := grayReprice(context.Background(), cmd, reader, grayPrechecker{terms}, writer, "123", 424, 423, false); err != nil {
		t.Fatal(err)
	}
	if writer.calls != 0 || !strings.Contains(out.String(), "只读预检完成") {
		t.Fatalf("dry run wrote to platform: calls=%d output=%q", writer.calls, out.String())
	}
	reader.calls = 0
	if err := grayReprice(context.Background(), cmd, reader, grayPrechecker{terms}, writer, "123", 424, 423, true); err != nil {
		t.Fatal(err)
	}
	if writer.calls != 1 || !writer.req.StrictPreserve || writer.req.DesiredShortFen != 423 {
		t.Fatalf("unexpected write: calls=%d req=%+v", writer.calls, writer.req)
	}
}

func TestGrayReprice_RejectsWrongChannelOrTerms(t *testing.T) {
	comp := int64(0)
	terms := &platform.RepriceTerms{IsCanLease: true, CurrentShortFen: 424, DepositFen: 500000, MaxDays: 30, CompensationType: &comp}
	base := platform.LiveState{Found: true, SourceComplete: true, AssetID: "asset", Channel: platform.LeaseChannelNormal, ShortDailyRent: 424, Deposit: 500000, MaxDays: 30}
	for _, tc := range []struct {
		name  string
		state platform.LiveState
		terms platform.RepriceTerms
	}{
		{"sublet", func() platform.LiveState { x := base; x.Channel = platform.LeaseChannelZeroCD; return x }(), *terms},
		{"incomplete", func() platform.LiveState { x := base; x.SourceComplete = false; return x }(), *terms},
		{"stale rent", func() platform.LiveState { x := base; x.ShortDailyRent = 420; return x }(), *terms},
		{"missing compensation", base, func() platform.RepriceTerms { x := *terms; x.CompensationType = nil; return x }()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &grayWriter{}
			reader := &grayReader{states: []platform.LiveState{tc.state}}
			if err := grayReprice(context.Background(), &cobra.Command{}, reader, grayPrechecker{&tc.terms}, writer, "123", 424, 423, true); err == nil || writer.calls != 0 {
				t.Fatalf("expected no write, err=%v calls=%d", err, writer.calls)
			}
		})
	}
}

func TestZeroCDConfigMatches(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want int64
		ok   bool
	}{
		{`{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`, 90, true},
		{`{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":90}`, 90, true},
		{`{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"90.0"}`, 90, true},
		{`{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`, 95, false},
		{`{"zeroCDRentSwitch":1,"pricingType":1,"marketDynamicPricingMinCoefficient":"90"}`, 90, false},
		{`{"zeroCDRentSwitch":0,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`, 90, false},
		{`{"zeroCDRentSwitch":1,"pricingType":0}`, 90, false},
		{`{}`, 90, false},
		{``, 90, false},
		{`not json`, 90, false},
	} {
		if got := zeroCDConfigMatches(c.raw, c.want); got != c.ok {
			t.Fatalf("zeroCDConfigMatches(%q, %d) = %v, want %v", c.raw, c.want, got, c.ok)
		}
	}
}

func TestZeroCDReadbackDecision(t *testing.T) {
	valid := `{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`
	for _, c := range []struct {
		rentOK bool
		raw    string
		ok     bool
	}{
		{true, valid, true},
		{true, `{"zeroCDRentSwitch":0,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`, false},
		{true, `{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"95"}`, false},
		{true, ``, false},
		{false, valid, false},
	} {
		ok, reason := zeroCDReadbackDecision(c.rentOK, c.raw, 90)
		if ok != c.ok {
			t.Fatalf("zeroCDReadbackDecision(%v, %q) = (%v, %q), want ok=%v", c.rentOK, c.raw, ok, reason, c.ok)
		}
		if !c.ok && reason == "" {
			t.Fatalf("failed decision must carry a reason")
		}
	}
}

func TestGrayRepriceZeroCDUsesPrecheckCoefficient(t *testing.T) {
	comp := int64(0)
	terms := &platform.RepriceTerms{
		IsCanLease: true, CurrentShortFen: 424, DepositFen: 500000, MaxDays: 30, CompensationType: &comp,
		ZeroCD: &platform.ZeroCDTerms{Switch: 1, PricingType: 0, PricingMinPercent: 90, HasPricingType: true, HasMinCoefficient: true},
	}
	before := platform.LiveState{Found: true, SourceComplete: true, Kind: "listing", CommodityID: "123", AssetID: "asset", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 424, Deposit: 500000, MaxDays: 30}
	after := before
	after.ShortDailyRent = 423
	reader := &grayReader{states: []platform.LiveState{before, before, after}}
	writer := &grayWriter{}
	reader.calls = 0
	err := grayRepriceChannel(context.Background(), &cobra.Command{}, reader,
		func(context.Context, string) (*platform.RepriceTerms, error) { return terms, nil },
		func(context.Context, string) (string, error) {
			return `{"zeroCDRentSwitch":1,"pricingType":0,"marketDynamicPricingMinCoefficient":"90"}`, nil
		},
		writer, "123", platform.LeaseChannelZeroCD, 424, 423, true)
	if err != nil {
		t.Fatalf("grayRepriceChannel: %v", err)
	}
	if writer.calls != 1 || writer.req.ZeroCD == nil || writer.req.ZeroCD.PricingType != 0 || writer.req.ZeroCD.PricingMinPercent != 90 {
		t.Fatalf("zero-CD reprice must submit preserved coefficient: calls=%d req=%+v", writer.calls, writer.req)
	}
}

func TestGrayRepriceZeroCDRejectsUnparsedConfig(t *testing.T) {
	comp := int64(0)
	terms := &platform.RepriceTerms{
		IsCanLease: true, CurrentShortFen: 424, DepositFen: 500000, MaxDays: 30, CompensationType: &comp,
		ZeroCD: &platform.ZeroCDTerms{Switch: 1, PricingType: 0, PricingMinPercent: 0, HasPricingType: true},
	}
	state := platform.LiveState{Found: true, SourceComplete: true, Kind: "listing", CommodityID: "123", AssetID: "asset", Channel: platform.LeaseChannelZeroCD, ShortDailyRent: 424, Deposit: 500000, MaxDays: 30}
	writer := &grayWriter{}
	err := grayRepriceChannel(context.Background(), &cobra.Command{}, &grayReader{states: []platform.LiveState{state}},
		func(context.Context, string) (*platform.RepriceTerms, error) { return terms, nil }, nil,
		writer, "123", platform.LeaseChannelZeroCD, 424, 423, true)
	if err == nil || writer.calls != 0 {
		t.Fatalf("unparsed 0CD config must stop: err=%v calls=%d", err, writer.calls)
	}
}
