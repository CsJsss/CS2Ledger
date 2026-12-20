import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  Alert,
  Box,
  Button,
  LinearProgress,
  MenuItem,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TableSortLabel,
  TextField,
  Typography,
  useTheme,
} from '@mui/material';
import ReactEChartsCore from 'echarts-for-react/lib/core';
import * as echarts from 'echarts/core';
import { LineChart } from 'echarts/charts';
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import { useAccounts } from '../hooks/useAccounts';
import { useSyncAccount } from '../hooks/useSyncAccount';
import { GetInventoryProfits, type model } from '../lib/wails';
import { formatCNY, plHexColor } from '../lib/format';
import PageSearchBar from '../components/PageSearchBar';

echarts.use([LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer]);

const columns = {
  name: '饰品名称',
  quantity: '数量',
  owned: '库存',
  rented: '出租中',
  buyPrice: '购入价',
  marketPrice: '市场价',
  change: '涨跌',
  changeBp: '涨跌幅',
};
type SortKey = keyof typeof columns;

function valueText(value?: number, percent = false, signed = false) {
  if (value == null) return '—';
  return (
    (signed && value > 0 ? '+' : '') + (percent ? (value / 100).toFixed(2) + '%' : formatCNY(value))
  );
}

export default function InventoryProfits({ accountId }: { accountId: number | null }) {
  const accounts = useAccounts();
  const supported = accounts.data?.filter((a) => a.platform === 'youpin') ?? [];
  const [choice, setChoice] = useState<number>();
  const account =
    supported.find((a) => a.ID === (choice ?? accountId)) ??
    (accountId == null ? supported[0] : undefined);
  return (
    <Stack spacing={2}>
      <Typography variant="body2" color="text.secondary">
        数据来自交易平台，目前仅接入悠悠有品（UUYP）。购入价、市场价和涨跌均按平台返回值展示。
      </Typography>
      {accounts.isLoading ? (
        <LinearProgress />
      ) : accounts.error ? (
        <Alert severity="error">{String(accounts.error)}</Alert>
      ) : !supported.length ? (
        <Alert severity="info">请先在账号管理中添加悠悠有品账号并同步。</Alert>
      ) : (
        <>
          <TextField
            select
            size="small"
            label="悠悠有品账号"
            sx={{ width: 230 }}
            value={account?.ID ?? ''}
            onChange={(e) => setChoice(Number(e.target.value))}
          >
            {supported.map((a) => (
              <MenuItem key={a.ID} value={a.ID}>
                {a.name}
              </MenuItem>
            ))}
          </TextField>
          {account ? (
            <AccountProfits key={account.ID} id={account.ID} />
          ) : (
            <Alert severity="info">当前平台暂未接入，请选择悠悠有品账号。</Alert>
          )}
        </>
      )}
    </Stack>
  );
}

