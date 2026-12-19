package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CsJsss/CS2Ledger/pkg/platform"
)

var grayListDB, grayListConfirm, grayListItemName string
var grayListMark, grayListShort, grayListLong, grayListDeposit, grayListDays, grayListComp int64
var grayListZeroPricingType, grayListZeroPercent int64
var grayListExecute bool

var leaseGrayListCmd = &cobra.Command{
	Use:   "gray-list youpin <accountId> <assetId>",
	Short: "Submit exactly one guarded normal lease listing and read it back",
	Args:  cobra.ExactArgs(3),
	RunE:  runLeaseGrayList,
}

func init() {
	f := leaseGrayListCmd.Flags()
	f.StringVar(&grayListDB, "db", "", "Private database copy under /tmp")
	f.Int64Var(&grayListMark, "expected-mark-fen", 0, "Expected reference price")
	f.Int64Var(&grayListShort, "short-fen", 0, "Exact short daily rent")
	f.Int64Var(&grayListLong, "long-fen", 0, "Exact long daily rent")
	f.Int64Var(&grayListDeposit, "deposit-fen", 0, "Exact deposit")
	f.Int64Var(&grayListDays, "max-days", 0, "Exact maximum lease days")
	f.Int64Var(&grayListComp, "compensation-type", 0, "Exact platform compensation code")
	f.Int64Var(&grayListZeroPricingType, "zero-cd-pricing-type", -1, "0CD pricing type (0 dynamic); -1 = plain listing")
	f.Int64Var(&grayListZeroPercent, "zero-cd-percent", 0, "0CD dynamic pricing minimum percent (1..100, required when pricing type is 0)")
	f.StringVar(&grayListItemName, "item-name", "", "Exact inventory item name of the target asset (whitelist check)")
	f.BoolVar(&grayListExecute, "execute", false, "Permit one real platform write")
	f.StringVar(&grayListConfirm, "confirm", "", "Repeat asset ID to confirm")
	leaseCmd.AddCommand(leaseGrayListCmd)
}

