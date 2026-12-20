package orm

import "github.com/CsJsss/CS2Ledger/pkg/model"

type AccountInterface interface {
	CreateAccount(*model.Account) error
	ListAccounts() ([]model.Account, error)
	FindAccountByID(id uint) (*model.Account, error)
	UpdateAccount(*model.Account) error
	SetAccountAutoSync(id uint, enabled bool) error
	DeleteAccount(id uint) error
	UpdateAccountInfo(id uint, name string, cookie string) error
	UpdateAccountStatus(id uint, status string) error
	UpdateAccountBalanceAndSyncTime(id uint, available, frozen, instant, purchase int64, syncAt int64) error
	UpdateAccountBillSyncTime(id uint, syncAt int64) error
}

type TradeInterface interface {
	CreateTrade(*model.TradeRecord) error
	FindTradesByAccount(accountID uint, tradeType string, limit int) ([]model.TradeRecord, error)
	FindSellsWithMatchedBuy(accountID uint) ([]model.TradeRecord, error)
	FindUnmatchedSells(accountID uint) ([]model.TradeRecord, error)
	FindUnmatchedBuysByItem(itemName string, paintSeed, paintIndex int, paintWear float64) ([]model.TradeRecord, error)
	FindMatchedBuyForSell(sellID uint) (*model.TradeRecord, error)
	SetMatchedBuy(sellTradeID, buyTradeID uint) error
	IncrementConsumedQty(buyID uint, qty int64) error
	FindAllSells(tradeType string) ([]model.TradeRecord, error)
	FindAllBuys(tradeType string) ([]model.TradeRecord, error)
	FindEarliestUnmatchedBuy(itemName, exterior string, paintSeed, paintIndex int, paintWear float64, beforeTime int64) (*model.TradeRecord, error)
	ClearAllMatches() error
	RebuildInventory() error
	FindCompletedTradeGroupKeys(accountID uint, offset, limit int, sortBy, sortDir string) ([]InventoryGroupKey, int64, error)
	FindSellsByGroupKeys(accountID uint, keys []InventoryGroupKey) ([]model.TradeRecord, error)
	FindTradeRecordsByIDs(ids []uint) ([]model.TradeRecord, error)
	FindDailySells(accountID uint, year, month int) ([]DailySellRow, error)
}

type InventoryGroupKey struct {
	ItemName string
	Exterior string
}

type InventoryInterface interface {
	GetInventoryProfits(accountID uint) (*model.InventoryProfitReport, error)
	SaveInventoryProfits(model.InventoryProfitSnapshot, []model.InventoryProfit) error

	UpsertInventory(*model.InventoryItem) error
	RemoveInventoryByAssetID(accountID uint, assetID string) error
	FindInventoryByAccount(accountID uint, status string) ([]model.InventoryItem, error)
	FindInventoryByAssetID(accountID uint, assetID string) (*model.InventoryItem, error)
	FindInventoryGroupKeys(accountID uint, status, weaponType string, offset, limit int, sortBy, sortDir string) ([]InventoryGroupKey, int64, error)
	FindInventoryByGroupKeys(accountID uint, keys []InventoryGroupKey) ([]model.InventoryItem, error)
	FindDailyBuys(accountID uint) ([]DailyBuyRow, error)
}

type PnlInterface interface {
	UpsertDailyPnl(accountID uint, tradeAt int64, grossPl, fee, netPl int64) error
	FindPnlByAccount(accountID uint) ([]model.PnlDaily, error)
	ClearAllPnl() error
	ReplaceAllPnl(records []model.PnlDaily) error
}

type RentalInterface interface {
	CreateRental(*model.RentalRecord) error
	FindRentalsByAssetID(accountID uint, assetID string) ([]model.RentalRecord, error)
	FindRentalsByAccount(accountID uint) ([]model.RentalRecord, error)
}

type BillInterface interface {
	CreateBill(*model.BillRecord) error
	ListBillsByAccount(accountID uint, limit, offset int, f BillFilter) ([]model.BillRecord, error)
	ListAllBills(limit, offset int, f BillFilter) ([]model.BillRecord, error)
	CountBillsByAccount(accountID uint, f BillFilter) (int64, error)
	CountAllBills(f BillFilter) (int64, error)
	SumBillsByTypes(accountID uint, typeIDs []int) (int64, error)
	SumBillByDay(accountID uint, f BillFilter) ([]DailyBillSummary, error)
}

type GoodsPriceFilter struct {
	BuyPriceMin    *float64
	BuyPriceMax    *float64
	SellPriceMin   *float64
	SellPriceMax   *float64
	SpreadMin      *float64
	SpreadMax      *float64
	SpreadRateMin  *float64
	SpreadRateMax  *float64
	SellNumMin     *int
	BuyNumMin      *int
	LeaseAnnualMin *float64
	LeaseAnnualMax *float64
	LeaseNumMin    *int
	Types          []string
	Rarities       []string
	Exteriors      []string
	IsStarred      *bool
	SortBy         string
	SortDir        string
	Page           int
	PageSize       int
}

type GoodsPriceQueryResult struct {
	Items []model.GoodsPrice
	Total int64
}

type GoodsPriceInterface interface {
	UpsertGoodsPrice(*model.GoodsPrice) error
	BulkUpsertGoodsPrices(items []model.GoodsPrice) error
	QueryGoodsPrices(f GoodsPriceFilter) (*GoodsPriceQueryResult, error)
	FindGoodsPricesByYyypIDs(ids []int) ([]model.GoodsPrice, error)
	FindStarredGoodsPrices() ([]model.GoodsPrice, error)
	SetStarred(goodID int, variantKey string, starred bool) error
	InsertHistory(h *model.GoodsPriceHistory) error
	QueryHistory(goodID int, variantKey string) ([]model.GoodsPriceHistory, error)
}

type ORMInterface interface {
	AccountInterface
	TradeInterface
	InventoryInterface
	PnlInterface
	RentalInterface
	BillInterface
	GoodsPriceInterface
	LeaseInterface
}
