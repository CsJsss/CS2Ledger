package cli

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/service/leaseauto"
)

var grayPlanDB string

var leaseGrayPlanCmd = &cobra.Command{
	Use:       "gray-plan youpin <accountId> <commodityId>",
	Short:     "Read-only single-listing managed plan using the account's saved pricing rules",
	Args:      cobra.ExactArgs(3),
	ValidArgs: []string{"youpin"},
	RunE:      runLeaseGrayPlan,
}

var leaseGrayListPlanCmd = &cobra.Command{
	Use:       "gray-list-plan youpin <accountId> <assetId>",
	Short:     "Read-only single-asset listing plan using the saved account policy",
	Args:      cobra.ExactArgs(3),
	ValidArgs: []string{"youpin"},
	RunE:      runLeaseGrayListPlan,
}

func init() {
	leaseGrayPlanCmd.Flags().StringVar(&grayPlanDB, "db", "", "Path to the app database (opened read-only)")
	leaseGrayListPlanCmd.Flags().StringVar(&grayPlanDB, "db", "", "Path to the app database (opened read-only)")
	leaseCmd.AddCommand(leaseGrayPlanCmd)
	leaseCmd.AddCommand(leaseGrayListPlanCmd)
}

func runLeaseGrayPlan(cmd *cobra.Command, args []string) error {
	if args[0] != "youpin" || grayPlanDB == "" {
		return fmt.Errorf("仅支持 youpin，且必须指定 --db")
	}
	id, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil || id == 0 {
		return fmt.Errorf("账号 ID 无效")
	}
	if _, err := strconv.ParseUint(args[2], 10, 64); err != nil {
		return fmt.Errorf("商品 ID 无效: %w", err)
	}
	policy, err := loadGrayPlanPolicy(grayPlanDB, uint(id))
	if err != nil {
		return err
	}
	if !policy.AuthRepriceNormal {
		return fmt.Errorf("账号未授权普通出租调价")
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
		return fmt.Errorf("平台不支持租赁快照")
	}
	return grayPlan(cmd.Context(), cmd, reader, policy, args[2])
}

func runLeaseGrayListPlan(cmd *cobra.Command, args []string) error {
	if args[0] != "youpin" || grayPlanDB == "" {
		return fmt.Errorf("仅支持 youpin，且必须指定 --db")
	}
	id, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil || id == 0 {
		return fmt.Errorf("账号 ID 无效")
	}
	if _, err := strconv.ParseUint(args[2], 10, 64); err != nil {
		return fmt.Errorf("资产 ID 无效")
	}
	policy, err := loadGrayPlanPolicy(grayPlanDB, uint(id))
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
		return fmt.Errorf("平台不支持租赁快照")
	}
	return grayListPlan(cmd.Context(), cmd, reader, policy, args[2])
}

// emptyMigrationsFS lets ORM open an existing database without applying
// migrations (used by read-only inspection commands).
type emptyMigrationsFS struct{}

func (emptyMigrationsFS) ReadDir(string) ([]fs.DirEntry, error) { return nil, nil }
func (emptyMigrationsFS) ReadFile(string) ([]byte, error)       { return nil, fs.ErrNotExist }

func loadGrayPlanPolicy(path string, accountID uint) (model.LeasePolicy, error) {
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro")
	if err != nil {
		return model.LeasePolicy{}, err
	}
	defer func() { _ = db.Close() }()
	o, _, err := orm.NewORM(db, emptyMigrationsFS{})
	if err != nil {
		return model.LeasePolicy{}, err
	}
	acc, err := o.FindAccountByID(accountID)
	if err != nil || acc == nil {
		return model.LeasePolicy{}, fmt.Errorf("账号不存在: %v", err)
	}
	if acc.Platform != platform.PlatformYoupin {
		return model.LeasePolicy{}, fmt.Errorf("账号不是悠悠账号")
	}
	policies, err := o.FindLeasePoliciesByAccount(accountID)
	if err != nil {
		return model.LeasePolicy{}, err
	}
	for i := range policies {
		p := &policies[i]
		if p.ScopeType == model.LeaseScopeAccount && p.ScopeID == "" {
			if !p.Enabled {
				return model.LeasePolicy{}, fmt.Errorf("账号未启用出租策略")
			}
			return *p, nil
		}
	}
	return model.LeasePolicy{}, fmt.Errorf("账号策略不存在")
}

func grayListPlan(ctx context.Context, cmd *cobra.Command, reader platform.LeaseReader, policy model.LeasePolicy, assetID string) error {
	entry, asset, err := planGrayAsset(ctx, reader, policy, assetID)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "资产=%s 名称=%s 动作=%s 原因=%s 参考价=%d 租售比底价=%d 短租=%s 长租=%s 押金=%s 最长天数=%s 赔付代码=%s\n",
		assetID, asset.ItemName, entry.Action, entry.Reason, entry.ReferenceFen, entry.RentFloorFen,
		optionalLeaseNumber(entry.SuggestedShortFen), optionalLeaseNumber(entry.SuggestedLongFen), optionalLeaseNumber(entry.DepositFen),
		optionalLeaseNumber(entry.MaxDays), optionalLeaseNumber(entry.CompensationType))
	return nil
}

