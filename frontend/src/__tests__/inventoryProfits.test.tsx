import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';
import InventoryProfits from '../pages/InventoryProfits';

function render(accountId: number | null) {
  const client = new QueryClient();
  client.setQueryData(
    ['accounts'],
    [
      { ID: 1, name: '悠悠测试', platform: 'youpin' },
      { ID: 2, name: '其他', platform: 'buff' },
    ],
  );
  client.setQueryData(['inventoryProfits', 1], {
    items: [
      {
        name: '测试饰品',
        itemKey: 'a',
        buyPrice: 281000,
        marketPrice: 277000,
        change: -4000,
        changeBp: -143,
      },
      { name: '未知成本', itemKey: 'b' },
    ],
    history: [{ syncedAt: Date.now(), day: '2026-01-02', missingCost: 1, profit: 0 }],
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <InventoryProfits accountId={accountId} />
    </QueryClientProvider>,
  );
}

it('shows UUYP data, signed percentages and missing prices', () => {
  const html = render(null);
  for (const text of [
    '数据来自交易平台，目前仅接入悠悠有品（UUYP）',
    '测试饰品',
    '¥2,810.00',
    '¥2,770.00',
    '-¥40.00',
    '-1.43%',
    '未知成本',
    '>—<',
    '¥0.00',
  ])
    expect(html).toContain(text);
});
it('does not substitute UUYP data when another platform is selected', () => {
  const html = render(2);
  expect(html).toContain('当前平台暂未接入');
  expect(html).not.toContain('测试饰品');
});
