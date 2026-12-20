package model

import "gorm.io/gorm"

// LeaseScopeType values for LeasePolicy.ScopeType. Priority when resolving:
// exclude > item > template > category > account.
const (
	LeaseScopeAccount  = "account"  // scope_id = ""
	LeaseScopeTemplate = "template" // scope_id = TemplateID
	LeaseScopeCategory = "category" // scope_id = knife | gloves | agent | rifle
	LeaseScopeItem     = "item"     // scope_id = AssetID
	LeaseScopeExclude  = "exclude"  // scope_id = AssetID 或 TemplateID
)

// LeasePolicyMode values.
const (
	LeaseModeSimulation = "simulation" // 按周期模拟，永不提交市场操作
	LeaseModePreview    = "preview"    // 只读预览，不执行写操作
	LeaseModeManaged    = "managed"    // 自动托管，按周期执行写操作
)

// LeasePricingMode values.
const (
	LeasePricingMedian5        = "median5"          // 最低五档中位数 × 系数
	LeasePricingLowestMinusOne = "lowest_minus_one" // 市场最低有效租金减 0.01 元
)

// Shared lease automation defaults and timing constants.
const (
	LeaseDefaultTimezone          = "Asia/Shanghai"
	LeaseDefaultCycleMinutes      = int64(30)
	LeaseDefaultRoundCap          = int64(30)
	LeaseDefaultLongLeaseDays     = int64(60)
	LeaseDefaultUrgeIntervalMin   = int64(60)
	LeaseUrgeCooldownMinutes      = int64(30) // platform rejects repeat urges within 30 minutes
	LeaseDefaultDepositMinBP      = int64(12000)
	LeaseDefaultDepositMaxBP      = int64(16000)
	LeaseDefaultDepositPositionBP = int64(5000)
	LeaseExpiringWindowMs         = int64(24 * 60 * 60 * 1000)
	LeaseExpiringRecheckMs        = int64(5 * 60 * 1000)
	LeaseMaxRecheckAttempts       = 3
	LeaseFreeRentCapFen           = int64(71)
)

// LeaseDepositOverride changes deposit pricing only. It never authorizes an asset.
type LeaseDepositOverride struct {
	AssetID    string `json:"assetId"`
	MinBP      int64  `json:"minBp"`
	MaxBP      int64  `json:"maxBp"`
	PositionBP int64  `json:"positionBp"`
}

// LeasePolicy holds per-account and per-scope automation policy.
// account_id + scope_type + scope_id are jointly unique.
type LeasePolicy struct {
	MaxChangeBP        int64            `gorm:"not null;default:1500" json:"maxChangeBp"`
	RentRatioOverrides map[string]int64 `gorm:"serializer:json" json:"rentRatioOverrides"` // 资产 ID → 日租售比下限（万分之）
	gorm.Model
	AccountID uint   `gorm:"not null" json:"accountId"`
	ScopeType string `gorm:"not null" json:"scopeType"`
	ScopeID   string `gorm:"not null" json:"scopeId"`
	Revision  int64  `gorm:"not null;default:0" json:"revision"`
	Mode      string `gorm:"not null;default:preview" json:"mode"`  // preview|simulation|managed
	Enabled   bool   `gorm:"not null;default:false" json:"enabled"` // 账号默认关闭

	AuthListNormal    bool `json:"authListNormal"`    // 普通出租自动上架
	AuthRepriceNormal bool `json:"authRepriceNormal"` // 普通出租自动调价
	AuthRepriceSublet bool `json:"authRepriceSublet"` // 转租挂单自动调价
	AuthEnableSublet  bool `json:"authEnableSublet"`  // 自动开启转租

	MinRentBP       int64  `json:"minRentBp"`
	IncludeNames    string `json:"includeNames"`
	ExcludeNames    string `json:"excludeNames"`
	MinDailyRentFen int64  `json:"minDailyRentFen"` // 0=不限
	MaxDailyRentFen int64  `json:"maxDailyRentFen"` // 0=不限
	CoefficientBP   int64  `gorm:"not null;default:10000" json:"coefficientBp"`
	PricingMode     string `json:"pricingMode"` // median5 | lowest_minus_one
	LongEnabled     bool   `gorm:"not null" json:"longEnabled"`
	// 长租报价天数（平台有效范围 22–100），0 表示未设置 → 默认 60
	LongLeaseDays int64 `json:"longLeaseDays"`

	// Multipliers of the current inventory reference price, 10000 = 1x.
	DepositMinBP     int64                  `gorm:"not null;default:12000" json:"depositMinBp"`
	DepositMaxBP     int64                  `gorm:"not null;default:16000" json:"depositMaxBp"`
	DepositOverrides []LeaseDepositOverride `gorm:"serializer:json" json:"depositOverrides"`
	// 账号默认位置 5000 = 中点
	DepositPositionBP *int64 `json:"depositPositionBp"`
	// 新上架条款
	MaxDays          int64  `json:"maxDays"`
	CompensationType *int64 `json:"compensationType"`

	CycleMinutes int64  `gorm:"not null;default:30" json:"cycleMinutes"`
	Timezone     string `gorm:"not null;default:Asia/Shanghai" json:"timezone"`

	// 每轮写入上限（默认 30 件），仅 account 级生效
	RoundCap int64 `gorm:"not null;default:30" json:"roundCap"`
	// 自动催发货间隔（分钟），默认 60，必须大于平台 30 分钟冷却。
	UrgeIntervalMinutes int64 `gorm:"not null;default:60" json:"urgeIntervalMinutes"`
}

