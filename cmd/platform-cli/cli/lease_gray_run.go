package cli

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/service/leaseauto"
)

var grayRunDB, grayRunAsset, grayRunConfirm string
var grayRunExpectedShort, grayRunDesiredShort, grayRunExpectedLong, grayRunDesiredLong int64
var grayRunExecute bool

var leaseGrayRunCmd = &cobra.Command{
	Use:       "gray-run youpin <accountId> <commodityId>",
	Short:     "Run one tightly guarded managed round using a temporary database copy",
	Args:      cobra.ExactArgs(3),
	ValidArgs: []string{"youpin"},
	RunE:      runLeaseGrayManaged,
}

func init() {
	f := leaseGrayRunCmd.Flags()
	f.StringVar(&grayRunDB, "db", "", "Temporary database copy under /tmp")
	f.StringVar(&grayRunAsset, "asset-id", "", "Only allowed asset ID")
	f.Int64Var(&grayRunExpectedShort, "expected-short-fen", 0, "Expected current short rent")
	f.Int64Var(&grayRunDesiredShort, "desired-short-fen", 0, "Only allowed new short rent")
	f.Int64Var(&grayRunExpectedLong, "expected-long-fen", 0, "Expected current long rent")
	f.Int64Var(&grayRunDesiredLong, "desired-long-fen", 0, "Only allowed new long rent")
	f.BoolVar(&grayRunExecute, "execute", false, "Permit one real platform write")
	f.StringVar(&grayRunConfirm, "confirm", "", "Repeat commodity ID to confirm")
	leaseCmd.AddCommand(leaseGrayRunCmd)
}

type grayManagedReader struct{ platform.LeaseReader }

type grayMigrationFS struct{ fs.FS }

func (m grayMigrationFS) ReadFile(name string) ([]byte, error)       { return fs.ReadFile(m.FS, name) }
func (m grayMigrationFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(m.FS, name) }

func (grayManagedReader) LeaseWritesVerified() bool { return true }

type grayManagedWriter struct {
	platform.LeaseWriter
	reader                                                 platform.LeaseReader
	commodityID, assetID                                   string
	expectedShort, desiredShort, expectedLong, desiredLong int64
}

func (w grayManagedWriter) Reprice(ctx context.Context, req platform.RepriceRequest) (platform.Receipt, error) {
	if req.CommodityID != w.commodityID || req.Preserve.CurrentShortFen != w.expectedShort || req.Preserve.CurrentLongFen == nil || *req.Preserve.CurrentLongFen != w.expectedLong || req.DesiredShortFen != w.desiredShort || req.DesiredLongFen == nil || *req.DesiredLongFen != w.desiredLong {
		return grayRefused(req.CommodityID, "计划价格或商品身份与灰度白名单不符"), nil
	}
	if !w.liveTermsMatch(ctx, req) {
		return grayRefused(req.CommodityID, "提交前资产、渠道或挂单条款与灰度白名单不符"), nil
	}
	beforeSubmit := req.BeforeSubmit
	req.BeforeSubmit = func() error {
		if beforeSubmit != nil {
			if err := beforeSubmit(); err != nil {
				return err
			}
		}
		if !w.liveTermsMatch(ctx, req) {
			return fmt.Errorf("提交瞬间挂单身份或条款已变化")
		}
		return nil
	}
	return w.LeaseWriter.Reprice(ctx, req)
}

func (w grayManagedWriter) liveTermsMatch(ctx context.Context, req platform.RepriceRequest) bool {
	state, err := w.reader.Inspect(ctx, platform.TargetRef{Kind: "listing", CommodityID: w.commodityID})
	return err == nil && state.Found && state.SourceComplete && state.CommodityID == w.commodityID && state.AssetID == w.assetID && state.Channel == platform.LeaseChannelNormal && state.ShortDailyRent == w.expectedShort && state.LongDailyRent != nil && *state.LongDailyRent == w.expectedLong && !state.CanSell && req.Preserve.DepositFen == state.Deposit && req.Preserve.MaxDays == state.MaxDays && !req.Preserve.CanSell
}

func (w grayManagedWriter) ListAsset(_ context.Context, req platform.ListRequest) (platform.Receipt, error) {
	return grayRefused(req.AssetID, "灰度仅允许普通出租调价"), nil
}

func (w grayManagedWriter) EnableSublet(_ context.Context, req platform.SubletRequest) (platform.Receipt, error) {
	return grayRefused(req.OrderID, "灰度禁止开启转租"), nil
}

func grayRefused(key, reason string) platform.Receipt {
	return platform.Receipt{Status: platform.ReceiptRejected, Items: []platform.ItemResult{{ResourceKey: key, Status: platform.ReceiptRejected, Reason: reason}}}
}

