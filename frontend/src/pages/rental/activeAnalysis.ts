export interface ActiveOrderLike {
  Category: string;
  DailyRentFen?: number | null;
  ReferenceFen: number;
}

export interface ActiveItemLike extends ActiveOrderLike {
  ItemName: string;
  LeaseDays?: number;
  ExpiresAt?: number;
}

export interface MergedActiveOrder {
  ItemName: string;
  Category: string;
  count: number;
  rentCount: number;
  averageLeaseDays: number | null;
  averageRentFen: number | null;
  valueCount: number;
  averageReferenceFen: number | null;
  matchedCount: number;
  totalRentFen: number;
  permille: number | null;
  ExpiresAt: number;
}

export interface ActiveSummary {
  count: number;
  rentCount: number;
  totalRentFen: number;
  valueCount: number;
  totalValueFen: number;
  matchedCount: number;
  matchedRentFen: number;
  matchedValueFen: number;
  permille: number | null;
}

export function summarizeActiveOrders(orders: readonly ActiveOrderLike[]): ActiveSummary {
  const summary: ActiveSummary = {
    count: 0,
    rentCount: 0,
    totalRentFen: 0,
    valueCount: 0,
    totalValueFen: 0,
    matchedCount: 0,
    matchedRentFen: 0,
    matchedValueFen: 0,
    permille: null,
  };
  for (const o of orders) {
    summary.count++;
    const rent = o.DailyRentFen;
    const hasRent = rent != null && Number.isFinite(rent);
    const hasValue = o.ReferenceFen > 0;
    if (hasRent) {
      summary.rentCount++;
      summary.totalRentFen += rent;
    }
    if (hasValue) {
      summary.valueCount++;
      summary.totalValueFen += o.ReferenceFen;
    }
    if (hasRent && hasValue) {
      summary.matchedCount++;
      summary.matchedRentFen += rent;
      summary.matchedValueFen += o.ReferenceFen;
    }
  }
  if (summary.matchedValueFen > 0) {
    summary.permille = (summary.matchedRentFen / summary.matchedValueFen) * 1000;
  }
  return summary;
}

export function activeValuation(
  summary: ActiveSummary,
  platform?: { Orders: number; RentFen: number; ValueFen: number } | null,
) {
  if (summary.valueCount === 0 && platform && platform.Orders > 0 && platform.ValueFen > 0) {
    return {
      platform,
      valueFen: platform.ValueFen,
      permille: (platform.RentFen / platform.ValueFen) * 1000,
    };
  }
  return {
    platform: null,
    valueFen: summary.totalValueFen,
    permille: summary.permille,
  };
}

export function clampRefreshHours(value: number): number {
  if (!Number.isFinite(value) || value < 1) return 1;
  return Math.round(value);
}

export function orderPermille(
  order: Pick<ActiveOrderLike, 'DailyRentFen' | 'ReferenceFen'>,
): number | null {
  if (order.DailyRentFen == null || order.ReferenceFen <= 0) return null;
  return (order.DailyRentFen / order.ReferenceFen) * 1000;
}

export function rentSharePct(
  rentFen: number | null | undefined,
  totalRentFen: number,
): number | null {
  if (rentFen == null || totalRentFen <= 0) return null;
  return (rentFen / totalRentFen) * 100;
}

export const LEASE_CATEGORY_LABELS: Record<string, string> = {
  knife: '刀',
  gloves: '手套',
  rifle: '步枪',
  agent: '探员',
  unknown: '其他',
};

export function leaseCategoryLabel(category: string | null | undefined): string {
  if (!category) return LEASE_CATEGORY_LABELS.unknown;
  return LEASE_CATEGORY_LABELS[category] ?? category;
}

export interface ActiveCategoryRow extends ActiveSummary {
  category: string;
  label: string;
}

export function groupActiveOrdersByCategory(
  orders: readonly ActiveOrderLike[],
): ActiveCategoryRow[] {
  const groups = new Map<string, ActiveOrderLike[]>();
  for (const o of orders) {
    const category = o.Category || 'unknown';
    const list = groups.get(category);
    if (list) list.push(o);
    else groups.set(category, [o]);
  }
  return [...groups.entries()]
    .map(([category, items]) => ({
      category,
      label: leaseCategoryLabel(category),
      ...summarizeActiveOrders(items),
    }))
    .sort(
      (a, b) =>
        b.totalRentFen - a.totalRentFen ||
        b.count - a.count ||
        a.label.localeCompare(b.label, 'zh-CN'),
    );
}

function sameItemKey(name: string): string {
  return name.trim().replace(/\s+/g, ' ') || '未知饰品';
}

export function mergeSameItemOrders(orders: readonly ActiveItemLike[]): MergedActiveOrder[] {
  const groups = new Map<string, ActiveItemLike[]>();
  for (const o of orders) {
    const key = sameItemKey(o.ItemName);
    const list = groups.get(key);
    if (list) list.push(o);
    else groups.set(key, [o]);
  }
  return [...groups.entries()]
    .map(([name, items]) => {
      const summary = summarizeActiveOrders(items);
      let expiresAt = 0;
      let totalDays = 0;
      let daysCount = 0;
      for (const item of items) {
        if (item.LeaseDays && item.LeaseDays > 0) {
          totalDays += item.LeaseDays;
          daysCount++;
        }
        const at = item.ExpiresAt ?? 0;
        if (at > 0 && (expiresAt === 0 || at < expiresAt)) expiresAt = at;
      }
      return {
        ItemName: name,
        Category: items[0].Category || 'unknown',
        count: summary.count,
        rentCount: summary.rentCount,
        averageLeaseDays: daysCount > 0 ? totalDays / daysCount : null,
        averageRentFen: summary.rentCount > 0 ? summary.totalRentFen / summary.rentCount : null,
        valueCount: summary.valueCount,
        averageReferenceFen:
          summary.valueCount > 0 ? summary.totalValueFen / summary.valueCount : null,
        matchedCount: summary.matchedCount,
        totalRentFen: summary.totalRentFen,
        permille: summary.permille,
        ExpiresAt: expiresAt,
      };
    })
    .sort(
      (a, b) =>
        (b.averageRentFen ?? -1) - (a.averageRentFen ?? -1) ||
        b.count - a.count ||
        a.ItemName.localeCompare(b.ItemName, 'zh-CN'),
    );
}
