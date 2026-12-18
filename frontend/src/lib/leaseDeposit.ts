import type { model } from './wails';

export type DepositDraft = { multiple: string };

export const MIN_DEPOSIT_BP = 12000;
export const MAX_DEPOSIT_BP = 16000;
export const DEFAULT_DEPOSIT_POSITION_BP = 5000;

// 押金 = 参考售价 × 倍数。旧策略按区间位置折算成当前实际倍数。
export function depositDraft(
  minBp = MIN_DEPOSIT_BP,
  maxBp = MAX_DEPOSIT_BP,
  positionBp = DEFAULT_DEPOSIT_POSITION_BP,
): DepositDraft {
  const bp = minBp + ((maxBp - minBp) * positionBp) / 10000;
  return { multiple: String(bp / 10000) };
}

function fixed(text: string, digits: number) {
  const [whole, fraction = ''] = text.trim().split('.');
  if (!/^\d+(?:\.\d*)?$/.test(text.trim()) || fraction.length > digits) return NaN;
  const value = Number(whole + fraction.padEnd(digits, '0'));
  return Number.isSafeInteger(value) ? value : NaN;
}

export function parseDeposit(
  rule: DepositDraft,
): Omit<model.LeaseDepositOverride, 'assetId'> | null {
  const bp = fixed(rule.multiple, 4);
  if (!(bp >= MIN_DEPOSIT_BP)) return null;
  return { minBp: bp, maxBp: bp, positionBp: DEFAULT_DEPOSIT_POSITION_BP };
}
