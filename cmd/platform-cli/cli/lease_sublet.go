package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/spf13/cobra"
)

var leaseSubletShapeCmd = &cobra.Command{
	Use:   "sublet-shape youpin <orderId>",
	Short: "Read-only field layout of one 0CD candidate",
	Args:  cobra.ExactArgs(2),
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
		probe, ok := client.(interface {
			LeaseSubletCandidateShape(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持 0CD 字段检查")
		}
		shape, err := probe.LeaseSubletCandidateShape(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

func init() { leaseCmd.AddCommand(leaseSubletShapeCmd) }

var leaseOrderShapeCmd = &cobra.Command{
	Use: "order-shape youpin <orderId>", Short: "Read-only field layout of one leased-out order",
	Args: cobra.ExactArgs(2),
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
		probe, ok := client.(interface {
			LeaseOrderShape(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持订单字段检查")
		}
		shape, err := probe.LeaseOrderShape(cmd.Context(), args[1])
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

func init() { leaseCmd.AddCommand(leaseOrderShapeCmd) }

var leaseSubletListingShapeCmd = &cobra.Command{
	Use: "sublet-listing-shape youpin <commodityId>", Short: "Read-only field layout of one 0CD listing",
	Args: cobra.ExactArgs(2),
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
		probe, ok := client.(interface {
			LeaseListingShape(context.Context, string, platform.LeaseChannel) (string, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持挂单字段检查")
		}
		shape, err := probe.LeaseListingShape(cmd.Context(), args[1], platform.LeaseChannelZeroCD)
		if err == nil {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), shape)
		}
		return err
	},
}

func init() { leaseCmd.AddCommand(leaseSubletListingShapeCmd) }

var leaseSubletPriceTestCmd = &cobra.Command{
	Use:   "sublet-pricetest youpin <commodityId>",
	Short: "Read-only 0CD listing terms precheck",
	Args:  cobra.ExactArgs(2),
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
		probe, ok := client.(interface {
			RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error)
		})
		if !ok {
			return fmt.Errorf("平台不支持 0CD 调价预检")
		}
		terms, err := probe.RepricePrecheckChannel(cmd.Context(), args[1], platform.LeaseChannelZeroCD)
		if err != nil {
			return err
		}
		if terms == nil {
			return fmt.Errorf("平台未返回挂单条款")
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "commodity=%s short=%d long=%s deposit=%d maxDays=%d canSell=%t compensation=%s\n", args[1], terms.CurrentShortFen, optionalLeaseNumber(terms.CurrentLongFen), terms.DepositFen, terms.MaxDays, terms.CanSell, optionalLeaseNumber(terms.CompensationType))
		return nil
	},
}

func init() { leaseCmd.AddCommand(leaseSubletPriceTestCmd) }

var subletExpected, subletNew int64
var subletExecute bool
var subletConfirm string

var leaseGraySubletRepriceCmd = &cobra.Command{
	Use:   "gray-sublet-reprice youpin <commodityId>",
	Short: "Guarded one-fen 0CD listing reprice test",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		if id, err := strconv.ParseUint(args[1], 10, 64); err != nil || id == 0 {
			return fmt.Errorf("商品 ID 无效")
		}
		if subletExpected <= 0 || subletNew <= 0 || (subletNew != subletExpected+1 && subletNew != subletExpected-1) {
			return fmt.Errorf("只允许短租改变 1 分")
		}
		if subletExecute && subletConfirm != args[1] {
			return fmt.Errorf("真实提交需 --confirm 匹配商品 ID")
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
			return fmt.Errorf("缺少租赁读取能力")
		}
		writer, ok := client.(platform.LeaseWriter)
		if !ok {
			return fmt.Errorf("缺少租赁写入能力")
		}
		prechecker, ok := client.(interface {
			RepricePrecheckChannel(context.Context, string, platform.LeaseChannel) (*platform.RepriceTerms, error)
		})
		if !ok {
			return fmt.Errorf("缺少 0CD 预检能力")
		}
		zeroProbe, ok := client.(interface {
			ZeroCDRentConfig(context.Context, string) (string, error)
		})
		if !ok {
			return fmt.Errorf("缺少 0CD 配置读取能力")
		}
		return grayRepriceChannel(cmd.Context(), cmd, reader, func(ctx context.Context, id string) (*platform.RepriceTerms, error) {
			return prechecker.RepricePrecheckChannel(ctx, id, platform.LeaseChannelZeroCD)
		}, zeroProbe.ZeroCDRentConfig, writer, args[1], platform.LeaseChannelZeroCD, subletExpected, subletNew, subletExecute)
	},
}

func init() {
	f := leaseGraySubletRepriceCmd.Flags()
	f.Int64Var(&subletExpected, "expected-current-fen", 0, "Expected current short daily rent")
	f.Int64Var(&subletNew, "new-short-fen", 0, "New short daily rent, one fen away")
	f.BoolVar(&subletExecute, "execute", false, "Submit one real platform write")
	f.StringVar(&subletConfirm, "confirm", "", "Repeat commodity ID")
	leaseCmd.AddCommand(leaseGraySubletRepriceCmd)
}

var subletOpenPercent int64
var subletOpenExecute bool
var subletOpenConfirm string
var subletOpenItemName string

var leaseGraySubletOpenCmd = &cobra.Command{
	Use:   "gray-sublet-open youpin <orderId>",
	Short: "Guarded single-order 0CD opening test",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "youpin" {
			return fmt.Errorf("仅支持 youpin")
		}
		if id, err := strconv.ParseUint(args[1], 10, 64); err != nil || id == 0 {
			return fmt.Errorf("订单 ID 无效")
		}
		if subletOpenPercent < 1 || subletOpenPercent > 100 {
			return fmt.Errorf("必须明确填写 1..100 的 --min-percent")
		}
		if subletOpenItemName == "" {
			return fmt.Errorf("必须提供 --item-name 与目标订单名称匹配")
		}
		if subletOpenExecute && subletOpenConfirm != args[1] {
			return fmt.Errorf("真实提交需 --confirm 匹配订单 ID")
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
			return fmt.Errorf("缺少租赁读取能力")
		}
		writer, ok := client.(platform.LeaseWriter)
		if !ok {
			return fmt.Errorf("缺少租赁写入能力")
		}
		orderID := args[1]
		var beforeListings map[string]bool
		matchedName := ""
		check := func() error {
			snap, err := reader.Snapshot(cmd.Context())
			if err != nil {
				return err
			}
			for _, source := range []platform.LeaseSource{platform.LeaseSourceLeasedOut, platform.LeaseSourceSublet, platform.LeaseSourceListings} {
				if !snap.Complete[source] {
					return fmt.Errorf("快照 %s 不完整", source)
				}
			}
			candidateFound, orderFound := false, false
			for _, c := range snap.SubletCandidates {
				if c.OrderID == orderID && strings.Contains(c.ItemName, subletOpenItemName) {
					candidateFound = true
					matchedName = c.ItemName
				}
			}
			for _, o := range snap.LeasedOut {
				if o.OrderID == orderID && strings.Contains(o.ItemName, subletOpenItemName) && !o.PendingDelivery && (o.SubletEnabled == nil || !*o.SubletEnabled) {
					orderFound = true
					if matchedName == "" {
						matchedName = o.ItemName
					}
				}
			}
			if !candidateFound || !orderFound {
				return fmt.Errorf("目标订单不在可开启列表或订单状态已变化")
			}
			if beforeListings == nil {
				beforeListings = make(map[string]bool)
				for _, l := range snap.Listings {
					beforeListings[l.CommodityID] = true
				}
			}
			return nil
		}
		if err := check(); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "只读预检通过: 订单=%s 名称=%s 自动定价最低比例=%d%%\n", orderID, matchedName, subletOpenPercent)
		if !subletOpenExecute {
			return nil
		}
		receipt, err := writer.EnableSublet(cmd.Context(), platform.SubletRequest{OrderID: orderID, PricingMinPercent: subletOpenPercent, BeforeSubmit: check})
		if err != nil {
			return fmt.Errorf("提交结果未知，勿重试，先查看悠悠: %w", err)
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "平台回执: %s %+v\n", receipt.Status, receipt.Items)
		if receipt.Status != platform.ReceiptAccepted {
			return fmt.Errorf("平台未明确受理，勿重试")
		}
		for i := 0; i < 3; i++ {
			if i > 0 {
				select {
				case <-cmd.Context().Done():
					return cmd.Context().Err()
				case <-time.After(2 * time.Second):
				}
			}
			snap, err := reader.Snapshot(cmd.Context())
			if err != nil || !snap.Complete[platform.LeaseSourceSublet] || !snap.Complete[platform.LeaseSourceListings] {
				continue
			}
			stillCandidate := false
			for _, c := range snap.SubletCandidates {
				if c.OrderID == orderID {
					stillCandidate = true
				}
			}
			orderEnabled := false
			for _, order := range snap.LeasedOut {
				if order.OrderID == orderID && order.SubletEnabled != nil && *order.SubletEnabled {
					orderEnabled = true
				}
			}
			if orderEnabled && !stillCandidate {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "回查确认订单 0CD 开关已开启: order=%s；新挂单价格仍需在悠悠页面核对\n", orderID)
				return nil
			}
			for _, l := range snap.Listings {
				if !stillCandidate && l.Channel == platform.LeaseChannelZeroCD && !beforeListings[l.CommodityID] && strings.Contains(l.ItemName, subletOpenItemName) {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "回查确认新 0CD 挂单: commodity=%s short=%d long=%s\n", l.CommodityID, l.ShortDailyRent, optionalLeaseNumber(l.LongDailyRent))
					return nil
				}
			}
		}
		return fmt.Errorf("平台受理但挂单尚未回查确认，勿重试；请在悠悠核对订单及实际租金")
	},
}

func init() {
	f := leaseGraySubletOpenCmd.Flags()
	f.Int64Var(&subletOpenPercent, "min-percent", 0, "Platform 0CD automatic pricing minimum percentage")
	f.StringVar(&subletOpenItemName, "item-name", "", "Item name substring of the target order (whitelist check)")
	f.BoolVar(&subletOpenExecute, "execute", false, "Submit one real platform write")
	f.StringVar(&subletOpenConfirm, "confirm", "", "Repeat order ID")
	leaseCmd.AddCommand(leaseGraySubletOpenCmd)
}
