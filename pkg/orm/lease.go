package orm

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/mattn/go-sqlite3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/CsJsss/CS2Ledger/pkg/model"
)

// ErrLeaseRevisionMismatch is returned when a policy update's expected
// revision does not match the stored one.
var ErrLeaseRevisionMismatch = errors.New("lease policy revision mismatch")

// ErrLeaseActionInFlight is returned when the partial unique index rejects a
// second unresolved lease action for the same resource.
var ErrLeaseActionInFlight = errors.New("lease action already in flight")

// LeaseInterface is the persistence surface for lease automation.
type LeaseInterface interface {
	LeaseMarketPrices([]string) (map[string]int64, error)
	SaveLeaseReferencePrices([]model.LeaseReferencePrice) error
	LeaseReferencePricesSince(string, int64) ([]model.LeaseReferencePrice, error)
	SaveLeaseTrend(*model.LeaseTrendPoint) error
	ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error)
	SaveLeaseSettings(*model.LeasePolicy, []model.LeasePolicy) error
	PendingLeaseAccounts() ([]uint, error)
	UnresolvedLeaseActions(accountID uint) ([]model.LeaseAction, error)
	BeginLeaseSend(*model.LeaseAction) (bool, error)
	CreateLeasePolicy(*model.LeasePolicy) error
	UpdateLeasePolicyWithRevision(*model.LeasePolicy) error
	FindLeasePoliciesByAccount(accountID uint) ([]model.LeasePolicy, error)
	ListEnabledLeaseAccountPolicies() ([]model.LeasePolicy, error)

	UpsertLeaseTarget(*model.LeaseTarget) error
	// PauseLeaseTarget sets/clears paused_reason on one target row without
	// touching any other column (price memory, cooldown, identity survive).
	PauseLeaseTarget(accountID uint, externalID, reason string) error
	UpdateLeaseTargetLastUrgeAt(accountID uint, externalID string, at int64) error
	// UpdateLeaseTargetByID updates one target row in place by primary key
	// (used when kind/external_id change, e.g. asset → listing conversion).
	UpdateLeaseTargetByID(*model.LeaseTarget) error
	FindLeaseTargetsByAccount(accountID uint) ([]model.LeaseTarget, error)
	// SaveLeaseRound persists targets and actions in one transaction; a
	// failure rolls back both.
	SaveLeaseRound([]model.LeaseTarget, []model.LeaseAction) error

	CreateLeaseAction(*model.LeaseAction) error
	// UpdateLeaseAction persists mutable fields of an existing action row.
	UpdateLeaseAction(*model.LeaseAction) error
	FindLeaseActionsByAccount(accountID uint, limit int) ([]model.LeaseAction, error)

	// ListLeaseBills lists bill records for one account within
	// AddTime ∈ [fromMs, toMs).
	ListLeaseBills(accountID uint, fromMs, toMs int64) ([]model.BillRecord, error)
}

func (o *ormImpl) CreateLeasePolicy(p *model.LeasePolicy) error {
	return o.db.Create(p).Error
}

