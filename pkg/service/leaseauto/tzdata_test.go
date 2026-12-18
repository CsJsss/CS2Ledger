package leaseauto

import (
	"testing"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

// TestValidatePolicy_AcceptsShanghai guards the Windows regression: the
// shipped binary embeds the IANA tzdata (see tzdata.go), because on
// Windows neither a system zoneinfo directory nor the build machine's
// GOROOT zoneinfo.zip exists at runtime. Asia/Shanghai must always
// validate.
func TestValidatePolicy_AcceptsShanghai(t *testing.T) {
	p := model.LeasePolicy{
		ScopeType: model.LeaseScopeAccount, ScopeID: "",
		Timezone: "Asia/Shanghai", CycleMinutes: 30,
	}
	if err := validatePolicy(p); err != nil {
		t.Fatalf("Asia/Shanghai must validate: %v", err)
	}
}
