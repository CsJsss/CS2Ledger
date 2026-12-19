package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

var leaseQuotesTemplate string
var leaseInspectRef string
var leaseInventoryName string
var leaseSubletName string
var grayExpectedFen int64
var grayNewFen int64
var grayConfirm string
var grayExecute bool

var leaseCmd = &cobra.Command{
	Use:   "lease",
	Short: "Lease automation probes and guarded writes",
	Long:  "Lease automation probes and guarded writes. Currently only YouPin (youpin) is supported.",
}

var leaseSnapshotCmd = &cobra.Command{
	Use:       "snapshot <platform>",
	Short:     "Read-only lease automation snapshot (no market writes)",
	Args:      cobra.ExactArgs(1),
	ValidArgs: []string{"youpin"},
	RunE:      runLeaseSnapshot,
}

var leasePriceTestCmd = &cobra.Command{
	Use:       "pricetest <platform> <commodityId>",
	Short:     "Read-only reprice precheck: prints current platform terms",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"youpin"},
	RunE:      runLeasePriceTest,
}

var leaseCompensationShapeCmd = &cobra.Command{
	Use:       "compensation-shape youpin <commodityId>",
	Short:     "Read-only field layout of compensation options, without response values",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"youpin"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		token, err := resolveToken(cmd, args[0])
		if err != nil {
			return err
		}
		client, err := createClient(args[0], token)
		if err != nil {
			return err
		}
		reader, ok := client.(interface {
			RepriceCompensationShape(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持赔付选项预检")
		}
		shape, err := reader.RepriceCompensationShape(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

var leaseCompensationLabelsCmd = &cobra.Command{
	Use:       "compensation-labels youpin <commodityId>",
	Short:     "Read-only compensation option names and numeric codes",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"youpin"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		token, err := resolveToken(cmd, args[0])
		if err != nil {
			return err
		}
		client, err := createClient(args[0], token)
		if err != nil {
			return err
		}
		reader, ok := client.(interface {
			RepriceCompensationLabels(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持赔付选项预检")
		}
		labels, err := reader.RepriceCompensationLabels(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), labels)
		}
		return err
	},
}

var leaseInventoryShapeCmd = &cobra.Command{
	Use:       "inventory-shape youpin <assetId>",
	Short:     "Read-only inventory field layout for one asset",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"youpin"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		token, err := resolveToken(cmd, args[0])
		if err != nil {
			return err
		}
		client, err := createClient(args[0], token)
		if err != nil {
			return err
		}
		reader, ok := client.(interface {
			LeaseInventoryAssetShape(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持库存字段检查")
		}
		shape, err := reader.LeaseInventoryAssetShape(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

var leaseGrayRepriceCmd = &cobra.Command{
	Use:       "gray-reprice youpin <commodityId>",
	Short:     "Single-listing live reprice probe (dry run unless explicitly confirmed)",
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"youpin"},
	RunE:      runLeaseGrayReprice,
}

type leasePrechecker interface {
	RepricePrecheck(context.Context, string) (*platform.RepriceTerms, error)
}

func runLeaseGrayReprice(cmd *cobra.Command, args []string) error {
	if args[0] != "youpin" {
		return fmt.Errorf("灰度调价仅支持 youpin")
	}
	if _, err := strconv.ParseUint(args[1], 10, 64); err != nil || args[1] == "0" {
		return fmt.Errorf("商品 ID 必须为正整数")
	}
	if !cmd.Flags().Changed("expected-current-fen") || !cmd.Flags().Changed("new-short-fen") || grayExpectedFen <= 0 || grayNewFen <= 0 {
		return fmt.Errorf("必须明确填写正数 --expected-current-fen 和 --new-short-fen")
	}
	if grayNewFen != grayExpectedFen+1 && grayNewFen != grayExpectedFen-1 {
		return fmt.Errorf("灰度探针只允许日租金变动 1 分")
	}
	if grayExecute && grayConfirm != args[1] {
		return fmt.Errorf("真实提交需要 --confirm 与商品 ID 完全一致")
	}
	token, err := resolveToken(cmd, args[0])
	if err != nil {
		return err
	}
	client, err := createClient(args[0], token)
	if err != nil {
		return err
	}
	reader, ok := client.(platform.LeaseReader)
	if !ok {
		return fmt.Errorf("平台不支持租赁回查")
	}
	prechecker, ok := client.(leasePrechecker)
	if !ok {
		return fmt.Errorf("平台不支持租赁调价预检")
	}
	writer, ok := client.(platform.LeaseWriter)
	if !ok {
		return fmt.Errorf("平台不支持租赁调价")
	}
	return grayReprice(cmd.Context(), cmd, reader, prechecker, writer, args[1], grayExpectedFen, grayNewFen, grayExecute)
}

func grayReprice(ctx context.Context, cmd *cobra.Command, reader platform.LeaseReader, prechecker leasePrechecker, writer platform.LeaseWriter, commodityID string, expectedFen, newFen int64, execute bool) error {
	return grayRepriceChannel(ctx, cmd, reader, prechecker.RepricePrecheck, nil, writer, commodityID, platform.LeaseChannelNormal, expectedFen, newFen, execute)
}

func grayRepriceChannel(ctx context.Context, cmd *cobra.Command, reader platform.LeaseReader, precheck func(context.Context, string) (*platform.RepriceTerms, error), zeroProbe func(context.Context, string) (string, error), writer platform.LeaseWriter, commodityID string, channel platform.LeaseChannel, expectedFen, newFen int64, execute bool) error {
	state, err := reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: commodityID})
	if err != nil || !state.SourceComplete || !state.Found || state.CommodityID != commodityID || state.Channel != channel || state.ShortDailyRent != expectedFen || state.AssetID == "" {
		return fmt.Errorf("挂单回查不完整或商品、渠道、当前租金与预期不符: state=%+v err=%v", state, err)
	}
	terms, err := precheck(ctx, commodityID)
	if err != nil || terms == nil {
		return fmt.Errorf("调价预检失败: %v", err)
	}
	if !terms.IsCanLease || terms.CurrentShortFen != expectedFen || !platform.SameOptionalInt64(terms.CurrentLongFen, state.LongDailyRent) || terms.DepositFen != state.Deposit || terms.MaxDays != state.MaxDays || terms.CanSell != state.CanSell || terms.CompensationType == nil || (terms.CanSell && (terms.SellPriceFen == nil || *terms.SellPriceFen <= 0)) {
		return fmt.Errorf("预检条款与挂单不一致或关键条款缺失，已停止")
	}
	var zeroCD *platform.ListZeroCDConfig
	if channel == platform.LeaseChannelZeroCD {
		if terms.ZeroCD == nil || terms.ZeroCD.Switch != 1 ||
			!terms.ZeroCD.HasPricingType || !terms.ZeroCD.HasMinCoefficient ||
			terms.ZeroCD.PricingType != 0 || terms.ZeroCD.PricingMinPercent <= 0 {
			return fmt.Errorf("0CD 条款缺失、未开启或配置无法解析，已停止")
		}
		zeroCD = &platform.ListZeroCDConfig{PricingType: 0, PricingMinPercent: terms.ZeroCD.PricingMinPercent}
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "商品 %s，资产 %s，渠道 %s，当前 %d 分/天，目标 %d 分/天，押金 %d 分，最长 %d 天，出售 %v，赔付 %d\n", commodityID, state.AssetID, channel, expectedFen, newFen, terms.DepositFen, terms.MaxDays, terms.CanSell, *terms.CompensationType)
	if !execute {
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "只读预检完成。确认平台挂单和条款后，加 --execute --confirm <商品ID> 才会提交一次。")
		return nil
	}
	receipt, err := writer.Reprice(ctx, platform.RepriceRequest{ZeroCD: zeroCD, CommodityID: commodityID, Channel: channel, DesiredShortFen: newFen, Preserve: *terms, StrictPreserve: true,
		BeforeSubmit: func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			latest, err := reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: commodityID})
			if err != nil || !latest.SourceComplete || !latest.Found || latest.CommodityID != commodityID || latest.AssetID != state.AssetID || latest.Channel != channel || latest.ShortDailyRent != expectedFen || !platform.SameOptionalInt64(latest.LongDailyRent, state.LongDailyRent) || latest.Deposit != state.Deposit || latest.MaxDays != state.MaxDays || latest.CanSell != state.CanSell {
				return fmt.Errorf("提交前挂单状态已变化或回查不完整: %v", err)
			}
			return nil
		},
	})
	if err != nil {
		return fmt.Errorf("提交结果未知，不要重试，先到平台核对挂单: %w", err)
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "提交回执: %s %+v\n", receipt.Status, receipt.Items)
	if receipt.Status != platform.ReceiptAccepted {
		return fmt.Errorf("平台未明确受理，不要重试，先到平台核对挂单")
	}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		got, err := reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: commodityID})
		if err == nil && got.SourceComplete && got.Found && got.AssetID == state.AssetID && got.Channel == channel && got.ShortDailyRent == newFen && platform.SameOptionalInt64(got.LongDailyRent, state.LongDailyRent) && got.Deposit == state.Deposit && got.MaxDays == state.MaxDays && got.CanSell == state.CanSell {
			zeroCDOK := true
			zeroCDReason := ""
			if channel == platform.LeaseChannelZeroCD && zeroProbe != nil {
				raw, perr := zeroProbe(ctx, commodityID)
				zeroCDOK, zeroCDReason = zeroCDReadbackDecision(true, raw, zeroCD.PricingMinPercent)
				if perr != nil {
					zeroCDOK, zeroCDReason = false, perr.Error()
				}
			}
			if !zeroCDOK {
				return fmt.Errorf("平台受理且租金已更新，但 0CD 未确认开启，勿重试，请在悠悠核对: %s", zeroCDReason)
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "回查确认成功：租金已更新，0CD 保持开启，挂单身份和关键条款未变。请再到悠悠页面核对售价、赔付与长租价。")
			return nil
		}
	}
	return fmt.Errorf("平台受理但回查未确认，不要重试，先到悠悠页面核对挂单")
}

