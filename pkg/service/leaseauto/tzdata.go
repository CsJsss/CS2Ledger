package leaseauto

// Windows has no system IANA timezone database; embed one so policy
// timezone validation (time.LoadLocation) and policy-timezone day
// boundaries work on every platform.
import _ "time/tzdata"
