package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	stdsync "sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/service"
	"github.com/CsJsss/CS2Ledger/pkg/service/analytics"
	"github.com/CsJsss/CS2Ledger/pkg/service/bill"
	"github.com/CsJsss/CS2Ledger/pkg/service/inventory"
	"github.com/CsJsss/CS2Ledger/pkg/service/leaseauto"
	"github.com/CsJsss/CS2Ledger/pkg/service/market"
	"github.com/CsJsss/CS2Ledger/pkg/service/pnl"
	"github.com/CsJsss/CS2Ledger/pkg/service/sync"
	"github.com/CsJsss/CS2Ledger/pkg/service/trade"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

type DashboardSummary struct {
	RealizedPl            int64  `json:"realizedPl"`
	InventoryCount        int64  `json:"inventoryCount"`
	InventoryCost         int64  `json:"inventoryCost"`
	InventoryMarketValue  int64  `json:"inventoryMarketValue"`
	PriceSource           string `json:"priceSource"`
	CompletedTrades       int64  `json:"completedTrades"`
	TotalRentalIncome     int64  `json:"totalRentalIncome"`
	TotalAvailableBalance int64  `json:"totalAvailableBalance"`
	TotalFrozenBalance    int64  `json:"totalFrozenBalance"`
	TotalInstantBalance   int64  `json:"totalInstantBalance"`
	TotalPurchaseBalance  int64  `json:"totalPurchaseBalance"`
}

type App struct {
	ctx        context.Context
	settingsMu stdsync.Mutex
	syncSched  *sync.Scheduler
	log        *logfx.Logger
	svc        *service.Service
	syncEngine *sync.Engine
	lease      leaseauto.LeaseInterface
	leaseSched *leaseauto.Scheduler
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.log.Info("Wails started")
	a.svc.Market().StartAutoRefresh(ctx)
	a.leaseSched.Start(ctx, func(preview *leaseauto.LeasePreview) {
		runtime.EventsEmit(ctx, "lease-preview", preview)
	})
	a.syncSched.Start(ctx, func(id uint) {
		runtime.EventsEmit(ctx, "account-auto-sync", id)
	})
}

func (a *App) shutdown(ctx context.Context) {
	a.log.Info("Wails shutting down")
	a.syncSched.Stop()
	a.leaseSched.Stop()
}

func NewApp(
	log *logfx.Logger,
	svc *service.Service,
	syncEngine *sync.Engine,
	syncSched *sync.Scheduler,
	lease leaseauto.LeaseInterface,
	leaseSched *leaseauto.Scheduler,
) *App {
	return &App{
		syncSched:  syncSched,
		log:        log,
		svc:        svc,
		syncEngine: syncEngine,
		lease:      lease,
		leaseSched: leaseSched,
	}
}

func (a *App) GetAccounts() ([]model.Account, error) {
	return a.svc.Account().List()
}

func (a *App) CreateAccount(name, platformName, cookie string) (*model.Account, error) {
	acc, err := a.svc.Account().Create(name, platformName, cookie)
	if err == nil && platformName == platform.PlatformCsqaq {
		a.svc.Market().EnsureProvider()
		a.svc.Market().StartAutoRefresh(a.ctx)
	}
	return acc, err
}

func (a *App) UpdateAccount(acc *model.Account) error {
	return a.svc.Account().Update(acc)
}

func (a *App) UpdateAccountInfo(id uint, name string, cookie string) error {
	if err := a.svc.Account().UpdateInfo(id, name, cookie); err != nil {
		return err
	}
	// If csqaq account's token may have changed, trigger refresh
	accs, _ := a.svc.Account().List()
	for _, acc := range accs {
		if acc.ID == id && acc.Platform == platform.PlatformCsqaq {
			a.svc.Market().EnsureProvider()
			a.svc.Market().StartAutoRefresh(a.ctx)
			break
		}
	}
	return nil
}

func (a *App) SetAccountAutoSync(id uint, enabled bool) error {
	return a.svc.Account().SetAccountAutoSync(id, enabled)
}

func (a *App) DeleteAccount(id uint) error {
	return a.svc.Account().Delete(id)
}

func (a *App) SyncAccount(accountID uint) (*sync.SyncResult, error) {
	result, err := a.syncEngine.SyncAccount(accountID)
	if err == nil {
		a.svc.Market().StartAutoRefresh(a.ctx)
	}
	return result, err
}