func optionalLeaseNumber(n *int64) string {
	if n == nil {
		return "missing"
	}
	return fmt.Sprint(*n)
}

func runLeasePriceTest(cmd *cobra.Command, args []string) error {
	token, err := resolveToken(cmd, args[0])
	if err != nil {
		return err
	}
	client, err := createClient(args[0], token)
	if err != nil {
		return err
	}
	pc, ok := client.(leasePrechecker)
	if !ok {
		return fmt.Errorf("平台 %s 不支持调价预检", args[0])
	}
	terms, err := pc.RepricePrecheck(cmd.Context(), args[1])
	if err != nil {
		return err
	}
	if terms == nil {
		return fmt.Errorf("预检未返回商品 %s 的条款", args[1])
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(w, "FIELD\tVALUE\n")
	_, _ = fmt.Fprintf(w, "DepositFen\t%d\n", terms.DepositFen)
	_, _ = fmt.Fprintf(w, "MaxDays\t%d\n", terms.MaxDays)
	_, _ = fmt.Fprintf(w, "CanSell\t%v\n", terms.CanSell)
	_, _ = fmt.Fprintf(w, "SellPriceFen\t%v\n", optionalLeaseNumber(terms.SellPriceFen))
	_, _ = fmt.Fprintf(w, "CompensationType\t%v\n", optionalLeaseNumber(terms.CompensationType))
	_, _ = fmt.Fprintf(w, "IsCanLease\t%v\n", terms.IsCanLease)
	_, _ = fmt.Fprintf(w, "CurrentLongFen\t%v\n", optionalLeaseNumber(terms.CurrentLongFen))
	_, _ = fmt.Fprintf(w, "CurrentShortFen\t%d\n", terms.CurrentShortFen)
	return w.Flush()
}

func init() {
	leaseGrayRepriceCmd.Flags().Int64Var(&grayExpectedFen, "expected-current-fen", 0, "Current short rent in fen, must match platform")
	leaseGrayRepriceCmd.Flags().Int64Var(&grayNewFen, "new-short-fen", 0, "New short rent in fen, exactly 1 fen difference")
	leaseGrayRepriceCmd.Flags().BoolVar(&grayExecute, "execute", false, "Submit one real price change")
	leaseGrayRepriceCmd.Flags().StringVar(&grayConfirm, "confirm", "", "Repeat commodity ID to confirm real submission")
	leaseSnapshotCmd.Flags().StringVar(&leaseQuotesTemplate, "quotes", "", "Template ID to fetch market lease quotes for")
	leaseSnapshotCmd.Flags().StringVar(&leaseInspectRef, "inspect", "", "Targeted re-query: <kind>:<id> (listing|order|asset)")
	leaseSnapshotCmd.Flags().StringVar(&leaseInventoryName, "inventory-name", "", "Show matching inventory items and their live lease state")
	leaseSnapshotCmd.Flags().StringVar(&leaseSubletName, "sublet-name", "", "Show matching 0CD candidates, orders and listings")
	leaseCmd.AddCommand(leaseSnapshotCmd)
	leaseCmd.AddCommand(leasePriceTestCmd)
	leaseCmd.AddCommand(leaseCompensationShapeCmd)
	leaseCmd.AddCommand(leaseCompensationLabelsCmd)
	leaseCmd.AddCommand(leaseInventoryShapeCmd)
	leaseCmd.AddCommand(leaseGrayRepriceCmd)
}

func runLeaseSnapshot(cmd *cobra.Command, args []string) error {
	platformName := args[0]
	token, err := resolveToken(cmd, platformName)
	if err != nil {
		return err
	}
	client, err := createClient(platformName, token)
	if err != nil {
		return err
	}
	reader, ok := client.(platform.LeaseReader)
	if !ok {
		return fmt.Errorf("平台 %s 不支持租赁自动化", platformName)
	}
	ctx := cmd.Context()

	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	if leaseInspectRef != "" {
		kind, id, ok2 := strings.Cut(leaseInspectRef, ":")
		if !ok2 {
			return fmt.Errorf("--inspect 需要 <kind>:<id> 格式")
		}
		ref := platform.TargetRef{Kind: kind}
		switch kind {
		case "listing":
			ref.CommodityID = id
		case "order":
			ref.OrderID = id
		case "asset":
			ref.AssetID = id
		default:
			return fmt.Errorf("未知 inspect 类型 %q", kind)
		}
		state, err := reader.Inspect(ctx, ref)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(w, "FOUND\tKIND\tCOMMODITY\tORDER\tASSET\tEXPIRES\tSHORT\tLONG\tDEPOSIT\tMAX_DAYS\tCAN_SELL\tCHANNEL\tCOMPLETE\n")
		_, _ = fmt.Fprintf(w, "%v\t%s\t%s\t%s\t%s\t%d\t%d\t%v\t%d\t%d\t%v\t%s\t%v\n",
			state.Found, state.Kind, state.CommodityID, state.OrderID, state.AssetID,
			state.ExpiresAt, state.ShortDailyRent, optionalLeaseNumber(state.LongDailyRent), state.Deposit, state.MaxDays, state.CanSell, state.Channel, state.SourceComplete)
		if state.Inventory != nil {
			it := state.Inventory
			_, _ = fmt.Fprintf(w, "MARK_FEN\t%d\n", it.MarkPrice)
			if d := it.DepositRange; d != nil {
				_, _ = fmt.Fprintf(w, "DEPOSIT_FEN\tmin=%d\tmax=%d\tstep=%d\torigin=%d\n", d.MinFen, d.MaxFen, d.StepFen, d.OriginFen)
			} else {
				_, _ = fmt.Fprintln(w, "DEPOSIT_FEN\tmissing")
			}
		}
		return w.Flush()
	}

	snap, err := reader.Snapshot(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(w, "COLLECTED_AT\t%d\n", snap.CollectedAt)
	_, _ = fmt.Fprintf(w, "SOURCE\tCOUNT\tCOMPLETE\n")
	_, _ = fmt.Fprintf(w, "inventory\t%d\t%v\n", len(snap.Inventory), snap.Complete[platform.LeaseSourceInventory])
	_, _ = fmt.Fprintf(w, "leased_out\t%d\t%v\n", len(snap.LeasedOut), snap.Complete[platform.LeaseSourceLeasedOut])
	_, _ = fmt.Fprintf(w, "sublet\t%d\t%v\n", len(snap.SubletCandidates), snap.Complete[platform.LeaseSourceSublet])
	_, _ = fmt.Fprintf(w, "listings\t%d\t%v\n", len(snap.Listings), snap.Complete[platform.LeaseSourceListings])
	zeroCount := 0
	for _, listing := range snap.Listings {
		if listing.Channel == platform.LeaseChannelZeroCD {
			zeroCount++
		}
	}
	_, _ = fmt.Fprintf(w, "listings_0cd\t%d\t%v\n", zeroCount, snap.Complete[platform.LeaseSourceListings])
	for _, e := range snap.Errors {
		_, _ = fmt.Fprintf(w, "ERROR\t%s\n", e)
	}
	if leaseSubletName != "" {
		matches := func(name string) bool {
			for _, keyword := range strings.Split(leaseSubletName, ",") {
				if strings.Contains(name, strings.TrimSpace(keyword)) {
					return true
				}
			}
			return false
		}
		_, _ = fmt.Fprintln(w, "KIND\tNAME\tORDER_OR_COMMODITY\tASSET\tTEMPLATE\tSHORT_FEN\tLONG_FEN\tDEPOSIT_FEN\tMAX_DAYS\tENABLED")
		for _, candidate := range snap.SubletCandidates {
			if leaseSubletName == "*" {
				continue
			}
			if matches(candidate.ItemName) {
				_, _ = fmt.Fprintf(w, "candidate\t%s\t%s\t%s\t%s\t—\t—\t—\t—\t—\n", candidate.ItemName, candidate.OrderID, candidate.AssetID, candidate.TemplateID)
			}
		}
		for _, order := range snap.LeasedOut {
			if leaseSubletName == "*" {
				continue
			}
			if matches(order.ItemName) {
				enabled := "unknown"
				if order.SubletEnabled != nil {
					enabled = fmt.Sprint(*order.SubletEnabled)
				}
				_, _ = fmt.Fprintf(w, "order\t%s\t%s\t%s\t%s\t—\t—\t—\t—\t%s\n", order.ItemName, order.OrderID, order.AssetID, order.TemplateID, enabled)
			}
		}
		for _, listing := range snap.Listings {
			if listing.Channel == platform.LeaseChannelZeroCD && (leaseSubletName == "*" || matches(listing.ItemName)) {
				_, _ = fmt.Fprintf(w, "listing\t%s\t%s\t%s\t%s\t%d\t%s\t%d\t%d\t—\n", listing.ItemName, listing.CommodityID, listing.AssetID, listing.TemplateID, listing.ShortDailyRent, optionalLeaseNumber(listing.LongDailyRent), listing.Deposit, listing.MaxDays)
			}
		}
	}
	if leaseInventoryName != "" {
		_, _ = fmt.Fprintln(w, "ITEM\tASSET\tTEMPLATE\tMARK_FEN\tTRADABLE\tSTATUS\tLEASABLE\tLEASE_FLAG_MISSING\tDEPOSIT_RANGE\tLISTING\tORDER")
		for _, it := range snap.Inventory {
			if !strings.Contains(it.ItemName, leaseInventoryName) {
				continue
			}
			rangeText := "missing"
			if d := it.DepositRange; d != nil {
				rangeText = fmt.Sprintf("%d..%d step=%d", d.MinFen, d.MaxFen, d.StepFen)
			}
			listingID, orderID := "", ""
			for _, l := range snap.Listings {
				if l.AssetID == it.AssetID {
					listingID = l.CommodityID
				}
			}
			for _, o := range snap.LeasedOut {
				if o.AssetID == it.AssetID {
					orderID = o.OrderID
				}
			}
			_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%v\t%d\t%v\t%v\t%s\t%s\t%s\n", it.ItemName, it.AssetID, it.TemplateID, it.MarkPrice, it.Tradable, it.AssetStatus, it.Leasable, it.LeaseFlagMissing, rangeText, listingID, orderID)
		}
	}
	if leaseQuotesTemplate != "" {
		quotes, err := reader.Quotes(ctx, platform.QuoteKey{TemplateID: leaseQuotesTemplate})
		if err != nil {
			_, _ = fmt.Fprintf(w, "QUOTES_ERROR\t%v\n", err)
		} else {
			_, _ = fmt.Fprintf(w, "QUOTES\t%d\n", len(quotes))
			for _, q := range quotes {
				long := "nil"
				if q.LongDailyRent != nil {
					long = fmt.Sprintf("%d", *q.LongDailyRent)
				}
				_, _ = fmt.Fprintf(w, "QUOTE\t%s\t%s\tshort=%d\tlong=%s\tdeposit=%d\n",
					q.CommodityID, q.ItemName, q.ShortDailyRent, long, q.Deposit)
			}
		}
	}
	return w.Flush()
}
