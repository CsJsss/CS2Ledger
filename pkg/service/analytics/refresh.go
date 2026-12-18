package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/CsJsss/CS2Ledger/pkg/model"
	"github.com/CsJsss/CS2Ledger/pkg/platform/csqaq"
)

// GoodInfoEntry is a single entry in good_info.json.
type GoodInfoEntry struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	MarketHashName string `json:"market_hash_name"`
}

var platformKeys = []string{"buff", "yyyp", "c5", "igxe", "eco"}

type platformPrices struct {
	sellPrice float64
	buyPrice  float64
	sellNum   int
	buyNum    int
}

func (s *service) loadGoodInfo() ([]GoodInfoEntry, error) {
	data, err := os.ReadFile(s.goodInfoPath)
	if err != nil {
		return nil, fmt.Errorf("read good_info.json: %w", err)
	}
	var entries []GoodInfoEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse good_info.json: %w", err)
	}
	return entries, nil
}

func (s *service) filterGoodIDs(entries []GoodInfoEntry, patterns []string) []int {
	if len(patterns) == 0 {
		return nil
	}

	var regexps []*regexp.Regexp
	for _, p := range patterns {
		expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*") + "$"
		r, err := regexp.Compile(expr)
		if err != nil {
			s.log.Warn("analytics: invalid name regex", "pattern", p, "err", err)
			continue
		}
		regexps = append(regexps, r)
	}
	if len(regexps) == 0 {
		return nil
	}

	seen := make(map[int]bool)
	var ids []int
	for _, e := range entries {
		if seen[e.ID] {
			continue
		}
		for _, r := range regexps {
			if r.MatchString(e.Name) || r.MatchString(e.MarketHashName) {
				seen[e.ID] = true
				ids = append(ids, e.ID)
				break
			}
		}
	}
	return ids
}

func (s *service) getPrices(d csqaq.GoodsDetail, plat string) platformPrices {
	switch plat {
	case "buff":
		return platformPrices{d.BuffSellPrice, d.BuffBuyPrice, d.BuffSellNum, d.BuffBuyNum}
	case "yyyp":
		return platformPrices{d.YyypSellPrice, d.YyypBuyPrice, d.YyypSellNum, d.YyypBuyNum}
	case "c5":
		return platformPrices{d.C5SellPrice, d.C5BuyPrice, d.C5SellNum, d.C5BuyNum}
	case "igxe":
		return platformPrices{d.IgxeSellPrice, d.IgxeBuyPrice, d.IgxeSellNum, d.IgxeBuyNum}
	case "eco":
		return platformPrices{d.EcoSellPrice, d.EcoBuyPrice, d.EcoSellNum, d.EcoBuyNum}
	default:
		return platformPrices{}
	}
}

func (s *service) computeBestStrategy(d csqaq.GoodsDetail) (buyPlat string, buyPrice float64, sellPlat string, sellPrice float64, maxSpread float64, maxSpreadRate float64) {
	for _, bp := range platformKeys {
		buy := s.getPrices(d, bp)
		if buy.buyPrice <= 0 || buy.buyNum <= 0 {
			continue
		}
		for _, sp := range platformKeys {
			sell := s.getPrices(d, sp)
			if sell.sellPrice <= 0 || sell.sellNum <= 0 {
				continue
			}

			feeRate := s.config.PlatformFees[sp]
			netSpread := sell.sellPrice*(1-feeRate) - buy.buyPrice
			spreadRate := netSpread / buy.buyPrice

			if spreadRate > maxSpreadRate {
				maxSpreadRate = spreadRate
				maxSpread = netSpread
				buyPlat, buyPrice = bp, buy.buyPrice
				sellPlat, sellPrice = sp, sell.sellPrice
			}
		}
	}
	return
}

// emitProgress sends a progress event via Wails runtime.
func (s *service) emitProgress(ctx context.Context, current, total int) error {
	runtime.EventsEmit(ctx, "price-refresh-progress", current, total)
	return nil
}

// parseStringID parses a string platform ID to int.
func parseStringID(sid string) int {
	if sid == "" {
		return 0
	}
	id, err := strconv.Atoi(sid)
	if err != nil {
		return 0
	}
	return id
}

