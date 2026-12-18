package analytics

import (
	"path/filepath"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/orm"
	"github.com/CsJsss/CS2Ledger/pkg/platform"
	"github.com/CsJsss/CS2Ledger/pkg/platform/csqaq"
	"github.com/CsJsss/CS2Ledger/pkg/utils/logfx"
	"go.uber.org/fx"
)

type service struct {
	log          *logfx.Logger
	db           *orm.GormDB
	ormIntf      orm.ORMInterface
	csqaqCli     *csqaq.Client
	config       Config
	goodInfoPath string
}

// NewService creates a new analytics service.
func NewService(
	log *logfx.Logger,
	db *orm.GormDB,
	ormIntf orm.ORMInterface,
) *service {
	return &service{
		log:          log,
		db:           db,
		ormIntf:      ormIntf,
		config:       DefaultConfig(),
		goodInfoPath: filepath.Join("data", "csqaq", "good_info.json"),
	}
}

// SetCsqaqClient sets the csqaq client externally (e.g. from the app boot sequence).
func (s *service) SetCsqaqClient(cli *csqaq.Client) {
	s.csqaqCli = cli
}

func (s *service) ensureClient() {
	if s.csqaqCli != nil {
		return
	}
	var acc model.Account
	if err := s.db.Where("platform = ? AND deleted_at IS NULL", platform.PlatformCsqaq).First(&acc).Error; err != nil {
		s.log.Debug("analytics: no csqaq account found")
		return
	}
	s.csqaqCli = csqaq.New(acc.Cookie, s.log)
	s.log.Info("analytics: csqaq client ready", "account", acc.Name)
}

// Module is the fx module for the analytics service.
var Module = fx.Module("analytics",
	logfx.WithComponent("analytics"),
	fx.Provide(
		NewService,
		fx.Annotate(func(s *service) AnalyticsInterface { return s }, fx.As(new(AnalyticsInterface))),
	),
)