function AccountProfits({ id }: { id: number }) {
  const query = useQuery({
    queryKey: ['inventoryProfits', id],
    queryFn: () => GetInventoryProfits(id),
  });
  const sync = useSyncAccount();
  const latest = query.data?.history.at(-1);
  const summary = [
    ['总购入价', latest?.cost],
    ['当前市值', latest?.marketValue],
    ['持仓盈亏', latest?.profit],
    ['收益率', latest?.profitBp],
  ] as const;
  return (
    <>
      <Stack direction="row" spacing={2} alignItems="center">
        <Typography variant="body2" color="text.secondary">
          {latest
            ? '上次成功同步 ' + new Date(latest.syncedAt).toLocaleString('zh-CN')
            : '暂无同步记录'}
        </Typography>
        <Button
          size="small"
          variant="outlined"
          disabled={sync.isPending}
          onClick={() => sync.mutate({ accountId: id })}
        >
          {sync.isPending ? '同步中…' : '同步账号'}
        </Button>
      </Stack>
      {(query.error || sync.error) && (
        <Alert severity="error">{String(query.error ?? sync.error)}</Alert>
      )}
      {!!sync.data?.warnings?.length && (
        <Alert severity="warning">{sync.data.warnings.join('；')}</Alert>
      )}
      {query.isLoading ? (
        <LinearProgress />
      ) : latest && query.data ? (
        <>
          <Box
            sx={{
              display: 'grid',
              gap: 2,
              gridTemplateColumns: { xs: 'repeat(2,1fr)', md: 'repeat(4,1fr)' },
            }}
          >
            {summary.map(([label, value], i) => (
              <Paper key={label} sx={{ p: 2 }}>
                <Typography variant="body2" color="text.secondary">
                  {label}
                </Typography>
                <Typography
                  variant="h5"
                  sx={{ mt: 1, fontVariantNumeric: 'tabular-nums' }}
                  color={i >= 2 && value != null ? plHexColor(value) : undefined}
                >
                  {valueText(value, i === 3, i >= 2)}
                </Typography>
              </Paper>
            ))}
          </Box>
          {latest.missingCost > 0 && (
            <Typography variant="body2" color="text.secondary">
              平台有 {latest.missingCost}{' '}
              件饰品缺少购入价，缺失值以“—”显示。平台汇总盈亏可能与市值减去成本的结果不同。
            </Typography>
          )}
          <ProfitHistory history={query.data.history} />
          <ProfitTable items={query.data.items} />
        </>
      ) : (
        !query.error && (
          <Alert severity="info">同步账号后可查看持仓收益，历史曲线从首次成功同步开始记录。</Alert>
        )
      )}
    </>
  );
}

function ProfitHistory({ history }: { history: model.InventoryProfitSnapshot[] }) {
  const [days, setDays] = useState(30);
  const theme = useTheme();
  const start = new Date();
  start.setHours(0, 0, 0, 0);
  start.setDate(start.getDate() - days + 1);
  const points = days ? history.filter((p) => new Date(p.day + 'T00:00:00') >= start) : history;
  const color = theme.palette.text.secondary;
  const series = [
    ['持仓市值', 'marketValue'],
    ['持仓成本', 'cost'],
    ['浮动盈亏', 'profit'],
  ] as const;
  return (
    <Paper sx={{ p: 2 }}>
      <Stack direction="row" justifyContent="space-between" alignItems="center">
        <Typography variant="subtitle1" fontWeight={600}>
          持仓收益走势
        </Typography>
        <TextField
          size="small"
          select
          value={days}
          onChange={(e) => setDays(Number(e.target.value))}
          SelectProps={{ inputProps: { 'aria-label': '时间范围' } }}
        >
          {[7, 30, 90, 0].map((n) => (
            <MenuItem key={n} value={n}>
              {n ? '近 ' + n + ' 天' : '全部'}
            </MenuItem>
          ))}
        </TextField>
      </Stack>
      {points.length < 2 ? (
        <Typography color="text.secondary" variant="body2" sx={{ py: 2 }}>
          {points.length ? '已记录 1 天，在另一天同步后即可查看曲线。' : '所选时间范围暂无记录。'}
        </Typography>
      ) : (
        <ReactEChartsCore
          echarts={echarts}
          style={{ height: 240 }}
          option={{
            tooltip: {
              trigger: 'axis',
              valueFormatter: (v: number | null) =>
                v == null ? '—' : formatCNY(Math.round(v * 100)),
            },
            legend: { textStyle: { color } },
            grid: { left: 12, right: 24, bottom: 8, containLabel: true },
            xAxis: { type: 'category', data: points.map((p) => p.day), axisLabel: { color } },
            yAxis: {
              type: 'value',
              name: '元',
              nameTextStyle: { color },
              axisLabel: { color },
              splitLine: { lineStyle: { color: theme.palette.divider } },
            },
            series: series.map(([name, k]) => ({
              name,
              type: 'line',
              data: points.map((p) => (p[k] == null ? null : p[k] / 100)),
            })),
          }}
        />
      )}
    </Paper>
  );
}