// parseUpdatedAt converts a csqaq datetime string like "2026-04-23T16:04:06" to Unix timestamp.
func parseUpdatedAt(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.Parse("2006-01-02T15:04:05", s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// archiveIfStarred saves current snapshot to history before updating.
func (s *service) archiveIfStarred(goodID int, variantKey string) error {
	var existing []model.GoodsPrice
	q := s.db.Where("good_id = ? AND variant_key = ?", goodID, variantKey)
	if err := q.Find(&existing).Error; err != nil {
		return err
	}
	for _, gp := range existing {
		if !gp.IsStarred {
			continue
		}
		hist := model.GoodsPriceHistory{
			GoodID:           gp.GoodID,
			VariantKey:       gp.VariantKey,
			BestBuyPlatform:  gp.BestBuyPlatform,
			BestBuyPrice:     gp.BestBuyPrice,
			BestSellPlatform: gp.BestSellPlatform,
			BestSellPrice:    gp.BestSellPrice,
			MaxSpread:        gp.MaxSpread,
			MaxSpreadRate:    gp.MaxSpreadRate,
			RawJSON:          gp.RawJSON,
			RecordedAt:       time.Now().Format("2006-01-02 15:04:05"),
		}
		if err := s.ormIntf.InsertHistory(&hist); err != nil {
			return err
		}
	}
	return nil
}

// Refresh fetches all matching goods from csqaq, computes best strategies, and persists.
func (s *service) Refresh(ctx context.Context) error {
	s.ensureClient()
	if s.csqaqCli == nil {
		return fmt.Errorf("analytics: no csqaq client available")
	}

	// Reload config from DB before refresh
	if _, err := s.GetConfig(); err != nil {
		s.log.Warn("analytics: failed to load config, using defaults", "err", err)
	}

	// 1. Load and filter good_info.json
	entries, err := s.loadGoodInfo()
	if err != nil {
		return fmt.Errorf("load good info: %w", err)
	}
	ids := s.filterGoodIDs(entries, s.config.NameRegexList)
	if len(ids) == 0 {
		s.log.Warn("analytics: no goods matched configured name regex patterns")
		return nil
	}
	s.log.Info("analytics: refresh start", "total", len(ids))

	// 2. Refresh each good
	for i, goodID := range ids {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// Rate limit: 1s between requests (except first)
		if i > 0 {
			time.Sleep(time.Second)
		}

		// Fetch detail
		resp, err := s.csqaqCli.FetchGoodDetail(ctx, goodID)
		if err != nil {
			s.log.Warn("analytics: fetch failed", "goodID", goodID, "err", err)
			continue
		}

		d := resp.Data.GoodsInfo
		rawJSONBytes, _ := json.Marshal(resp.Data)

		// Archive starred item before updating
		if err := s.archiveIfStarred(d.ID, ""); err != nil {
			s.log.Warn("analytics: archive failed", "goodID", d.ID, "err", err)
		}

		// Compute best strategy
		buyPlat, buyPrice, sellPlat, sellPrice, maxSpread, maxSpreadRate := s.computeBestStrategy(d)

		// Build main goods_price row
		gp := model.GoodsPrice{
			GoodID:                d.ID,
			Name:                  d.Name,
			MarketHashName:        d.MarketHashName,
			GroupHashName:         d.GroupHashName,
			TypeLocalizedName:     d.TypeLocalizedName,
			RarityLocalizedName:   d.RarityLocalizedName,
			ExteriorLocalizedName: d.ExteriorLocalizedName,
			Img:                   d.Img,

			BuffSellPrice: d.BuffSellPrice, BuffBuyPrice: d.BuffBuyPrice,
			BuffSellNum: d.BuffSellNum, BuffBuyNum: d.BuffBuyNum,

			YyypSellPrice: d.YyypSellPrice, YyypBuyPrice: d.YyypBuyPrice,
			YyypSellNum: d.YyypSellNum, YyypBuyNum: d.YyypBuyNum,
			YyypLeasePrice: d.YyypLeasePrice, YyypLongLeasePrice: d.YyypLongLeasePrice,
			YyypLeaseNum: d.YyypLeaseNum, YyypLeaseAnnual: d.YyypLeaseAnnual,
			YyypLongLeaseAnnual: d.YyypLongLeaseAnnual, YyypTransferPrice: d.YyypTransferPrice,
			YyypSteamPrice: d.YyypSteamPrice,

			C5SellPrice: d.C5SellPrice, C5BuyPrice: d.C5BuyPrice,
			C5SellNum: d.C5SellNum, C5BuyNum: d.C5BuyNum,
			C5LeasePrice: d.C5LeasePrice, C5LongLeasePrice: d.C5LongLeasePrice,

			IgxeSellPrice: d.IgxeSellPrice, IgxeBuyPrice: d.IgxeBuyPrice,
			IgxeSellNum: d.IgxeSellNum, IgxeBuyNum: d.IgxeBuyNum,
			IgxeLeasePrice: d.IgxeLeasePrice, IgxeLongLeasePrice: d.IgxeLongLeasePrice,
			IgxeLeaseNum: d.IgxeLeaseNum,

			EcoSellPrice: d.EcoSellPrice, EcoBuyPrice: d.EcoBuyPrice,
			EcoSellNum: d.EcoSellNum, EcoBuyNum: d.EcoBuyNum,

			SellPriceRate1: d.SellPriceRate1, SellPriceRate7: d.SellPriceRate7,
			SellPriceRate15: d.SellPriceRate15, SellPriceRate30: d.SellPriceRate30,
			SellPriceRate90: d.SellPriceRate90, SellPriceRate180: d.SellPriceRate180,
			SellPriceRate365: d.SellPriceRate365,

			Statistic: d.Statistic, RankNum: d.RankNum, RankNumChange: d.RankNumChange,
			TurnoverNumber: d.TurnoverNumber, TurnoverAvgPrice: d.TurnoverAvgPrice,
			MinFloat: d.MinFloat, MaxFloat: d.MaxFloat,

			BuffID: d.BuffID, YyypID: d.YyypID,
			C5ID: parseStringID(d.C5ID), IgxeID: parseStringID(d.IgxeID),
			EcoID: parseStringID(d.EcoID), EcoSkuID: d.EcoSkuID,
			DefIndex: d.DefIndex, PaintIndex: d.PaintIndex,

			BestBuyPlatform: buyPlat, BestBuyPrice: buyPrice,
			BestSellPlatform: sellPlat, BestSellPrice: sellPrice,
			MaxSpread: maxSpread, MaxSpreadRate: maxSpreadRate,

			RawJSON:        string(rawJSONBytes),
			CsqaqUpdatedAt: parseUpdatedAt(d.UpdatedAt),
		}

		if err := s.ormIntf.UpsertGoodsPrice(&gp); err != nil {
			s.log.Warn("analytics: upsert failed", "goodID", d.ID, "err", err)
			continue
		}

		// Process dpl sub-variants
		for _, dpl := range resp.Data.Dpl {
			vk := fmt.Sprintf("%d", dpl.Key)
			if err := s.archiveIfStarred(d.ID, vk); err != nil {
				s.log.Warn("analytics: archive dpl failed", "goodID", d.ID, "key", dpl.Key, "err", err)
			}

			parentID := d.ID
			dplGP := model.GoodsPrice{
				GoodID:         d.ID,
				ParentGoodID:   &parentID,
				VariantKey:     vk,
				VariantLabel:   dpl.Label,
				Name:           dpl.ShortNameEn,
				MarketHashName: dpl.ShortNameEn,
				BuffSellPrice:  dpl.BuffSellPrice,
				BuffBuyPrice:   dpl.BuffBuyPrice,
			}
			if err := s.ormIntf.UpsertGoodsPrice(&dplGP); err != nil {
				s.log.Warn("analytics: upsert dpl failed", "goodID", d.ID, "key", dpl.Key, "err", err)
			}
		}

		// Emit progress
		if err := s.emitProgress(ctx, i+1, len(ids)); err != nil {
			return err
		}
	}

	s.log.Info("analytics: refresh complete", "total", len(ids))
	return nil
}