// UpdateLeasePolicyWithRevision is a compare-and-swap on (id, account_id,
// revision); all mutable fields are written explicitly so false/0/nil
// values persist. On success the in-memory revision is incremented.
func (o *ormImpl) UpdateLeasePolicyWithRevision(p *model.LeasePolicy) error {
	overrides, err := json.Marshal(p.DepositOverrides)
	if err != nil {
		return err
	}
	ratios, err := json.Marshal(p.RentRatioOverrides)
	if err != nil {
		return err
	}
	updates := map[string]any{
		"max_change_bp": p.MaxChangeBP, "rent_ratio_overrides": string(ratios),
		"deposit_min_bp": p.DepositMinBP, "deposit_max_bp": p.DepositMaxBP, "deposit_overrides": string(overrides),
		"revision":            p.Revision + 1,
		"mode":                p.Mode,
		"enabled":             p.Enabled,
		"auth_list_normal":    p.AuthListNormal,
		"auth_reprice_normal": p.AuthRepriceNormal,
		"auth_reprice_sublet": p.AuthRepriceSublet,
		"auth_enable_sublet":  p.AuthEnableSublet,
		"min_rent_bp":         p.MinRentBP, "include_names": p.IncludeNames, "exclude_names": p.ExcludeNames,
		"min_daily_rent_fen":    p.MinDailyRentFen,
		"max_daily_rent_fen":    p.MaxDailyRentFen,
		"coefficient_bp":        p.CoefficientBP,
		"pricing_mode":          p.PricingMode,
		"long_enabled":          p.LongEnabled,
		"long_lease_days":       p.LongLeaseDays,
		"deposit_position_bp":   p.DepositPositionBP,
		"max_days":              p.MaxDays,
		"compensation_type":     p.CompensationType,
		"cycle_minutes":         p.CycleMinutes,
		"timezone":              p.Timezone,
		"round_cap":             p.RoundCap,
		"urge_interval_minutes": p.UrgeIntervalMinutes,
	}
	res := o.db.Model(&model.LeasePolicy{}).
		Where("id = ? AND account_id = ? AND scope_type = ? AND scope_id = ? AND revision = ?", p.ID, p.AccountID, p.ScopeType, p.ScopeID, p.Revision).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeaseRevisionMismatch
	}
	p.Revision++
	return nil
}

func (o *ormImpl) FindLeasePoliciesByAccount(accountID uint) ([]model.LeasePolicy, error) {
	var policies []model.LeasePolicy
	err := o.db.Where("account_id = ?", accountID).Order("id").Find(&policies).Error
	return policies, err
}

func (o *ormImpl) ListEnabledLeaseAccountPolicies() ([]model.LeasePolicy, error) {
	var policies []model.LeasePolicy
	err := o.db.Where("scope_type = ? AND enabled = ?", model.LeaseScopeAccount, true).
		Order("account_id").Find(&policies).Error
	return policies, err
}

var leaseTargetUpsertColumns = []string{
	"asset_id", "order_id", "commodity_id", "template_id", "category",
	"auto_listed", "channel", "eligible", "expires_at", "observed_at", "fingerprint",
	"last_confirmed_price", "first_confirmed_price", "first_confirmed_at",
	"last_confirmed_long_price", "first_confirmed_long_price", "first_confirmed_long_at",
	"last_price_change_at", "paused_reason", "next_check_at", "last_urge_at", "updated_at",
}

func upsertLeaseTarget(db *gorm.DB, t *model.LeaseTarget) error {
	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "account_id"}, {Name: "kind"}, {Name: "external_id"},
		},
		DoUpdates: clause.AssignmentColumns(leaseTargetUpsertColumns),
	}).Create(t).Error
}

func (o *ormImpl) UpsertLeaseTarget(t *model.LeaseTarget) error {
	return upsertLeaseTarget(o.db, t)
}

func (o *ormImpl) PauseLeaseTarget(accountID uint, externalID, reason string) error {
	return o.db.Model(&model.LeaseTarget{}).
		Where("account_id = ? AND external_id = ?", accountID, externalID).
		Updates(map[string]any{"paused_reason": reason, "next_check_at": 0}).Error
}

func (o *ormImpl) UpdateLeaseTargetLastUrgeAt(accountID uint, externalID string, at int64) error {
	return o.db.Model(&model.LeaseTarget{}).
		Where("account_id = ? AND kind = ? AND external_id = ?", accountID, "order", externalID).
		Update("last_urge_at", at).Error
}