function ProfitTable({ items }: { items: model.InventoryProfit[] }) {
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('全部');
  const [sort, setSort] = useState<SortKey>('marketPrice');
  const [desc, setDesc] = useState(true);
  const [page, setPage] = useState(0);
  const rows = items
    .filter(
      (i) =>
        i.name.toLowerCase().includes(search.trim().toLowerCase()) &&
        (filter === '全部' ||
          (filter === '盈利' && (i.change ?? 0) > 0) ||
          (filter === '亏损' && (i.change ?? 0) < 0) ||
          (filter === '缺失成本' && i.buyPrice == null)),
    )
    .sort((a, b) => {
      const x = a[sort],
        y = b[sort];
      if (x == null || y == null) return Number(x == null) - Number(y == null);
      return (
        (desc ? -1 : 1) *
        (typeof x === 'string' ? x.localeCompare(String(y), 'zh-CN') : x - Number(y))
      );
    });
  const current = Math.min(page, Math.max(0, Math.ceil(rows.length / 30) - 1));
  return (
    <Paper>
      <Stack direction="row" alignItems="center" spacing={2} sx={{ p: 2 }}>
        <Typography variant="subtitle1" fontWeight={600} sx={{ flex: 1 }}>
          收益明细
        </Typography>
        <TextField
          select
          size="small"
          value={filter}
          label="盈亏状态"
          sx={{ minWidth: 120 }}
          onChange={(e) => {
            setFilter(e.target.value);
            setPage(0);
          }}
        >
          {['全部', '盈利', '亏损', '缺失成本'].map((f) => (
            <MenuItem key={f} value={f}>
              {f}
            </MenuItem>
          ))}
        </TextField>
        <PageSearchBar
          value={search}
          onChange={(v) => {
            setSearch(v);
            setPage(0);
          }}
          placeholder="搜索饰品名称"
        />
      </Stack>
      <TableContainer>
        <Table
          size="small"
          sx={{ '& td, & th': { whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' } }}
        >
          <TableHead>
            <TableRow>
              {(Object.keys(columns) as SortKey[]).map((k) => (
                <TableCell key={k} align={k === 'name' ? 'left' : 'right'}>
                  <TableSortLabel
                    active={sort === k}
                    direction={sort === k && desc ? 'desc' : 'asc'}
                    onClick={() => {
                      setSort(k);
                      setDesc(k === sort ? !desc : k !== 'name');
                      setPage(0);
                    }}
                  >
                    {columns[k]}
                  </TableSortLabel>
                </TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {rows.slice(current * 30, current * 30 + 30).map((i) => (
              <TableRow key={i.itemKey} hover>
                <TableCell>{i.name}</TableCell>
                <TableCell align="right">{i.quantity}</TableCell>
                <TableCell align="right">{i.owned}</TableCell>
                <TableCell align="right">{i.rented}</TableCell>
                <TableCell align="right">{valueText(i.buyPrice)}</TableCell>
                <TableCell align="right">{valueText(i.marketPrice)}</TableCell>
                <TableCell align="right" sx={{ color: plHexColor(i.change ?? 0) }}>
                  {valueText(i.change, false, true)}
                </TableCell>
                <TableCell align="right" sx={{ color: plHexColor(i.changeBp ?? 0) }}>
                  {valueText(i.changeBp, true, true)}
                </TableCell>
              </TableRow>
            ))}
            {!rows.length && (
              <TableRow>
                <TableCell colSpan={8} align="center">
                  {items.length ? '没有符合条件的饰品' : '暂无持仓'}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        component="div"
        count={rows.length}
        rowsPerPage={30}
        rowsPerPageOptions={[30]}
        page={current}
        onPageChange={(_, p) => setPage(p)}
        labelDisplayedRows={({ from, to, count }) => from + '–' + to + ' / ' + count + ' 条'}
      />
    </Paper>
  );
}
