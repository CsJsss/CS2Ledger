import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';
import { orm } from '../../wailsjs/go/models';
import RankingPage from '../pages/RankingPage';

const firstPage = { sortBy: 'spread_rate', sortDir: 'desc', page: 1, pageSize: 50 };

function renderRanking(items: unknown[], total: number) {
  const client = new QueryClient();
  client.setQueryData(
    ['arbitrage', firstPage],
    orm.GoodsPriceQueryResult.createFrom({ Items: items, Total: total }),
  );
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <RankingPage />
    </QueryClientProvider>,
  );
}

it('renders a new ranking with zero prices', () => {
  const page = renderRanking([], 0);
  expect(page).toContain('共 0 条');
  expect(page).toContain('暂无数据');
});

it('displays the Wails total separately from the rows on the current page', () => {
  const page = renderRanking(
    [
      {
        goodId: 1,
        name: '测试饰品',
        bestBuyPrice: 10,
        bestSellPrice: 12,
        maxSpread: 2,
        maxSpreadRate: 0.2,
      },
    ],
    51,
  );
  expect(page).toContain('共 51 条');
  expect(page).toContain('测试饰品');
  expect(page).toContain('20.00%');
});
