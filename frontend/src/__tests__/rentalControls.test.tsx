// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { expect, it, vi } from 'vitest';
import * as wails from '../lib/wails';
import RentalPage from '../pages/RentalPage';

vi.mock('../store/uiStore', () => ({
  useUIStore: (select: (state: { selectedAccountId: number }) => unknown) =>
    select({ selectedAccountId: 7 }),
}));

function renderRental(enabled = true, mode = 'managed') {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  const client = new QueryClient();
  client.setQueryData(['accounts'], [{ ID: 7, name: '测试账号' }]);
  client.setQueryData(
    ['leasePolicies', 7],
    [{ scopeType: 'account', scopeId: '', revision: 1, enabled, mode, authRepriceSublet: true }],
  );
  client.setQueryData(['leaseActions', 7, 200], []);
  client.setQueryData(['leaseAssets', 7], {});
  client.setQueryDefaults(['leaseIncome'], { initialData: { Days: [], Bills: [] } });
  const node = document.body.appendChild(document.createElement('div'));
  const root = createRoot(node);
  act(() =>
    root.render(
      <QueryClientProvider client={client}>
        <RentalPage />
      </QueryClientProvider>,
    ),
  );
  return () => {
    act(() => root.unmount());
    client.clear();
    node.remove();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  };
}

function button(label: string) {
  const element = Array.from(document.querySelectorAll('button')).find(
    (b) => b.textContent === label,
  );
  if (!element) throw new Error('Missing button ' + label);
  return element;
}

it('opens both income sections by default and lets users collapse each separately', ({
  onTestFinished,
}) => {
  onTestFinished(renderRental());
  act(() => button('收益分析').click());
  const chart = document.getElementById('lease-income-chart-header')!;
  const bills = document.getElementById('lease-income-bills-header')!;
  expect(chart.getAttribute('aria-expanded')).toBe('true');
  expect(bills.getAttribute('aria-expanded')).toBe('true');
  act(() => chart.click());
  expect(chart.getAttribute('aria-expanded')).toBe('false');
  expect(bills.getAttribute('aria-expanded')).toBe('true');
});

it('requires fresh confirmation for each manual managed run', async ({ onTestFinished }) => {
  const run = vi.spyOn(wails, 'RunLeaseOnce').mockImplementation(() => new Promise(() => {}));
  onTestFinished(renderRental());
  const check = () =>
    document.querySelector<HTMLInputElement>('[role="dialog"] input[type="checkbox"]')!;
  act(() => button('立即执行托管').click());
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain('测试账号');
  expect(button('确认执行').disabled).toBe(true);
  act(() => check().click());
  expect(button('确认执行').disabled).toBe(false);
  act(() => button('取消').click());
  act(() => button('立即执行托管').click());
  expect(check().checked).toBe(false);
  expect(button('确认执行').disabled).toBe(true);
  expect(run).not.toHaveBeenCalled();
  act(() => check().click());
  await act(async () => button('确认执行').click());
  expect(run).toHaveBeenCalledExactlyOnceWith(7);
});

it('disables manual execution for a disabled strategy', ({ onTestFinished }) => {
  onTestFinished(renderRental(false));
  expect(button('立即执行托管').disabled).toBe(true);
});

it('saves an enabled managed policy without starting a manual run', async ({ onTestFinished }) => {
  const save = vi.spyOn(wails, 'SaveLeaseSettings').mockImplementation(() => new Promise(() => {}));
  const run = vi.spyOn(wails, 'RunLeaseOnce');
  onTestFinished(renderRental());
  act(() => button('策略配置').click());
  expect(document.body.textContent).not.toContain('我确认保存后');
  await act(async () => button('保存并开启真实托管').click());
  expect(save).toHaveBeenCalledTimes(1);
  expect(run).not.toHaveBeenCalled();
});

it.each([
  ['preview', '立即预览', 'PreviewLeasePlan'],
  ['simulation', '立即模拟', 'SimulateLeaseOnce'],
] as const)('starts %s without a managed confirmation', async (mode, label, method) => {
  const run = vi.spyOn(wails, method).mockImplementation(() => new Promise(() => {}));
  const cleanup = renderRental(true, mode);
  try {
    await act(async () => button(label).click());
    expect(run).toHaveBeenCalledExactlyOnceWith(7);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  } finally {
    cleanup();
  }
});
