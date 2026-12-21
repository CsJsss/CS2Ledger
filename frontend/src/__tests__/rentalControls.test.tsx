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

function renderRental(
  enabled = true,
  mode = 'managed',
  entries?: unknown[],
  scopes: unknown[] = [],
) {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  const client = new QueryClient();
  if (entries) client.setQueryData(['leasePreview', 7], { Entries: entries });
  client.setQueryData(['accounts'], [{ ID: 7, name: '测试账号' }]);
  client.setQueryData(
    ['leasePolicies', 7],
    [
      { scopeType: 'account', scopeId: '', revision: 1, enabled, mode, authRepriceSublet: true },
      ...scopes,
    ],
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

it('hides excluded items until the preview switch is turned off', ({ onTestFinished }) => {
  onTestFinished(
    renderRental(true, 'managed', [
      { Kind: 'asset', ItemName: 'M9-Test', Reason: '已排除', Action: 'none' },
    ]),
  );
  const label = Array.from(document.querySelectorAll('label')).find(
    (el) => el.textContent === '隐藏已排除的饰品（1 件）',
  )!;
  const toggle = label.querySelector('input')!;
  expect(toggle.checked).toBe(true);
  expect(document.body.textContent).not.toContain('M9-Test');
  act(() => toggle.click());
  expect(document.body.textContent).toContain('M9-Test');
  act(() => toggle.click());
  expect(document.body.textContent).not.toContain('M9-Test');
});

it('keeps inventory without an order out of delivery and review', ({ onTestFinished }) => {
  onTestFinished(
    renderRental(true, 'managed', [
      {
        Kind: 'asset',
        ExternalID: 'a',
        ItemName: 'M9',
        PausedReason: '挂单消失，暂停重新上架',
        Action: 'none',
      },
    ]),
  );
  expect(document.getElementById('lease-delivery-header')).toBeNull();
  expect(document.getElementById('lease-review-header')?.textContent).toContain('0 件');
  const paused = document.getElementById('lease-delisted-header')!;
  expect(paused.textContent).toContain('暂停上架1 件');
  expect(paused.getAttribute('aria-expanded')).toBe('false');
  act(() => paused.click());
  expect(document.querySelector('[title="恢复托管"]')).not.toBeNull();
});

it('adds an unmanaged listing by asset ID and refreshes without running managed actions', async ({
  onTestFinished,
}) => {
  const save = vi.spyOn(wails, 'SaveLeaseSettings').mockResolvedValue(undefined);
  vi.spyOn(wails, 'ListLeasePolicies').mockResolvedValue([]);
  const pause = vi.spyOn(wails, 'SetLeasePaused');
  const run = vi.spyOn(wails, 'RunLeaseOnce');
  const preview = vi
    .spyOn(wails, 'PreviewLeasePlan')
    .mockImplementation(() => new Promise(() => {}));
  const template = { scopeType: 'template', scopeId: 't1', pricingMode: 'median5' };
  const scopes = [
    { scopeType: 'category', scopeId: 'knife' },
    { scopeType: 'item', scopeId: 'old' },
    { scopeType: 'exclude', scopeId: 'other' },
    template,
  ];
  onTestFinished(
    renderRental(
      true,
      'managed',
      [
        {
          Kind: 'listing',
          Channel: 'lease',
          ExternalID: 'commodity',
          AssetID: 'asset-7',
          ItemName: 'M9',
          Reason: '未托管',
          Action: 'none',
        },
      ],
      scopes,
    ),
  );
  expect(document.querySelector('[title="暂停托管"]')).toBeNull();
  act(() => button('托管').click());
  expect(save).not.toHaveBeenCalled();
  await act(async () => button('确认托管').click());
  expect(save).toHaveBeenCalledWith(
    expect.objectContaining({ revision: 1, mode: 'managed' }),
    ['knife'],
    ['old', 'asset-7'],
    ['other'],
    [template],
  );
  expect(pause).not.toHaveBeenCalled();
  expect(run).not.toHaveBeenCalled();
  expect(preview).toHaveBeenCalledWith(7);
});
