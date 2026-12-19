package youpin

import "github.com/CsJsss/CS2Ledger/pkg/platform"

// Youpin lease API contract constants, defined once from captured responses.
const (
	leasePageCap    = 500 // 分页保护：超过即判定不完整
	youpinGameID    = "730"
	youpinGameIDInt = 730

	// out/list order status / sub-status codes.
	orderStatusRenting           = int64(160)
	orderStatusReturning         = int64(200) // generic "归还中", not sublet-specific
	orderSubStatusRenting        = int64(1008)
	orderSubStatusSubletTransfer = int64(1065) // "转交中": sublet awaiting previous renter shipment

	orderSubStatusNameTransfer = "转交中"

	// Request constants.
	soonDuePageCode = "CAN_ENABLE_SUBLET_LIST"
	urgeButtonType  = "3"

	// Youpin business codes handled explicitly.
	apiCodeSessionExpired = 84101
	apiCodeRateLimited    = 84104
	apiCodeEmptyList      = 9004001
)

const soonDueChannel platform.LeaseChannel = "soon_due"
