import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';
import LeaseActiveAnalysis from '../pages/rental/LeaseActiveAnalysis';

it('renders current active lease summary and rankings', () => {
  const client = new QueryClient();
  client.setQueryData(['leaseActiveAnalysis', 7], {
    AccountID: 7,
    CollectedAt: 1700000000000,
    PendingExcluded: 1,
    Orders: [
      {
        OrderID: 'o-1',
        AssetID: 'a-1',
        TemplateID: 't1',
        ItemName: 'AK-47 | Redline',
        Category: 'rifle',
        OrderStatus: '租赁中',
        SubletEnabled: true,
        LeaseDays: 8,
        DailyRentFen: 120,
        ReferenceFen: 12000,
        ExpiresAt: 1700003600000,
      },
      {
        OrderID: 'o-2',
        AssetID: 'a-2',
        TemplateID: 't2',
        ItemName: '爪子刀（★） | 自动化',
        Category: 'knife',
        OrderStatus: '白玩中',
        SubletEnabled: false,
        DailyRentFen: 200,
        ReferenceFen: 10000,
        ExpiresAt: 0,
      },
    ],
  });
  const html = renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <LeaseActiveAnalysis accountId={7} />
    </QueryClientProvider>,
  );
  expect(html).toContain('在租饰品分析（当前快照）');
  expect(html).toContain('2 件');
  expect(html).toContain('另有待发货/转交中 1 件未计入');
  expect(html).toContain('类型收益排行（当前在租）');
  expect(html).toContain('单件收益排行（当前在租）');
  expect(html).toContain('AK-47 | Redline');
  expect(html).toContain('日租售比');
  expect(html).toContain('订单状态');
  expect(html).toContain('出租天数');
  expect(html).toContain('8 天');
  expect(html).toContain('租赁中');
  expect(html).toContain('白玩中');
  expect(html).toContain('已开启');
  expect(html).toContain('未开启');
});

it('labels platform totals separately from active rent when item prices are missing', () => {
  const client = new QueryClient();
  client.setQueryData(['leaseActiveAnalysis', 7], {
    AccountID: 7,
    CollectedAt: 1700000000000,
    PendingExcluded: 1,
    Orders: [{ OrderID: '1', ItemName: 'AK-47', DailyRentFen: 120, ReferenceFen: 0 }],
    PlatformSummary: { Orders: 2, RentFen: 200, ValueFen: 100000 },
  });
  const html = renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <LeaseActiveAnalysis accountId={7} />
    </QueryClientProvider>,
  );
  expect(html).toContain('平台汇总 2 件');
  expect(html).toContain('平台汇总估算年化');
  expect(html).toContain('1.20/天');
  expect(html).toContain('2.000‰');
  expect(html).toContain('2.00/天');
});
