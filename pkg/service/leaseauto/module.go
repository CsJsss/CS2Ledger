package leaseauto

import (
	"time"

	"go.uber.org/fx"

	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
)

var Module = fx.Module("leaseauto",
	logfx.WithComponent("leaseauto"),
	fx.Provide(
		NewReaderFactory,
		NewWriterFactory,
		func() func() time.Time { return time.Now },
		NewService,
		func(s *service) LeaseInterface { return s },
		NewDefaultScheduler,
	),
)