func (a *App) GetInventory(accountID uint, status, weaponType string, page, pageSize int, sortBy, sortDir string) (*inventory.PaginatedGroups, error) {
	return a.svc.Inventory().ListGroups(accountID, status, weaponType, page, pageSize, sortBy, sortDir)
}

func (a *App) GetItemDetail(accountID uint, assetID string) (*inventory.ItemDetail, error) {
	return a.svc.Inventory().GetItemDetail(accountID, assetID)
}

func (a *App) GetDailyBuys(accountID uint, page, pageSize int) (*inventory.DailyBuyPaginated, error) {
	return a.svc.Inventory().ListDailyBuys(accountID, page, pageSize)
}

func (a *App) GetInventoryProfits(accountID uint) (*model.InventoryProfitReport, error) {
	return a.svc.Inventory().GetInventoryProfits(accountID)
}

func (a *App) GetCompletedTrades(accountID uint, page, pageSize int, sortBy, sortDir string) (*trade.PaginatedGroups, error) {
	return a.svc.Trade().ListCompletedTradeGroups(accountID, page, pageSize, sortBy, sortDir)
}

func (a *App) GetCompletedTradesSummary(accountID uint) (*trade.CompletedTradesSummary, error) {
	s, err := a.svc.Pnl().GetSummary(accountID)
	if err != nil {
		return nil, err
	}
	return &trade.CompletedTradesSummary{
		TotalTrades:  s.TotalTrades,
		TotalGrossPl: s.TotalGrossPl,
		TotalFee:     s.TotalFee,
		TotalNetPl:   s.TotalNetPl,
	}, nil
}

func (a *App) GetUnmatchedSells(accountID uint) ([]model.TradeRecord, error) {
	return a.svc.Trade().ListUnmatchedSells(accountID)
}

func (a *App) GetDailySells(accountID uint, year, month, page, pageSize int) (*trade.DailySellPaginated, error) {
	return a.svc.Trade().ListDailySells(accountID, year, month, page, pageSize)
}

func (a *App) GetPnlSummary(accountID uint) (*pnl.PnlSummaryView, error) {
	return a.svc.Pnl().GetSummary(accountID)
}

func (a *App) GetMonthlyBreakdown(accountID uint, year int) ([]pnl.MonthlyPLView, error) {
	return a.svc.Pnl().GetMonthlyBreakdown(accountID, year)
}

func (a *App) GetDashboardSummary() (*DashboardSummary, error) {
	accounts, err := a.svc.Account().List()
	if err != nil {
		return nil, err
	}

	// Fetch market prices once for all accounts
	prices, _ := a.svc.Market().GetAllPrices()
	cfg := a.GetSettings()
	priceMap := make(map[string]int64, len(prices))
	for _, p := range prices {
		switch cfg.PriceSource {
		case "youpin":
			priceMap[p.MarketHashName] = int64(p.YoupinPrice * 100)
		case "steam":
			priceMap[p.MarketHashName] = int64(p.SteamPrice * 100)
		default:
			priceMap[p.MarketHashName] = int64(p.BuffPrice * 100)
		}
	}

	ds := &DashboardSummary{PriceSource: cfg.PriceSource}
	for _, acc := range accounts {
		inv, _ := a.svc.Inventory().List(acc.ID, "")
		ds.InventoryCount += int64(len(inv))

		for _, item := range inv {
			qty := item.Quantity
			if qty == 0 {
				qty = 1
			}
			if item.BuyTrade != nil {
				ds.InventoryCost += item.BuyTrade.UnitPrice * qty
			}
			if item.MarketHashName != "" {
				if mp, ok := priceMap[item.MarketHashName]; ok {
					ds.InventoryMarketValue += mp * qty
				}
			}
		}

		ds.TotalAvailableBalance += acc.AvailableBalance
		ds.TotalFrozenBalance += acc.FrozenBalance
		ds.TotalInstantBalance += acc.InstantBalance
		ds.TotalPurchaseBalance += acc.PurchaseBalance
		summary, _ := a.svc.Pnl().GetSummary(acc.ID)
		if summary != nil {
			ds.CompletedTrades += summary.TotalTrades
			ds.RealizedPl += summary.TotalNetPl
		}
		// Rental income from bill records: 租金 + 续租 - 服务费
		rentalIncome, _ := a.svc.Bill().SumRentalIncome(acc.ID)
		ds.TotalRentalIncome += rentalIncome
	}
	return ds, nil
}