func planGrayAsset(ctx context.Context, reader platform.LeaseReader, policy model.LeasePolicy, assetID string) (leaseauto.PlanEntry, platform.LeaseInventoryItem, error) {
	snap, err := reader.Snapshot(ctx)
	if err != nil {
		return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, err
	}
	for _, source := range []platform.LeaseSource{platform.LeaseSourceInventory, platform.LeaseSourceLeasedOut, platform.LeaseSourceSublet, platform.LeaseSourceListings} {
		if !snap.Complete[source] {
			return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, fmt.Errorf("快照来源 %s 不完整", source)
		}
	}
	var asset *platform.LeaseInventoryItem
	for i := range snap.Inventory {
		if snap.Inventory[i].AssetID == assetID {
			asset = &snap.Inventory[i]
			break
		}
	}
	if asset == nil {
		return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, fmt.Errorf("实时库存中没有资产 %s", assetID)
	}
	for _, listing := range snap.Listings {
		if listing.AssetID == assetID {
			return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, fmt.Errorf("资产已有挂单 %s", listing.CommodityID)
		}
	}
	for _, order := range snap.LeasedOut {
		if order.AssetID == assetID {
			return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, fmt.Errorf("资产已有租赁订单 %s", order.OrderID)
		}
	}
	snap.Inventory = []platform.LeaseInventoryItem{*asset}
	snap.Listings = nil
	snap.LeasedOut = nil
	snap.SubletCandidates = nil
	itemPolicy := model.LeasePolicy{AccountID: policy.AccountID, ScopeType: model.LeaseScopeItem, ScopeID: assetID, Enabled: true}
	planner := leaseauto.Planner{Executing: true, Now: snap.CollectedAt}
	result, err := planner.Plan(snap, nil, []model.LeasePolicy{policy, itemPolicy}, func(key platform.QuoteKey) ([]platform.Quote, bool) {
		quotes, err := reader.Quotes(ctx, key)
		return quotes, err == nil
	})
	if err != nil {
		return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, err
	}
	for _, entry := range result.Entries {
		if entry.ExternalID != assetID {
			continue
		}
		return entry, *asset, nil
	}
	return leaseauto.PlanEntry{}, platform.LeaseInventoryItem{}, fmt.Errorf("计划中没有目标资产")
}

func grayPlan(ctx context.Context, cmd *cobra.Command, reader platform.LeaseReader, policy model.LeasePolicy, commodityID string) error {
	snap, err := reader.Snapshot(ctx)
	if err != nil {
		return err
	}
	if !snap.Complete[platform.LeaseSourceListings] {
		return fmt.Errorf("挂单快照不完整，停止计算")
	}
	var listing *platform.LeaseListing
	for i := range snap.Listings {
		if snap.Listings[i].CommodityID == commodityID {
			listing = &snap.Listings[i]
			break
		}
	}
	if listing == nil || listing.Channel != platform.LeaseChannelNormal || listing.AssetID == "" || listing.MissingTerms() {
		return fmt.Errorf("目标不是条款完整的普通出租挂单")
	}
	// Scope the real snapshot to exactly one listing. This command never
	// calls the executor or writes the market or the application database.
	snap.Inventory = nil
	snap.LeasedOut = nil
	snap.SubletCandidates = nil
	snap.Listings = []platform.LeaseListing{*listing}
	item := model.LeasePolicy{AccountID: policy.AccountID, ScopeType: model.LeaseScopeItem, ScopeID: listing.AssetID, Enabled: true}
	planner := leaseauto.Planner{Executing: true, Now: snap.CollectedAt}
	result, err := planner.Plan(snap, nil, []model.LeasePolicy{policy, item}, func(key platform.QuoteKey) ([]platform.Quote, bool) {
		quotes, err := reader.Quotes(ctx, key)
		return quotes, err == nil
	})
	if err != nil {
		return err
	}
	for _, entry := range result.Entries {
		if entry.ExternalID != commodityID {
			continue
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "商品=%s 资产=%s 动作=%s 原因=%s 当前短租=%s 建议短租=%s 当前长租=%s 建议长租=%s 市场短租低价=%s 租售比底价=%d\n",
			commodityID, listing.AssetID, entry.Action, entry.Reason, optionalLeaseNumber(entry.CurrentShortFen), optionalLeaseNumber(entry.SuggestedShortFen),
			optionalLeaseNumber(entry.CurrentLongFen), optionalLeaseNumber(entry.SuggestedLongFen), optionalLeaseNumber(entry.MarketLowShortFen), entry.RentFloorFen)
		return nil
	}
	return fmt.Errorf("计划中没有目标商品")
}
