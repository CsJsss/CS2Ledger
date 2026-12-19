import { expect, test } from 'vitest';
import {
  clampPercent,
  estimateAnnualizedPct,
  formatAnnualizedPct,
  formatPermille,
} from '../pages/rental/trend';

test('estimates annualized yield from permille, service fee and sublet rate', () => {
  expect(estimateAnnualizedPct(1, 10, 80)).toBeCloseTo(26.28);
  expect(estimateAnnualizedPct(0.5, 0, 100)).toBeCloseTo(18.25);
  expect(estimateAnnualizedPct(null, 10, 80)).toBeNull();
});

test('clamps percentages and formats daily ratio with 3 decimals', () => {
  expect(clampPercent(-10)).toBe(0);
  expect(clampPercent(150)).toBe(100);
  expect(estimateAnnualizedPct(1, -10, 120)).toBeCloseTo(36.5);
  expect(formatPermille(0.95877)).toBe('0.959‰');
  expect(formatAnnualizedPct(25.194)).toBe('25.19%');
});
