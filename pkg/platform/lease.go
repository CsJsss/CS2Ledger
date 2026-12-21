package platform

import (
	"context"
	"strings"
)

// LeaseChannel distinguishes the normal lease channel from the zero-CD
// (sublet) channel on YouPin.
type LeaseChannel string

const (
	LeaseChannelNormal LeaseChannel = "lease"
	LeaseChannelZeroCD LeaseChannel = "zero_cd"
)

// LeaseSource identifies one list inside a lease snapshot, used for
// per-source completeness flags.
type LeaseSource string

const (
	LeaseSourceInventory LeaseSource = "inventory"
	LeaseSourceLeasedOut LeaseSource = "leased_out"
	LeaseSourceSublet    LeaseSource = "sublet"   // 可开启转租订单
	LeaseSourceListings  LeaseSource = "listings" // lease + zero_cd 两渠道整体
	LeaseSourceSoonDue   LeaseSource = "soon_due" // 可选 0CD 临期列表
)

// Normalized lease category identifiers. LeaseCategory only accepts known
// base names; unknown items stay uncategorized and are never auto-included.
const (
	LeaseCategoryKnife   = "knife"
	LeaseCategoryGloves  = "gloves"
	LeaseCategoryAgent   = "agent"
	LeaseCategoryRifle   = "rifle"
	LeaseCategoryUnknown = "unknown"
)

// IsLeaseCategory reports whether category is one of the supported lease
// category identifiers.
func IsLeaseCategory(category string) bool {
	switch category {
	case LeaseCategoryKnife, LeaseCategoryGloves, LeaseCategoryAgent, LeaseCategoryRifle:
		return true
	default:
		return false
	}
}

// SameOptionalInt64 reports whether two optional amounts are equal (both nil
// or the same value).
func SameOptionalInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// LeaseInventoryItem is one own-inventory item from GetUserInventoryDataListV3
// (ItemsInfos).
type LeaseInventoryItem struct {
	AssetID          string
	ItemName         string
	TemplateID       string
	Category         string        // knife | gloves | agent | rifle | unknown
	DepositRange     *DepositRange // 逐件平台规则，无法核实则 nil
	MarkPrice        int64         // 分
	Tradable         bool
	TradableAt       int64 // unix ms，0 = 未知（交易解锁时间，联调确认字段）
	AssetStatus      int64
	Leasable         bool // explicit per-item permission
	LeaseFlagMissing bool // missing IsCanLease is distinct from an explicit denial
}

// LeaseOrder is an active leased-out order (lease/out/list orderDataList);
// terminal states are excluded by the adapter.
type LeaseOrder struct {
	MarketHashName        string
	LeaseDays             int // 订单租期（天），0 表示未知
	DailyRentFen          *int64
	SubletPendingDelivery bool
	PendingDelivery       bool
	ReferencePrice        int64 // 分，缺失为 0
	OrderID               string
	AssetID               string
	TemplateID            string
	ItemName              string
	OrderStatus           string // 平台订单状态文案，例如 租赁中/白玩中/归还中
	SubletEnabled         *bool  // 0CD 转租开关；nil 表示平台未明确返回
	Category              string // knife | gloves | agent | rifle | unknown
	ExpiresAt             int64  // unix ms, 0 = 未知
}

// LeaseOrderSummary is the platform-provided aggregate over the leased-out
// order query (order/lease/out/list statisticsDataDesc). It covers the whole
// query, not just the returned page.
type LeaseOrderSummary struct {
	Orders   int   // 件数
	RentFen  int64 // 总租金，分/天
	ValueFen int64 // 价值，分
}

// SubletCandidate is an order that can enable zero-CD sublet
// (sublet/canEnable/list orderDataList).
type SubletCandidate struct {
	ReferencePrice int64 // 分，缺失为 0
	OrderID        string
	AssetID        string
	ItemName       string
	TemplateID     string
	Category       string // knife | gloves | agent | rifle | unknown
}

// LeaseListing is one on-shelf leased commodity from the lease or zeroCDLease
// channel.
type LeaseListing struct {
	SoonDue                 bool
	FreeRent                bool // 免费租 tag（联调确认字段名）；命中时平台封顶租金
	MissingShortRent        bool
	MissingDeposit          bool
	CommodityID             string // 来自响应 `id`；参考实现称为 orderNo，边界处明确重命名
	AssetID                 string // steamAssetId
	TemplateID              string // templateId
	ItemName                string
	Category                string // knife | gloves | agent | rifle | unknown
	Channel                 LeaseChannel
	ShortDailyRent          int64  // 分/天
	LongDailyRent           *int64 // 分/天；响应 0 或缺省 → nil
	Deposit                 int64  // 分
	MaxDays                 int64  // leaseMaxDays
	CanSell                 bool   // commodityCanSell（B 阶段保留售价校验用）
	PlatformMaxDailyRentFen int64  // 平台日租上限（分），0 = 未知；免费租通常为 71
	ReferencePrice          int64  // 分；仅移除已识别的货币前缀
}