func (o *ormImpl) UpdateLeaseTargetByID(t *model.LeaseTarget) error {
	updates := map[string]any{
		"auto_listed": t.AutoListed, "kind": t.Kind, "external_id": t.ExternalID,
		"asset_id": t.AssetID, "order_id": t.OrderID, "commodity_id": t.CommodityID,
		"template_id": t.TemplateID, "category": t.Category, "channel": t.Channel,
		"eligible": t.Eligible, "expires_at": t.ExpiresAt, "observed_at": t.ObservedAt,
		"fingerprint":                t.Fingerprint,
		"last_confirmed_price":       t.LastConfirmedPrice,
		"first_confirmed_price":      t.FirstConfirmedPrice,
		"first_confirmed_at":         t.FirstConfirmedAt,
		"last_confirmed_long_price":  t.LastConfirmedLongPrice,
		"first_confirmed_long_price": t.FirstConfirmedLongPrice,
		"first_confirmed_long_at":    t.FirstConfirmedLongAt,
		"last_price_change_at":       t.LastPriceChangeAt,
		"paused_reason":              t.PausedReason, "next_check_at": t.NextCheckAt,
		"last_urge_at": t.LastUrgeAt,
	}
	return o.db.Model(&model.LeaseTarget{}).Where("id = ?", t.ID).Updates(updates).Error
}

func (o *ormImpl) FindLeaseTargetsByAccount(accountID uint) ([]model.LeaseTarget, error) {
	var targets []model.LeaseTarget
	err := o.db.Where("account_id = ?", accountID).Order("id").Find(&targets).Error
	return targets, err
}

