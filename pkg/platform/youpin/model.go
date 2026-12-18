package youpin

import "encoding/json"

// youpinResponse is a generic envelope for YouPin API responses.
type youpinResponse[T any] struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data"`
}

type youpinBuyProduct struct {
	AssertID          int64       `json:"assertId"`
	CommodityID       int64       `json:"commodityId"`
	CommodityName     string      `json:"commodityName"`
	CommodityHashName string      `json:"commodityHashName"` // market hash name, e.g. "M4A4 | Asiimov (Field-Tested)"
	Price             json.Number `json:"price"`             // 元, e.g. 1610.00
	CommodityAmount   json.Number `json:"commodityAmount"`   // 该商品总价 (元)
	CommodityAbrade   string      `json:"commodityAbrade"`   // 磨损度
	ExteriorName      string      `json:"exteriorName"`      // 磨损范围 (e.g., 久经沙场)
	RarityName        string      `json:"rarityName"`        // 稀有度
	ItemSetName       string      `json:"itemSetName"`       // 套装
	TypeName          string      `json:"typeName"`          // 武器类型
	PaintIndex        int         `json:"paintIndex"`
	PaintSeed         int         `json:"paintSeed"`
}

type youpinBuyOrder struct {
	ID              string             `json:"id"`
	OrderID         int64              `json:"orderId"`
	BuyerUserID     int64              `json:"buyerUserId"`
	FinishOrderTime int64              `json:"finishOrderTime"`
	OrderStatusName string             `json:"orderStatusName"`
	CommodityNum    int                `json:"commodityNum"`
	TotalAmount     int64              `json:"totalAmount"` // 订单总价 (分)
	ProductList     []youpinBuyProduct `json:"productDetailList"`
}

type youpinBuyPageData struct {
	OrderList   []youpinBuyOrder `json:"orderList"`
	TotalCount  int              `json:"total"`
	OrderRevert any              `json:"orderRevertInfo"`
}

type youpinSellOrder struct {
	OrderNo         string      `json:"orderNo"`
	FinishOrderTime int64       `json:"finishOrderTime"`
	PaymentAmount   json.Number `json:"paymentAmount"`  // 收款金额 (元)
	TotalFeeAmount  json.Number `json:"totalFeeAmount"` // 手续费 (元)
	TotalAmount     json.Number `json:"totalAmount"`    // 订单总价 (元)
	CommodityNum    int         `json:"commodityNum"`
	OrderStatusName string      `json:"orderStatusName"`
	ProductDetail   struct {
		AssertID          int64       `json:"assertId"`
		CommodityID       int64       `json:"commodityId"`
		CommodityName     string      `json:"commodityName"`
		CommodityHashName string      `json:"commodityHashName"` // market hash name
		Price             json.Number `json:"price"`             // 单价 (元)
		CommodityAmount   json.Number `json:"commodityAmount"`   // 单品总价 (元)
		CommodityAbrade   string      `json:"commodityAbrade"`   // 磨损度
		ExteriorName      string      `json:"exteriorName"`      // 磨损范围
		RarityName        string      `json:"rarityName"`        // 稀有度
		ItemSetName       string      `json:"itemSetName"`       // 套装
		TypeName          string      `json:"typeName"`          // 武器类型
		PaintIndex        int         `json:"paintIndex"`
		PaintSeed         int         `json:"paintSeed"`
	} `json:"productDetail"`
}

type youpinSellPageData struct {
	OrderList   []youpinSellOrder `json:"orderList"`
	TotalCount  int               `json:"total"`
	OrderRevert any               `json:"orderRevertInfo"`
}

// --- Balance ---

type youpinBalanceResponse struct {
	Code      int             `json:"code"`
	Msg       string          `json:"msg"`
	Timestamp int64           `json:"timestamp"`
	Data      json.RawMessage `json:"data"`
}

// Only decode the totals we use. Display and withdrawal flags vary by account.
type youpinBalanceData struct {
	PurchaseBalance      string `json:"purchaseBalance"`
	AvailableTotalAmount string `json:"availableTotalAmount"`
	TradeOnlyTotalAmount string `json:"tradeOnlyTotalAmount"`
	FrozeTotalAmount     string `json:"frozeTotalAmount"`
}

// --- Bill / Fund Flow ---

type youpinBillItem struct {
	TypeID    int    `json:"typeId"`
	TypeName  string `json:"typeName"`
	ThisMoney string `json:"thisMoney"` // 元, e.g. "-426.00"
	OrderNo   string `json:"orderNo"`
	AddTime   string `json:"addTime"` // "2026-05-17 11:49:30"
}

type youpinBillPageData struct {
	Total    int              `json:"total"`
	DataList []youpinBillItem `json:"dataList"`
}
