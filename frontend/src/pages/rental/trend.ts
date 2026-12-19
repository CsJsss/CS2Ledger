export function clampPercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.min(100, Math.max(0, value));
}

/**
 * Simple annualized yield estimate from the daily rent-to-price ratio:
 * permille/1000 × 365 × (1 - service fee) × sublet/occupancy rate.
 * Returns a percentage number (e.g. 26.28 for 26.28%), or null without a ratio.
 */
export function estimateAnnualizedPct(
  permille: number | null | undefined,
  serviceFeePct: number,
  subletRatePct: number,
): number | null {
  if (permille == null || !Number.isFinite(permille)) return null;
  const fee = clampPercent(serviceFeePct);
  const rate = clampPercent(subletRatePct);
  return (permille / 1000) * 365 * (1 - fee / 100) * (rate / 100) * 100;
}

export function formatPermille(value: number): string {
  return value.toFixed(3) + '‰';
}

export function formatAnnualizedPct(value: number): string {
  return value.toFixed(2) + '%';
}
