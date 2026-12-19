import { expect, it } from 'vitest';
import { depositDraft, parseDeposit } from '../lib/leaseDeposit';

it('defaults to 1.4 times the reference and keeps bp round-trip', () => {
  expect(depositDraft()).toEqual({ multiple: '1.4' });
  expect(parseDeposit(depositDraft())).toEqual({ minBp: 14000, maxBp: 14000, positionBp: 5000 });
});

it('derives the current effective multiple from legacy bp fields', () => {
  expect(depositDraft(12000, 16000, 5000)).toEqual({ multiple: '1.4' });
  expect(depositDraft(12000, 16000, 0)).toEqual({ multiple: '1.2' });
  expect(depositDraft(12000, 16000, 10000)).toEqual({ multiple: '1.6' });
});

it('enforces a minimum of 1.2 times the reference', () => {
  expect(parseDeposit({ multiple: '1.2' })).toEqual({
    minBp: 12000,
    maxBp: 12000,
    positionBp: 5000,
  });
  expect(parseDeposit({ multiple: '1.19' })).toBeNull();
  expect(parseDeposit({ multiple: '0' })).toBeNull();
  expect(parseDeposit({ multiple: '' })).toBeNull();
});

it('rejects malformed multipliers', () => {
  for (const multiple of ['-1', 'abc', '1e1', '1.00001', '2.5.5'])
    expect(parseDeposit({ multiple })).toBeNull();
});