func (o *ormImpl) SaveLeaseRound(targets []model.LeaseTarget, actions []model.LeaseAction) error {
	return o.db.Transaction(func(tx *gorm.DB) error {
		for i := range targets {
			if err := upsertLeaseTarget(tx, &targets[i]); err != nil {
				return err
			}
		}
		for i := range actions {
			if err := tx.Create(&actions[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (o *ormImpl) CreateLeaseAction(a *model.LeaseAction) error {
	err := o.db.Create(a).Error
	if err == nil {
		return nil
	}
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) && sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique {
		msg := sqliteErr.Error()
		// Only the partial "one unresolved action per resource/asset" indexes
		// mean an in-flight conflict; other unique failures must surface.
		if strings.Contains(msg, "lease_actions.resource_key") || strings.Contains(msg, "lease_actions.asset_id") {
			return ErrLeaseActionInFlight
		}
	}
	return err
}

func (o *ormImpl) UpdateLeaseAction(a *model.LeaseAction) error {
	updates := map[string]any{
		"receipt_commodity_id": a.ReceiptCommodityID, "status": a.Status,
		"reason":       a.Reason,
		"attempts":     a.Attempts,
		"confirmed_at": a.ConfirmedAt,
		"desired_json": a.DesiredJSON,
	}
	return o.db.Model(&model.LeaseAction{}).Where("id = ?", a.ID).Updates(updates).Error
}

func (o *ormImpl) FindLeaseActionsByAccount(accountID uint, limit int) ([]model.LeaseAction, error) {
	var actions []model.LeaseAction
	q := o.db.Where("account_id = ?", accountID).Order("id DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	err := q.Find(&actions).Error
	return actions, err
}

func (o *ormImpl) ListLeaseBills(accountID uint, fromMs, toMs int64) ([]model.BillRecord, error) {
	var bills []model.BillRecord
	q := o.db.Where("add_time >= ? AND add_time < ? AND type_id IN ?", fromMs, toMs, []int{model.BillTypeRentalIncome, model.BillTypeRenewalRental, model.BillTypeRentalFee})
	if accountID == 0 {
		q = q.Where("account_id IN (?)", o.db.Model(&model.Account{}).Select("id"))
	} else {
		q = q.Where("account_id = ?", accountID)
	}
	err := q.Order("add_time, id").Find(&bills).Error
	return bills, err
}

// SaveLeaseSettings replaces only scopes editable by the dialog. Template
// rules have a separate owner. The account revision guards the whole edit.
func (o *ormImpl) SaveLeaseSettings(p *model.LeasePolicy, scopes []model.LeasePolicy) error {
	return o.db.Transaction(func(tx *gorm.DB) error {
		repo := &ormImpl{db: tx}
		if p.ID == 0 {
			if err := repo.CreateLeasePolicy(p); err != nil {
				return err
			}
		} else if err := repo.UpdateLeasePolicyWithRevision(p); err != nil {
			return err
		}
		kinds := []string{model.LeaseScopeItem, model.LeaseScopeExclude, model.LeaseScopeCategory, model.LeaseScopeTemplate}
		if err := tx.Unscoped().Where("account_id = ? AND scope_type IN ?", p.AccountID, kinds).Delete(&model.LeasePolicy{}).Error; err != nil {
			return err
		}
		if len(scopes) == 0 {
			return nil
		}
		return tx.CreateInBatches(&scopes, 100).Error
	})
}

func (o *ormImpl) PendingLeaseAccounts() ([]uint, error) {
	var ids []uint
	err := o.db.Model(&model.LeaseAction{}).Distinct("account_id").
		Where("status IN ? AND attempts <= ?", []string{"pending", "sending", "accepted", "unknown"}, model.LeaseMaxRecheckAttempts).
		Pluck("account_id", &ids).Error
	return ids, err
}

// BeginLeaseSend makes the final authorization check and pending → sending
// transition one SQLite statement, without holding a transaction over HTTP.
func (o *ormImpl) BeginLeaseSend(a *model.LeaseAction) (bool, error) {
	policy := o.db.Model(&model.LeasePolicy{}).Select("1").Where("account_id = ? AND scope_type = ? AND scope_id = '' AND enabled = ? AND mode = ? AND revision = ?", a.AccountID, model.LeaseScopeAccount, true, model.LeaseModeManaged, a.PolicyRevision)
	res := o.db.Model(&model.LeaseAction{}).Where("id = ? AND status = 'pending' AND EXISTS (?)", a.ID, policy).Update("status", "sending")
	return res.RowsAffected == 1, res.Error
}

func (o *ormImpl) UnresolvedLeaseActions(accountID uint) ([]model.LeaseAction, error) {
	var actions []model.LeaseAction
	err := o.db.Where("account_id = ? AND status IN ?", accountID, []string{"pending", "sending", "accepted", "unknown"}).Find(&actions).Error
	return actions, err
}

func (o *ormImpl) SaveLeaseTrend(point *model.LeaseTrendPoint) error {
	return o.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "account_id"}, {Name: "hour"}},
		UpdateAll: true,
		Where:     clause.Where{Exprs: []clause.Expression{gorm.Expr("excluded.collected_at >= lease_trend_points.collected_at")}},
	}).Create(point).Error
}

func (o *ormImpl) ListLeaseTrend(accountID uint) ([]model.LeaseTrendPoint, error) {
	var rows []model.LeaseTrendPoint
	err := o.db.Where("account_id = ?", accountID).Order("hour DESC").Limit(720).Find(&rows).Error
	slices.Reverse(rows)
	return rows, err
}

func (o *ormImpl) SaveLeaseReferencePrices(rows []model.LeaseReferencePrice) error {
	if len(rows) == 0 {
		return nil
	}
	return o.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "platform"}, {Name: "item_name"}},
		DoUpdates: clause.AssignmentColumns([]string{"price_fen", "source", "observed_at"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "excluded.observed_at > lease_reference_prices.observed_at"}}},
	}).CreateInBatches(rows, 150).Error
}

func (o *ormImpl) LeaseReferencePricesSince(platform string, since int64) ([]model.LeaseReferencePrice, error) {
	var rows []model.LeaseReferencePrice
	err := o.db.Where("platform = ? AND observed_at >= ?", platform, since).Find(&rows).Error
	return rows, err
}

// LeaseMarketPrices reads the automatic CSQAQ feed. Prices in market_prices are yuan.
func (o *ormImpl) LeaseMarketPrices(names []string) (map[string]int64, error) {
	var rows []struct {
		MarketHashName string
		PriceFen       int64
	}
	err := o.db.Table("market_prices").
		Select("market_hash_name, CAST(ROUND(youpin_price * 100) AS INTEGER) AS price_fen").
		Where("market_hash_name IN ? AND youpin_price > 0", names).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	prices := make(map[string]int64, len(rows))
	for _, row := range rows {
		prices[row.MarketHashName] = row.PriceFen
	}
	return prices, nil
}