func (LeasePolicy) TableName() string { return "lease_policies" }

// LeaseTarget is one observed object (listing / order / asset).
// account_id + kind + external_id are jointly unique.
type LeaseTarget struct {
	gorm.Model
	AccountID   uint   `gorm:"not null" json:"accountId"`
	Kind        string `gorm:"not null" json:"kind"` // listing|order|asset
	ExternalID  string `gorm:"not null" json:"externalId"`
	AssetID     string `json:"assetId"`
	OrderID     string `json:"orderId"`
	CommodityID string `json:"commodityId"`
	TemplateID  string `json:"templateId"`
	Category    string `json:"category"`
	Channel     string `json:"channel"`   // lease|zero_cd
	Eligible    *bool  `json:"eligible"`  // 仅订单：nil 未知
	ExpiresAt   int64  `json:"expiresAt"` // unix ms, 0=未知
	ObservedAt  int64  `json:"observedAt"`
	Fingerprint string `json:"fingerprint"`

	LastConfirmedPrice      int64  `json:"lastConfirmedPrice"`  // 分
	FirstConfirmedPrice     int64  `json:"firstConfirmedPrice"` // 当日首次确认价（分），0=无
	FirstConfirmedAt        int64  `json:"firstConfirmedAt"`    // unix ms
	LastConfirmedLongPrice  *int64 `json:"lastConfirmedLongPrice"`
	FirstConfirmedLongPrice *int64 `json:"firstConfirmedLongPrice"`
	FirstConfirmedLongAt    int64  `json:"firstConfirmedLongAt"`
	LastPriceChangeAt       int64  `json:"lastPriceChangeAt"` // unix ms

	AutoListed   bool   `json:"autoListed"`
	PausedReason string `json:"pausedReason"`
	NextCheckAt  int64  `json:"nextCheckAt"`
	LastUrgeAt   int64  `json:"lastUrgeAt"` // unix ms，最近一次自动/手动催发货时间
}

func (LeaseTarget) TableName() string { return "lease_targets" }

// LeaseAction is one recorded operation (preview or executed write).
type LeaseAction struct {
	gorm.Model
	ActionID           string `gorm:"not null" json:"actionId"`
	RunID              string `gorm:"not null" json:"runId"`
	AccountID          uint   `gorm:"not null" json:"accountId"`
	ResourceKey        string `gorm:"not null" json:"resourceKey"`
	ItemName           string `gorm:"not null;default:''" json:"itemName"` // 饰品名称（含磨损），历史行可为空
	Operation          string `gorm:"not null" json:"operation"`           // reprice|enable_sublet|list_asset|urge_delivery
	AssetID            string `json:"assetId"`
	ReceiptCommodityID string `json:"receiptCommodityId"`
	PolicyRevision     int64  `json:"policyRevision"`
	BeforeJSON         string `json:"beforeJson"`
	DesiredJSON        string `json:"desiredJson"`
	Status             string `gorm:"not null" json:"status"` // preview|pending|sending|accepted|confirmed|rejected|unknown|expired
	Reason             string `json:"reason"`
	Attempts           int    `gorm:"not null;default:0" json:"attempts"` // 回查次数（1/5/15 分钟退避）
	ConfirmedAt        int64  `json:"confirmedAt"`
}

func (LeaseAction) TableName() string { return "lease_actions" }

// LeaseTrendPoint keeps the latest complete order snapshot in each UTC hour.
type LeaseTrendPoint struct {
	AccountID    uint  `gorm:"primaryKey;autoIncrement:false"`
	Hour         int64 `gorm:"primaryKey;autoIncrement:false"`
	CollectedAt  int64
	Orders       int
	RentCount    int
	ValueCount   int
	MatchedCount int
	RentFen      int64
	ValueFen     int64
	Permille     *float64
}

const LeasePricePlatformUUYP = "uuyp"

// LeaseReferencePrice stores the latest price per platform and full item name.
type LeaseReferencePrice struct {
	Platform   string `gorm:"primaryKey"`
	ItemName   string `gorm:"primaryKey"`
	PriceFen   int64
	Source     string
	ObservedAt int64
}