func (a *App) GetRentalHistory(accountID uint, assetID string) ([]model.RentalRecord, error) {
	return a.svc.Rental().ListByAsset(accountID, assetID)
}

func (a *App) GetBillRecords(accountID uint, page, pageSize int, typeID int, platform string, startTime, endTime int64) (*bill.PaginatedBills, error) {
	return a.svc.Bill().List(accountID, page, pageSize, bill.BillFilter{
		TypeID:    typeID,
		Platform:  platform,
		StartTime: startTime,
		EndTime:   endTime,
	})
}

// DailyBillPoint is pre-aggregated daily bill totals for charts.
type DailyBillPoint struct {
	Date      string `json:"date"` // "2006-01-02"
	TypeID    int    `json:"typeId"`
	ThisMoney int64  `json:"thisMoney"`
}

// GetBillChartData returns daily-aggregated bill data for chart rendering.
func (a *App) GetBillChartData(accountID uint, startTime, endTime int64) ([]DailyBillPoint, error) {
	rows, err := a.svc.Bill().ChartData(accountID, bill.BillFilter{
		StartTime: startTime,
		EndTime:   endTime,
	})
	if err != nil {
		return nil, err
	}
	points := make([]DailyBillPoint, len(rows))
	for i, r := range rows {
		points[i] = DailyBillPoint{Date: r.Date, TypeID: r.TypeID, ThisMoney: r.ThisMoney}
	}
	return points, nil
}

type UserSettings struct {
	AutoSyncIntervalMin int    `json:"autoSyncIntervalMin"`
	PriceSource         string `json:"priceSource"`
	PriceCacheTTL       int    `json:"priceCacheTtl"`
}

func (a *App) GetMarketPrices() ([]platform.PriceInfo, error) {
	return a.svc.Market().GetAllPrices()
}

func (a *App) GetSettings() *UserSettings {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	cfg := a.svc.Config()
	return &UserSettings{
		AutoSyncIntervalMin: cfg.AutoSyncIntervalMin,
		PriceSource:         cfg.PriceSource,
		PriceCacheTTL:       cfg.PriceCacheTTL,
	}
}

