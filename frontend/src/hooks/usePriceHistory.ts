import { useQuery } from '@tanstack/react-query';
import { GetPriceHistory } from '../lib/wails';

export interface PriceSnapshot {
  goodId: number;
  bestBuyPlatform: string;
  bestBuyPrice: number;
  bestSellPlatform: string;
  bestSellPrice: number;
  maxSpread: number;
  maxSpreadRate: number;
  recordedAt: string;
}

export function usePriceHistory(goodId: number | null, variantKey: string) {
  return useQuery({
    queryKey: ['priceHistory', goodId, variantKey],
    queryFn: () => GetPriceHistory(goodId!, variantKey) as Promise<PriceSnapshot[]>,
    enabled: goodId != null,
    staleTime: 5 * 60 * 1000,
  });
}
