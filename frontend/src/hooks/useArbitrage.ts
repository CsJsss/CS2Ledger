import { useQuery } from '@tanstack/react-query';
import { QueryArbitrage, type model, type orm } from '../lib/wails';

export interface GoodsPriceFilter {
  buyPriceMin?: number;
  buyPriceMax?: number;
  sellPriceMin?: number;
  sellPriceMax?: number;
  spreadMin?: number;
  spreadMax?: number;
  spreadRateMin?: number;
  spreadRateMax?: number;
  sellNumMin?: number;
  buyNumMin?: number;
  leaseAnnualMin?: number;
  leaseAnnualMax?: number;
  leaseNumMin?: number;
  types?: string[];
  rarities?: string[];
  exteriors?: string[];
  isStarred?: boolean;
  sortBy: string;
  sortDir: string;
  page: number;
  pageSize: number;
}

export type GoodsPriceItem = model.GoodsPrice;

function toQueryFilter(f: GoodsPriceFilter): orm.GoodsPriceFilter {
  return {
    BuyPriceMin: f.buyPriceMin,
    BuyPriceMax: f.buyPriceMax,
    SellPriceMin: f.sellPriceMin,
    SellPriceMax: f.sellPriceMax,
    SpreadMin: f.spreadMin,
    SpreadMax: f.spreadMax,
    SpreadRateMin: f.spreadRateMin,
    SpreadRateMax: f.spreadRateMax,
    SellNumMin: f.sellNumMin,
    BuyNumMin: f.buyNumMin,
    LeaseAnnualMin: f.leaseAnnualMin,
    LeaseAnnualMax: f.leaseAnnualMax,
    LeaseNumMin: f.leaseNumMin,
    Types: f.types ?? [],
    Rarities: f.rarities ?? [],
    Exteriors: f.exteriors ?? [],
    IsStarred: f.isStarred,
    SortBy: f.sortBy,
    SortDir: f.sortDir,
    Page: f.page,
    PageSize: f.pageSize,
  };
}

export function useArbitrage(filter: GoodsPriceFilter) {
  return useQuery({
    queryKey: ['arbitrage', filter],
    queryFn: () => QueryArbitrage(toQueryFilter(filter)),
    staleTime: 2 * 60 * 1000,
    placeholderData: (prev) => prev,
  });
}
