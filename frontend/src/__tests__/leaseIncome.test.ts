import { expect, test } from 'vitest';
import { rentSeries } from '../pages/rental/income';

test('daily net and cumulative net keep the signed fees', () => {
  const [daily, cumulative] = rentSeries([500, 300, -60].map((NetFen) => ({ NetFen })));
  expect(daily.data).toEqual([500, 300, -60]);
  expect(cumulative.data).toEqual([500, 800, 740]);
});