// Missing terms must not be interpreted as confirmed zero amounts.
func (l LeaseListing) MissingTerms() bool { return l.MissingShortRent || l.MissingDeposit }

// DepositRange is the platform-allowed deposit range for one item.
type DepositRange struct {
	MinFen    int64
	MaxFen    int64
	StepFen   int64
	OriginFen int64 // 区间起点（非零步长时的合法起点）
}

// OrderTodo is a personal platform reminder, independent of lease automation.
type OrderTodo struct {
	OrderNo  string
	ItemName string
	Message  string
}

// LeaseSnapshot records all read-side lists with per-source completeness and
// collection time.
type LeaseSnapshot struct {
	OrderTodos       []OrderTodo
	CollectedAt      int64 // unix ms
	Inventory        []LeaseInventoryItem
	LeasedOut        []LeaseOrder
	LeasedOutSummary *LeaseOrderSummary
	SubletCandidates []SubletCandidate
	Listings         []LeaseListing
	Complete         map[LeaseSource]bool
	Errors           []string
}

// QuoteKey identifies a market to fetch lease quotes for. Same key ⇒ same
// quotes shared within one round.
type QuoteKey struct {
	TemplateID    string
	LongLeaseDays int64 // 长租报价天数，0 = 不携带（联调确认字段名）
}

// Quote is one on-shelf lease offer from the market for a template.
type Quote struct {
	CommodityID    string
	ItemName       string
	TemplateID     string
	ShortDailyRent int64
	LongDailyRent  *int64
	Deposit        int64
	FetchedAt      int64 // unix ms
}

// TargetRef points at one object for a targeted re-query.
type TargetRef struct {
	Kind        string // "listing" | "order" | "asset"
	CommodityID string
	OrderID     string
	AssetID     string
}

// LiveState is the result of a targeted re-query.
type LiveState struct {
	SoonDue          bool
	Inventory        *LeaseInventoryItem
	Deposit, MaxDays int64
	CanSell          bool
	Channel          LeaseChannel
	Found            bool
	Kind             string
	CommodityID      string
	OrderID          string
	AssetID          string
	ExpiresAt        int64
	ShortDailyRent   int64
	LongDailyRent    *int64
	SourceComplete   bool
}

// ReceiptStatus classifies one submitted write: explicitly rejected,
// accepted by the platform, or of unknown outcome.
type ReceiptStatus string

const (
	ReceiptRejected ReceiptStatus = "rejected" // 明确拒绝
	ReceiptAccepted ReceiptStatus = "accepted" // 已受理
	ReceiptUnknown  ReceiptStatus = "unknown"  // 结果未知
)

// ItemResult is the per-item outcome of a submitted write.
type ItemResult struct {
	ResourceKey    string // CommodityID / AssetID / OrderID
	Status         ReceiptStatus
	Reason         string // 拒绝原因 / 平台 Message
	NewCommodityID string // ListAsset 回读的新商品 ID
}

// Receipt summarizes a submission. Summary rule: any unknown → unknown;
// else any rejected → rejected; all accepted → accepted.
type Receipt struct {
	Status ReceiptStatus
	Items  []ItemResult
	// ZeroCD carries the effective 0CD pricing config submitted with an
	// accepted listing/reprice so the executor can verify read-back terms.
	ZeroCD *ListZeroCDConfig
}

// ZeroCDCustomPricingReason tells the executor that a listing uses
// user-fixed custom 0CD short/long rents and must not be auto-repriced.
const ZeroCDCustomPricingReason = "挂单 0CD 使用自定义短长租价，按用户固定价格不自动调价"

// ZeroCDTerms is the listing's zero-CD configuration read back from the
// reprice precheck (zeroCDRentConfigMap). Switch must be 1 for any zero-CD
// write; PricingType/MinCoefficient preserve the account's existing dynamic
// pricing configuration. Custom short/long pricing (PricingType=1) is
// user-fixed and is skipped by automation.
type ZeroCDTerms struct {
	Switch            int64 // zeroCDRentSwitch: 1=开启 0=关闭
	PricingType       int64 // pricingType: 0=市场动态定价，1=自定义短长租价
	PricingMinPercent int64 // marketDynamicPricingMinCoefficient, e.g. 90 or 95
	HasPricingType    bool  // whether pricingType was present and parseable
	HasMinCoefficient bool  // whether marketDynamicPricingMinCoefficient was present and parseable
}

// RepriceTerms are the preserved (non-rent) terms read back by the precheck.
type RepriceTerms struct {
	DepositFen       int64  // LeaseDeposit
	MaxDays          int64  // LeaseMaxDays
	CanSell          bool   // IsCanSold
	SellPriceFen     *int64 // IsCanSold=true 时必填，缺失则拒绝
	CompensationType *int64
	IsCanLease       bool
	CurrentShortFen  int64
	CurrentLongFen   *int64       // 回读的原长租价
	ZeroCD           *ZeroCDTerms // 挂单 0CD 租金配置（可能缺失）
}

