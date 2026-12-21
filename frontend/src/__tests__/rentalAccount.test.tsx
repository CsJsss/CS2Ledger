import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it, vi } from 'vitest';
import { leaseauto, model } from '../../wailsjs/go/models';
import { updateLeasePreview, useLeaseRun, useSaveRentRatio } from '../hooks/useLease';
import * as wails from '../lib/wails';
import RentalPage from '../pages/RentalPage';

const ui = vi.hoisted(() => ({ selectedAccountId: null as number | null }));
vi.mock('../store/uiStore', () => ({
  useUIStore: (select: (state: typeof ui) => unknown) => select(ui),
}));

function renderRental(
  accountId: number | null,
  mode?: string,
  preview?: unknown,
  client = new QueryClient(),
) {
  ui.selectedAccountId = accountId;
  if (preview) client.setQueryData(['leasePreview', accountId], preview);
  if (accountId) {
    client.setQueryData(
      ['leasePolicies', accountId],
      mode ? [{ scopeType: 'account', scopeId: '', enabled: true, mode }] : [],
    );
  }
  client.setQueryData(['accounts'], [{ ID: 7, platform: 'youpin', name: '测试账号' }]);
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <RentalPage />
    </QueryClientProvider>,
  );
}

it('keeps a managed run and its snapshot across navigation for that account only', async () => {
  vi.useFakeTimers();
  // Node defaults to no garbage collection. Match the browser's five-minute timeout.
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: 5 * 60_000 } } });
  const run = vi
    .spyOn(wails, 'RunLeaseOnce')
    .mockResolvedValue(
      leaseauto.LeasePreview.createFrom({ AccountID: 7, CollectedAt: Date.now() }),
    );
  let start!: ReturnType<typeof useLeaseRun>['mutateAsync'];
  function RunControl() {
    start = useLeaseRun(7).mutateAsync;
    return null;
  }
  try {
    renderRental(7, 'managed', undefined, client);
    renderToStaticMarkup(
      <QueryClientProvider client={client}>
        <RunControl />
      </QueryClientProvider>,
    );
    const result = start('managed');
    const pending = renderRental(7, 'managed', undefined, client);
    await result;
    await vi.advanceTimersByTimeAsync(10 * 60_000);
    const returned = renderRental(7, 'managed', undefined, client);
    expect(returned).toContain('快照采集时间');
    expect(renderRental(8, 'managed', undefined, client)).not.toContain('快照采集时间');
    expect(pending).toContain('执行中…');
    expect(pending).not.toContain('点击右上角');
    expect(run).toHaveBeenCalledTimes(1);
  } finally {
    client.clear();
    run.mockRestore();
    vi.useRealTimers();
  }
});

it('explains which account selector enables the two single-account tabs', () => {
  const page = renderRental(null);
  expect(page).toContain('点击右上角');
  expect(page).toContain('「所有账号」');
  expect(page).toContain('「收益账号」只用于筛选收益数据');
  expect(page.match(/aria-describedby="lease-account-hint"/g)).toHaveLength(2);
});

it('removes the account hint when a single account is selected', () => {
  const page = renderRental(7);
  expect(page).not.toContain('lease-account-hint');
  expect(page).toContain('配置策略并预览');
});

it.each([
  ['preview', '立即预览'],
  ['simulation', '立即模拟'],
  ['managed', '立即执行托管'],
])('renders one primary action for %s', (mode, label) => {
  const page = renderRental(7, mode);
  expect(page.match(/>(立即预览|立即模拟|立即执行托管)</g)).toEqual([`>${label}<`]);
  expect(page).toContain(`点击右上角「${mode === 'preview' ? label : '刷新预览'}」`);
});

it('offers to urge delivery for sublet orders waiting on the previous renter', () => {
  const page = renderRental(7, 'preview', {
    Policies: [],
    Entries: [
      {
        Kind: 'order',
        ExternalID: 'o-1',
        ItemName: 'AK-47 | Redline',
        DeliveryState: 'sublet_pending',
        Action: 'none',
        Reason: '转租待老租客发货',
      },
    ],
  });
  expect(page).toContain('待老租客发货');
  expect(page).toContain('催发货');
});