func (a *App) UpdateSettings(s *UserSettings) error {
	if s.PriceCacheTTL < 5 {
		s.PriceCacheTTL = 5
	}
	if s.PriceCacheTTL > 1440 {
		s.PriceCacheTTL = 1440
	}
	validSources := map[string]bool{"buff": true, "youpin": true, "steam": true}
	if !validSources[s.PriceSource] {
		s.PriceSource = "buff"
	}
	cfg := a.svc.Config()
	if s.AutoSyncIntervalMin < 1 || s.AutoSyncIntervalMin > 1440 {
		return errors.New("自动同步间隔应为 1 到 1440 分钟")
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if err := cfg.UpdateSettings(s.PriceSource, s.PriceCacheTTL, s.AutoSyncIntervalMin); err != nil {
		return err
	}
	a.syncSched.SetInterval(s.AutoSyncIntervalMin)
	a.svc.Market().SetConfig(market.PriceConfig{
		PriceSource: s.PriceSource,
		CacheTTLMin: s.PriceCacheTTL,
	})
	a.svc.Inventory().SetPriceSource(s.PriceSource)
	return nil
}

// RefreshPrices starts a full price refresh from csqaq. Progress is emitted via
// Wails Events as "price-refresh-progress" with (current, total) ints.
func (a *App) RefreshPrices() error {
	return a.svc.Analytics().Refresh(a.ctx)
}

// QueryArbitrage returns a paginated, filtered, sorted page of arbitrage opportunities.
func (a *App) QueryArbitrage(filter orm.GoodsPriceFilter) (*orm.GoodsPriceQueryResult, error) {
	return a.svc.Analytics().Query(filter)
}

// ToggleStar toggles the starred state of a goods_price item.
func (a *App) ToggleStar(goodID int, variantKey string) error {
	return a.svc.Analytics().ToggleStar(goodID, variantKey)
}

// GetPriceHistory returns historical snapshots for a starred item.
func (a *App) GetPriceHistory(goodID int, variantKey string) ([]model.GoodsPriceHistory, error) {
	return a.svc.Analytics().GetPriceHistory(goodID, variantKey)
}

// GetAnalyticsConfig returns the current analytics configuration.
func (a *App) GetAnalyticsConfig() (*analytics.Config, error) {
	return a.svc.Analytics().GetConfig()
}

// SaveAnalyticsConfig saves the analytics configuration.
func (a *App) SaveAnalyticsConfig(cfg analytics.Config) error {
	return a.svc.Analytics().SaveConfig(cfg)
}

// GetLeaseIncome returns the account rental income analysis.
func (a *App) GetLeaseIncome(accountID uint, fromMs, toMs int64) (*leaseauto.LeaseIncome, error) {
	return a.lease.GetLeaseIncome(accountID, fromMs, toMs)
}

// GetLeaseActiveAnalysis returns the account's current leased-out snapshot analysis.
func (a *App) GetLeaseActiveAnalysis(accountID uint) (*leaseauto.LeaseActiveAnalysis, error) {
	return a.lease.GetLeaseActiveAnalysis(a.ctx, accountID)
}

// ListLeasePolicies lists the account's lease automation policies.
func (a *App) ListLeasePolicies(accountID uint) ([]model.LeasePolicy, error) {
	return a.lease.ListLeasePolicies(accountID)
}

// PreviewLeasePlan runs one read-only planning round.
func (a *App) PreviewLeasePlan(accountID uint) (*leaseauto.LeasePreview, error) {
	return a.lease.PreviewLeasePlan(a.ctx, accountID)
}

// SaveLeasePolicy saves a lease policy with revision compare-and-swap.
func (a *App) SaveLeasePolicy(p model.LeasePolicy) error {
	return a.lease.SaveLeasePolicy(p)
}

// ListLeaseActions lists recent lease automation actions.
func (a *App) ListLeaseActions(accountID uint, limit int) ([]model.LeaseAction, error) {
	return a.lease.ListLeaseActions(accountID, limit)
}

// RunLeaseOnce runs one managed round (reconcile + plan + execute).
func (a *App) RunLeaseOnce(accountID uint) (*leaseauto.LeasePreview, error) {
	return a.lease.RunLeaseOnce(a.ctx, accountID)
}

// SetLeasePaused pauses or resumes one target's automation.
func (a *App) SetLeasePaused(accountID uint, resourceKey, reason string, paused bool) error {
	return a.lease.SetLeasePaused(accountID, resourceKey, reason, paused)
}

func (a *App) SaveLeaseSettings(p model.LeasePolicy, categories, items, excludes []string, templates []model.LeasePolicy) error {
	return a.lease.SaveLeaseSettings(p, categories, items, excludes, templates)
}

// SimulateLeaseOnce only runs when simulation mode is still active.
func (a *App) SimulateLeaseOnce(accountID uint) (*leaseauto.LeasePreview, error) {
	return a.lease.SimulateLeaseOnce(a.ctx, accountID)
}

func leaseAssetDisplayName(item model.InventoryItem) string {
	name := strings.TrimSpace(item.ItemName)
	if name == "" {
		name = strings.TrimSpace(item.MarketHashName)
	}
	wear := make([]string, 0, 2)
	if exterior := strings.TrimSpace(item.Exterior); exterior != "" && !strings.Contains(name, exterior) {
		wear = append(wear, exterior)
	}
	if item.PaintWear > 0 {
		wear = append(wear, strconv.FormatFloat(item.PaintWear, 'f', 8, 64))
	}
	if len(wear) == 0 {
		return name
	}
	return name + "（" + strings.Join(wear, " ") + "）"
}

// ListLeaseAssets exposes asset IDs and display names (with wear) for the picker.
func (a *App) ListLeaseAssets(accountID uint) (map[string]string, error) {
	names := map[string]string{}
	if accountID == 0 {
		return names, nil
	}
	items, err := a.svc.Inventory().List(accountID, "")
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.AccountID != accountID || item.AssetID == "" {
			continue
		}
		names[item.AssetID] = leaseAssetDisplayName(item)
	}
	return names, nil
}

func (a *App) ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error) {
	return a.lease.ListLeaseTrend(accountID)
}

func (a *App) UrgeLeaseDelivery(accountID uint, orderID string) error {
	return a.lease.UrgeLeaseDelivery(a.ctx, accountID, orderID)
}