// RepriceRequest updates rents and optionally extends a sublet listing. Preserve
// carries the original terms read back by the precheck.
type RepriceRequest struct {
	ZeroCD          *ListZeroCDConfig
	BeforeSubmit    func() error // after the network precheck, immediately before PUT
	StrictPreserve  bool         // compare optional sale and compensation terms, including nil
	Channel         LeaseChannel // optional channel hint; zero-CD writes must be verified separately
	CommodityID     string
	DesiredShortFen int64
	DesiredMaxDays  *int64 // nil = 保留原租期
	DesiredLongFen  *int64 // nil = 保留原长租价（预检回读）
	Preserve        RepriceTerms
}

// ListZeroCDConfig carries the zero-CD option for a new lease listing
// (App「增值服务-0CD」). PricingType 0=市场动态定价、1=自定义；
// PricingMinPercent 仅在动态定价时有效。
type ListZeroCDConfig struct {
	PricingType       int64
	PricingMinPercent int64
}

// ListRequest lists one idle asset on the normal lease channel.
type ListRequest struct {
	BeforeSubmit     func() error // after local checks, immediately before POST
	AssetID          string
	ShortFen         int64
	LongFen          *int64
	DepositFen       int64
	MaxDays          int64
	CompensationType *int64
	ZeroCD           *ListZeroCDConfig // nil = 普通上架，不带 0CD 配置
}

// SubletRequest enables zero-CD sublet for one order.
type SubletRequest struct {
	BeforeSubmit      func() error
	OrderID           string
	PricingMinPercent int64
}

// LeaseWriter is the optional write capability interface. An error return
// means the outcome is unknown (the executor maps it to ReceiptUnknown).
type LeaseWriter interface {
	Reprice(ctx context.Context, req RepriceRequest) (Receipt, error)
	ListAsset(ctx context.Context, req ListRequest) (Receipt, error)
	EnableSublet(ctx context.Context, req SubletRequest) (Receipt, error)
}

// UrgeDeliveryRequest asks the platform to remind the current renter to ship
// a sublet order to the next renter. It is a manual, user-triggered write.
type UrgeDeliveryRequest struct {
	OrderID string
}

// LeaseUrger is the optional capability for urging a pending sublet
// delivery. It is separate from LeaseWriter so guarded writers (such as gray
// wrappers) do not inherit it unless explicitly allowed.
type LeaseUrger interface {
	UrgeDelivery(ctx context.Context, req UrgeDeliveryRequest) (Receipt, error)
}

// LeaseReader is an optional capability interface implemented by platform
// clients that support lease automation reads. It is NOT part of the base
// Client interface — clients that do not support leases simply don't
// implement it. The read-only preview never depends on a writer.
type LeaseReader interface {
	Snapshot(ctx context.Context) (LeaseSnapshot, error)
	// OrderSnapshot re-queries only the leased-out and sublet-candidate
	// lists; all other sources are marked incomplete.
	OrderSnapshot(ctx context.Context) (LeaseSnapshot, error)
	Quotes(ctx context.Context, key QuoteKey) ([]Quote, error)
	Inspect(ctx context.Context, ref TargetRef) (LiveState, error)
}

// LeaseCategory only accepts known base names. Skin finishes, stickers and
// free-form suffixes must never authorize inventory by substring.
func LeaseCategory(name string) string {
	base, _, _ := strings.Cut(name, "|")
	base = strings.TrimSpace(strings.NewReplacer("（★）", "", "(★)", "", "★", "", "（StatTrak™）", "", "StatTrak™", "").Replace(base))
	switch base {
	case "匕首", "刀具", "刺刀", "M9 刺刀", "M9刺刀", "爪子刀", "折叠刀", "穿肠刀", "蝴蝶刀", "猎杀者匕首", "弯刀", "鲍伊猎刀", "暗影双匕", "熊刀", "折刀", "短剑", "锯齿爪刀", "系绳匕首", "求生匕首", "流浪者匕首", "骷髅匕首", "海豹短刀", "廓尔喀刀", "经典刀":
		return LeaseCategoryKnife
	case "手套", "运动手套", "驾驶手套", "专业手套", "摩托手套", "裹手", "血猎手套", "九头蛇手套", "狂牙手套":
		return LeaseCategoryGloves
	case "AK-47", "M4A4", "M4A1-S", "AWP":
		return LeaseCategoryRifle
	default:
		// 探员的基名是品质前缀（初级/中级/高级/特级/卓越探员），
		// 基名以「探员」结尾即可精确命中，不依赖子串。
		if strings.HasSuffix(base, "探员") {
			return LeaseCategoryAgent
		}
		return LeaseCategoryUnknown
	}
}