it('keeps pause controls and channel-aware labels for expiring listings', () => {
  const page = renderRental(7, 'preview', {
    Policies: [],
    Entries: [
      {
        Kind: 'listing',
        ExternalID: 'c-lease',
        ItemName: 'AK-47 | Redline',
        Channel: 'lease',
        Expiring: true,
        Action: 'none',
        Reason: '',
        PausedReason: '',
      },
      {
        Kind: 'listing',
        ExternalID: 'c-zero',
        ItemName: 'M4A1-S | Guardian',
        Channel: 'zero_cd',
        Expiring: true,
        Action: 'none',
        Reason: '',
        PausedReason: '用户手动暂停',
      },
    ],
  });
  expect(page).toContain('临期普通挂单');
  expect(page).toContain('临期 0CD 挂单');
  expect(page).toContain('暂停托管');
  expect(page).toContain('恢复托管');
});

it('shows the per-asset deposit and multiplier range', () => {
  const page = renderRental(7, 'simulation', {
    Policies: [{ scopeType: 'account', scopeId: '', depositOverrides: [{ assetId: '123' }] }],
    Entries: [
      {
        Kind: 'asset',
        ExternalID: '123',
        AssetID: '123',
        ItemName: '爪子刀',
        Action: 'none',
        DepositFen: 131250,
        DepositRange: { MinFen: 112500, MaxFen: 150000, StepFen: 1 },
        Reason: '报价无效',
        PricingReason: '行情不可用',
      },
    ],
  });
  expect(page).toContain('¥1,312.50');
  expect(page).toContain('（单件）');
  expect(page).toContain('¥1,125.00 – ¥1,500.00');
  expect(page).toContain('报价无效；行情不可用');
});

it('saves and clears one asset ratio without changing other rules or running automation', async () => {
  const client = new QueryClient();
  const policy = model.LeasePolicy.createFrom({
    accountId: 7,
    revision: 3,
    minRentBp: 8,
    rentRatioOverrides: { b: 6 },
  });
  const save = vi.spyOn(wails, 'SaveLeasePolicy').mockResolvedValue(undefined);
  const run = vi.spyOn(wails, 'RunLeaseOnce');
  let change!: ReturnType<typeof useSaveRentRatio>['mutateAsync'];
  function Control() {
    change = useSaveRentRatio().mutateAsync;
    return null;
  }
  try {
    renderToStaticMarkup(
      <QueryClientProvider client={client}>
        <Control />
      </QueryClientProvider>,
    );
    await change({ policy, assetId: 'a', value: '5' });
    expect(save.mock.calls[0][0]).toMatchObject({
      accountId: 7,
      revision: 3,
      minRentBp: 8,
      rentRatioOverrides: { a: 5, b: 6 },
    });
    expect(policy.rentRatioOverrides).toEqual({ b: 6 });
    await change({ policy: save.mock.calls[0][0], assetId: 'a', value: '' });
    expect(save.mock.calls[1][0].rentRatioOverrides).toEqual({ b: 6 });
    expect(run).not.toHaveBeenCalled();
  } finally {
    client.clear();
    save.mockRestore();
    run.mockRestore();
  }
});

it('drops disappeared orders on a newer empty snapshot and ignores late results', () => {
  const client = new QueryClient();
  const previous = leaseauto.LeasePreview.createFrom({
    AccountID: 7,
    CollectedAt: 100,
    Entries: [
      { Kind: 'order', ExternalID: 'old', DeliveryState: 'sublet_pending', ItemName: 'M9' },
    ],
  });
  expect(renderRental(7, 'managed', previous, client)).toContain('待老租客发货');
  updateLeasePreview(client, leaseauto.LeasePreview.createFrom({ AccountID: 8, CollectedAt: 300 }));
  expect(renderRental(7, 'managed', undefined, client)).toContain('待老租客发货');
  updateLeasePreview(
    client,
    leaseauto.LeasePreview.createFrom({ AccountID: 7, CollectedAt: 200, Entries: [] }),
  );
  updateLeasePreview(client, previous);
  expect(renderRental(7, 'managed', undefined, client)).not.toContain('待老租客发货');
  client.clear();
});

it('shows personal reminders as read-only platform messages', () => {
  const page = renderRental(7, 'managed', {
    Entries: [
      {
        Kind: 'todo',
        ExternalID: '90071992547409933',
        ItemName: 'M9',
        Reason: '有买家下单，待您发送报价',
      },
    ],
  });
  expect(page).toContain('我的待办');
  expect(page).toContain('90071992547409933');
  expect(page).toContain('有买家下单，待您发送报价');
  expect(page).not.toContain('待老租客发货');
  expect(page).not.toContain('>催发货<');
});