func runLeaseGrayList(cmd *cobra.Command, args []string) error {
	assetID := args[2]
	if args[0] != "youpin" || !grayListExecute || grayListConfirm != assetID {
		return fmt.Errorf("需要 youpin、--execute 和与资产 ID 相同的 --confirm")
	}
	accountID, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil || accountID == 0 {
		return fmt.Errorf("账号 ID 无效")
	}
	if _, err := strconv.ParseUint(assetID, 10, 64); err != nil {
		return fmt.Errorf("资产 ID 无效")
	}
	if grayListMark <= 0 || grayListShort <= 0 || grayListLong <= 0 || grayListLong > grayListShort || grayListDeposit <= 0 || grayListDays <= 0 || grayListComp <= 0 {
		return fmt.Errorf("上架条款无效")
	}
	if grayListItemName == "" {
		return fmt.Errorf("必须提供 --item-name 与库存名称精确匹配")
	}
	if grayListZeroPricingType != -1 && grayListZeroPricingType != 0 {
		return fmt.Errorf("--zero-cd-pricing-type 仅支持 0（动态定价）")
	}
	if grayListZeroPricingType == 0 && (grayListZeroPercent < 1 || grayListZeroPercent > 100) {
		return fmt.Errorf("动态定价必须提供 1..100 的 --zero-cd-percent")
	}
	dbPath, err := requirePrivateTempDB(grayListDB)
	if err != nil {
		return err
	}
	policy, err := loadGrayPlanPolicy(dbPath, uint(accountID))
	if err != nil {
		return err
	}
	if !policy.AuthListNormal {
		return fmt.Errorf("账号未授权普通出租上架")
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
		return fmt.Errorf("平台不支持租赁读取")
	}
	writer, ok := client.(platform.LeaseWriter)
	if !ok {
		return fmt.Errorf("平台不支持租赁写入")
	}
	check := func() error {
		entry, asset, err := planGrayAsset(cmd.Context(), reader, policy, assetID)
		if err != nil {
			return err
		}
		if asset.ItemName != grayListItemName || asset.MarkPrice != grayListMark || !asset.Tradable || asset.AssetStatus != 0 || !asset.Leasable || asset.LeaseFlagMissing {
			return fmt.Errorf("目标资产身份、价格或上架资格不符")
		}
		if entry.Action != "list_asset" || entry.SuggestedShortFen == nil || *entry.SuggestedShortFen != grayListShort || entry.SuggestedLongFen == nil || *entry.SuggestedLongFen != grayListLong || entry.DepositFen == nil || *entry.DepositFen != grayListDeposit || entry.MaxDays == nil || *entry.MaxDays != grayListDays || entry.CompensationType == nil || *entry.CompensationType != grayListComp {
			return fmt.Errorf("实时策略计划与上架白名单不符: %s %s", entry.Action, entry.Reason)
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	zeroCDFlag := grayListZeroPricingType >= 0
	zeroProbe, _ := client.(interface {
		ZeroCDRentConfig(context.Context, string) (string, error)
	})
	if zeroCDFlag && zeroProbe == nil {
		return fmt.Errorf("平台不支持 0CD 配置回查")
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "预检通过: 资产=%s 短租=%d 长租=%d 押金=%d 天数=%d 赔付=%d 0CD=%v\n", assetID, grayListShort, grayListLong, grayListDeposit, grayListDays, grayListComp, zeroCDFlag)
	listReq := platform.ListRequest{
		AssetID: assetID, ShortFen: grayListShort, LongFen: &grayListLong, DepositFen: grayListDeposit,
		MaxDays: grayListDays, CompensationType: &grayListComp, BeforeSubmit: check,
	}
	if zeroCDFlag {
		listReq.ZeroCD = &platform.ListZeroCDConfig{PricingType: grayListZeroPricingType, PricingMinPercent: grayListZeroPercent}
	}
	receipt, err := writer.ListAsset(cmd.Context(), listReq)
	if err != nil {
		return fmt.Errorf("提交结果未知，勿重试，先查看平台: %w", err)
	}
	commodityID := ""
	if len(receipt.Items) > 0 {
		commodityID = receipt.Items[0].NewCommodityID
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "平台回执: status=%s commodity=%s", receipt.Status, commodityID)
	if len(receipt.Items) > 0 {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), " reason=%s", receipt.Items[0].Reason)
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout())
	if receipt.Status == platform.ReceiptRejected {
		return fmt.Errorf("平台拒绝上架")
	}
	for i := 0; i < 3; i++ {
		if i > 0 {
			select {
			case <-cmd.Context().Done():
				return cmd.Context().Err()
			case <-time.After(2 * time.Second):
			}
		}
		state, err := reader.Inspect(cmd.Context(), platform.TargetRef{Kind: "asset_listing", AssetID: assetID})
		if err != nil {
			continue
		}
		if !state.Found || !state.SourceComplete {
			continue
		}
		if commodityID != "" && state.CommodityID != commodityID {
			return fmt.Errorf("回查发现其他商品 ID %s，需人工核对", state.CommodityID)
		}
		if state.Channel != platform.LeaseChannelNormal || state.AssetID != assetID || state.ShortDailyRent != grayListShort || state.LongDailyRent == nil || *state.LongDailyRent != grayListLong || state.Deposit != grayListDeposit || state.MaxDays != grayListDays || state.CanSell {
			return fmt.Errorf("回查条款与提交值不一致，商品 %s，需人工核对", state.CommodityID)
		}
		if zeroCDFlag {
			raw, err := zeroProbe.ZeroCDRentConfig(cmd.Context(), state.CommodityID)
			if err != nil || !zeroCDConfigMatches(raw, grayListZeroPercent) {
				return fmt.Errorf("上架已受理但新挂单 0CD 开关或系数未确认，勿重试，请在悠悠核对: %v", err)
			}
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "回查确认: commodity=%s asset=%s short=%d long=%d deposit=%d days=%d canSell=%t zeroCD=%v\n", state.CommodityID, state.AssetID, state.ShortDailyRent, *state.LongDailyRent, state.Deposit, state.MaxDays, state.CanSell, zeroCDFlag)
		return nil
	}
	return fmt.Errorf("尚未回查确认，勿重试，先查看平台")
}

// zeroCDConfigMatches verifies a zero-CD rent config row has switch on and
// dynamic pricing with the expected coefficient. Raw JSON is untrusted
// platform data; malformed input reads as off.
func zeroCDConfigMatches(raw string, wantCoefficient int64) bool {
	if wantCoefficient <= 0 {
		return false
	}
	var cfg struct {
		ZeroCDRentSwitch                   int64           `json:"zeroCDRentSwitch"`
		PricingType                        *int64          `json:"pricingType"`
		MarketDynamicPricingMinCoefficient json.RawMessage `json:"marketDynamicPricingMinCoefficient"`
	}
	if json.Unmarshal([]byte(raw), &cfg) != nil || cfg.ZeroCDRentSwitch != 1 || cfg.PricingType == nil || *cfg.PricingType != 0 {
		return false
	}
	var text string
	if err := json.Unmarshal(cfg.MarketDynamicPricingMinCoefficient, &text); err == nil {
		v, err := strconv.ParseFloat(text, 64)
		return err == nil && v == float64(wantCoefficient)
	}
	var number float64
	if err := json.Unmarshal(cfg.MarketDynamicPricingMinCoefficient, &number); err != nil {
		return false
	}
	return number == float64(wantCoefficient)
}

// zeroCDReadbackDecision merges the rent readback with the 0CD switch and
// pricing coefficient readback into one confirmation.
func zeroCDReadbackDecision(rentOK bool, zeroCDConfigRaw string, wantCoefficient int64) (bool, string) {
	if !rentOK {
		return false, "租金未确认"
	}
	if !zeroCDConfigMatches(zeroCDConfigRaw, wantCoefficient) {
		return false, "0CD 开关或定价系数未确认"
	}
	return true, ""
}