func validGrayDecrease(before, after int64) bool {
	return before > 0 && after > 0 && after < before && before-after <= before/10
}

// requirePrivateTempDB validates that rawPath resolves to an existing private
// regular file under the OS temp directory.
func requirePrivateTempDB(rawPath string) (string, error) {
	if rawPath == "" {
		return "", fmt.Errorf("必须提供临时数据库路径")
	}
	dbPath, err := filepath.Abs(rawPath)
	if err != nil {
		return "", fmt.Errorf("必须提供临时数据库路径")
	}
	if rel, err := filepath.Rel(os.TempDir(), dbPath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("只能使用 /tmp 下的隔离数据库副本")
	}
	info, err := os.Lstat(dbPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", fmt.Errorf("临时数据库必须是私有的普通文件: %v", err)
	}
	return dbPath, nil
}

func runLeaseGrayManaged(cmd *cobra.Command, args []string) error {
	if args[0] != "youpin" || !grayRunExecute || grayRunConfirm != args[2] || grayRunAsset == "" || !validGrayDecrease(grayRunExpectedShort, grayRunDesiredShort) || !validGrayDecrease(grayRunExpectedLong, grayRunDesiredLong) {
		return fmt.Errorf("灰度运行需要 --execute、匹配的 --confirm、资产 ID，且两项降价均须在 10%% 内")
	}
	accountID, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil || accountID == 0 {
		return fmt.Errorf("账号 ID 无效")
	}
	if _, err := strconv.ParseUint(args[2], 10, 64); err != nil {
		return fmt.Errorf("商品 ID 无效")
	}
	dbPath, err := requirePrivateTempDB(grayRunDB)
	if err != nil {
		return err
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
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	o, _, err := orm.NewORM(db, grayMigrationFS{os.DirFS(".")})
	if err != nil {
		return err
	}
	if err := checkGrayPolicy(o, uint(accountID), args[2], grayRunAsset); err != nil {
		return err
	}
	protected := grayManagedWriter{LeaseWriter: writer, reader: reader, commodityID: args[2], assetID: grayRunAsset,
		expectedShort: grayRunExpectedShort, desiredShort: grayRunDesiredShort, expectedLong: grayRunExpectedLong, desiredLong: grayRunDesiredLong}
	svc := leaseauto.NewService(nil, o,
		func(*model.Account) (platform.LeaseReader, error) { return grayManagedReader{reader}, nil },
		func(*model.Account) (platform.LeaseWriter, error) { return protected, nil }, time.Now)
	result, err := svc.RunLeaseOnce(cmd.Context(), uint(accountID))
	if err != nil {
		return err
	}
	for _, entry := range result.Entries {
		if entry.ExternalID == args[2] {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "计划: %s %s 短租=%s 长租=%s 原因=%s\n", entry.ExternalID, entry.Action, optionalLeaseNumber(entry.SuggestedShortFen), optionalLeaseNumber(entry.SuggestedLongFen), entry.Reason)
		}
	}
	for _, action := range result.Actions {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "操作: %s %s %s %s\n", action.ResourceKey, action.Operation, action.Status, action.Reason)
	}
	return nil
}

func checkGrayPolicy(o orm.ORMInterface, accountID uint, commodityID, assetID string) error {
	acc, err := o.FindAccountByID(accountID)
	if err != nil || acc == nil || acc.Platform != "youpin" {
		return fmt.Errorf("灰度账号不存在或平台不符: %v", err)
	}
	policies, err := o.FindLeasePoliciesByAccount(accountID)
	if err != nil {
		return err
	}
	accountOK, itemOK := false, false
	for _, p := range policies {
		if p.ScopeType == model.LeaseScopeAccount && p.ScopeID == "" {
			accountOK = p.Enabled && p.Mode == model.LeaseModeManaged && p.AuthRepriceNormal && !p.AuthListNormal && !p.AuthRepriceSublet && !p.AuthEnableSublet && p.RoundCap == 1
		}
		if p.ScopeType == model.LeaseScopeItem && p.ScopeID == assetID && p.Enabled {
			itemOK = true
		}
		if p.ScopeType == model.LeaseScopeItem && p.ScopeID != assetID && p.Enabled {
			return fmt.Errorf("隔离策略包含其他单品")
		}
	}
	if !accountOK || !itemOK {
		return fmt.Errorf("隔离策略必须是单品普通调价托管，且每轮上限为 1")
	}
	targets, err := o.FindLeaseTargetsByAccount(accountID)
	if err != nil {
		return err
	}
	for _, t := range targets {
		if t.AssetID == assetID && t.Kind == "listing" && t.ExternalID != commodityID && t.PausedReason == "" {
			return fmt.Errorf("资产存在其他活跃挂单目标")
		}
	}
	return nil
}
