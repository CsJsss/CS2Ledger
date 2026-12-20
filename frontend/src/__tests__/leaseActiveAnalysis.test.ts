import { expect, test } from 'vitest';
import {
  activeValuation,
  clampRefreshHours,
  groupActiveOrdersByCategory,
  leaseCategoryLabel,
  mergeSameItemOrders,
  orderPermille,
  rentSharePct,
  summarizeActiveOrders,
} from '../pages/rental/activeAnalysis';

const orders = [
  { Category: 'rifle', DailyRentFen: 120, ReferenceFen: 12000 },
  { Category: 'knife', DailyRentFen: 200, ReferenceFen: 0 },
  { Category: 'rifle', DailyRentFen: undefined, ReferenceFen: 5000 },
  { Category: 'knife', DailyRentFen: 80, ReferenceFen: 10000 },
];

test('summarizes active orders with matched rent/value for the daily ratio', () => {
  const s = summarizeActiveOrders(orders);
  expect(s.count).toBe(4);
  expect(s.rentCount).toBe(3);
  expect(s.totalRentFen).toBe(400);
  expect(s.valueCount).toBe(3);
  expect(s.totalValueFen).toBe(27000);
  expect(s.matchedCount).toBe(2);
  expect(s.matchedRentFen).toBe(200);
  expect(s.matchedValueFen).toBe(22000);
  expect(s.permille).toBeCloseTo((200 / 22000) * 1000);
  expect(summarizeActiveOrders([]).permille).toBeNull();
});

test('groups orders by category and sorts by daily rent descending', () => {
  const rows = groupActiveOrdersByCategory(orders);
  expect(rows.map((r) => [r.label, r.count, r.totalRentFen])).toEqual([
    ['刀', 2, 280],
    ['步枪', 2, 120],
  ]);
  expect(rows[0].permille).toBeCloseTo((80 / 10000) * 1000);
  expect(leaseCategoryLabel('agent')).toBe('探员');
  expect(leaseCategoryLabel('weird')).toBe('weird');
  expect(leaseCategoryLabel('')).toBe('其他');
});

test('clamps active analysis refresh interval in hours', () => {
  expect(clampRefreshHours(24)).toBe(24);
  expect(clampRefreshHours(12.4)).toBe(12);
  expect(clampRefreshHours(0)).toBe(1);
  expect(clampRefreshHours(Number.NaN)).toBe(1);
});

test('computes per-order ratio and rent share with missing values', () => {
  expect(orderPermille({ DailyRentFen: 120, ReferenceFen: 12000 })).toBeCloseTo(10);
  expect(orderPermille({ DailyRentFen: undefined, ReferenceFen: 12000 })).toBeNull();
  expect(orderPermille({ DailyRentFen: 120, ReferenceFen: 0 })).toBeNull();
  expect(rentSharePct(100, 400)).toBe(25);
  expect(rentSharePct(undefined, 400)).toBeNull();
  expect(rentSharePct(100, 0)).toBeNull();
});

test('merges same item names and averages rent/value metrics', () => {
  const merged = mergeSameItemOrders([
    {
      ItemName: '爪子刀（★） | 黑色层压板 (久经沙场)',
      Category: 'knife',
      DailyRentFen: 100,
      ReferenceFen: 10000,
      ExpiresAt: 500,
    },
    {
      ItemName: '  爪子刀（★） | 黑色层压板  (久经沙场) ',
      Category: 'knife',
      DailyRentFen: 200,
      ReferenceFen: 20000,
      ExpiresAt: 300,
    },
    {
      ItemName: 'AK-47 | Redline',
      Category: 'rifle',
      DailyRentFen: 300,
      ReferenceFen: 0,
      ExpiresAt: 0,
    },
  ]);
  expect(merged.map((r) => r.ItemName)).toEqual([
    'AK-47 | Redline',
    '爪子刀（★） | 黑色层压板 (久经沙场)',
  ]);
  const knife = merged[1];
  expect(knife.count).toBe(2);
  expect(knife.averageRentFen).toBe(150);
  expect(knife.averageReferenceFen).toBe(15000);
  expect(knife.totalRentFen).toBe(300);
  expect(knife.permille).toBeCloseTo(10);
  expect(knife.ExpiresAt).toBe(300);
  expect(merged[0].averageRentFen).toBe(300);
  expect(merged[0].averageReferenceFen).toBeNull();
});

test('uses the same platform scope for both rent and value only when all references are missing', () => {
  const platform = { Orders: 362, RentFen: 58897, ValueFen: 62059108 };
  const missing = summarizeActiveOrders([orders[1]]);
  const result = activeValuation(missing, platform);
  expect(result.valueFen).toBe(62059108);
  expect(result.permille).toBeCloseTo(0.949, 3);
  expect(activeValuation(missing, { ...platform, ValueFen: 0 }).permille).toBeNull();
  expect(activeValuation(missing, null).permille).toBeNull();
  const partial = summarizeActiveOrders(orders);
  expect(activeValuation(partial, platform)).toEqual({
    platform: null,
    valueFen: partial.totalValueFen,
    permille: partial.permille,
  });
});

test('averages known rental days only when merging the same item', () => {
  const item = { ItemName: 'AK-47', Category: 'rifle', ReferenceFen: 0 };
  const [row] = mergeSameItemOrders([7, 8, 0].map((LeaseDays) => ({ ...item, LeaseDays })));
  expect(row.averageLeaseDays).toBe(7.5);
  expect(mergeSameItemOrders([item])[0].averageLeaseDays).toBeNull();
});
