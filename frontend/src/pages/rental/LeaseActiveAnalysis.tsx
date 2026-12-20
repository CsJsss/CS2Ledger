import { useMemo, useState } from 'react';
import Accordion from '@mui/material/Accordion';
import AccordionDetails from '@mui/material/AccordionDetails';
import AccordionSummary from '@mui/material/AccordionSummary';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Chip from '@mui/material/Chip';
import FormControlLabel from '@mui/material/FormControlLabel';
import Paper from '@mui/material/Paper';
import Skeleton from '@mui/material/Skeleton';
import Switch from '@mui/material/Switch';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { type ColumnDef } from '@tanstack/react-table';
import ErrorBanner from '../../components/ErrorBanner';
import SortableTable from '../../components/SortableTable';
import { useLeaseActiveAnalysis } from '../../hooks/useLease';
import {
  DEFAULT_LEASE_ACTIVE_REFRESH_HOURS,
  DEFAULT_LEASE_SERVICE_FEE_PCT,
  DEFAULT_LEASE_SUBLET_RATE_PCT,
} from '../../lib/constants';
import { formatCNY } from '../../lib/format';
import type { leaseauto } from '../../lib/wails';
import { useUIStore } from '../../store/uiStore';
import {
  type ActiveCategoryRow,
  type MergedActiveOrder,
  activeValuation,
  clampRefreshHours,
  groupActiveOrdersByCategory,
  leaseCategoryLabel,
  mergeSameItemOrders,
  orderPermille,
  rentSharePct,
  summarizeActiveOrders,
} from './activeAnalysis';
import { estimateAnnualizedPct, formatAnnualizedPct, formatPermille } from './trend';

type ActiveOrder = leaseauto.LeaseActiveOrder;

const EMPTY_ORDERS: ActiveOrder[] = [];

const msOrDash = (v: number) => (v ? new Date(v).toLocaleString('zh-CN') : '—');

function formatShare(share: number | null): string {
  return share == null ? '—' : share.toFixed(1) + '%';
}

export default function LeaseActiveAnalysis({ accountId }: { accountId: number }) {
  const { data, error, isLoading, isFetching, refetch } = useLeaseActiveAnalysis(accountId);
  const serviceFeePct = useUIStore((s) => s.leaseServiceFeePct ?? DEFAULT_LEASE_SERVICE_FEE_PCT);
  const subletRatePct = useUIStore((s) => s.leaseSubletRatePct ?? DEFAULT_LEASE_SUBLET_RATE_PCT);
  const refreshHours = useUIStore(
    (s) => s.leaseActiveRefreshHours ?? DEFAULT_LEASE_ACTIVE_REFRESH_HOURS,
  );
  const setRefreshHours = useUIStore((s) => s.setLeaseActiveRefreshHours);
  const [mergeSameItem, setMergeSameItem] = useState(false);
  const orders = data?.Orders ?? EMPTY_ORDERS;

  const summary = useMemo(() => summarizeActiveOrders(orders), [orders]);
  const categoryRows = useMemo(() => groupActiveOrdersByCategory(orders), [orders]);
  const mergedOrders = useMemo(() => mergeSameItemOrders(orders), [orders]);

  const itemColumns = useMemo<ColumnDef<ActiveOrder>[]>(() => {
    return [
      { id: 'item', header: '饰品', accessorFn: (o) => o.ItemName || '未知饰品' },
      {
        id: 'category',
        header: '类型',
        accessorFn: (o) => leaseCategoryLabel(o.Category),
      },
      {
        id: 'orderStatus',
        header: '订单状态',
        accessorFn: (o) => o.OrderStatus || '—',
        cell: ({ row }) => row.original.OrderStatus || '—',
      },
      {
        id: 'zeroCD',
        header: '0CD',
        accessorFn: (o) => (o.SubletEnabled == null ? -1 : o.SubletEnabled ? 1 : 0),
        cell: ({ row }) =>
          row.original.SubletEnabled == null
            ? '—'
            : row.original.SubletEnabled
              ? '已开启'
              : '未开启',
      },
      {
        id: 'assetId',
        header: '资产 ID',
        accessorFn: (o) => o.AssetID || '—',
        cell: ({ getValue }) => <span style={{ userSelect: 'all' }}>{String(getValue())}</span>,
      },
      {
        id: 'dailyRent',
        header: '日租金/天',
        meta: { align: 'right' },
        accessorFn: (o) => o.DailyRentFen ?? -1,
        cell: ({ row }) =>
          row.original.DailyRentFen == null ? '—' : formatCNY(row.original.DailyRentFen),
      },
      {
        id: 'reference',
        header: '参考价值',
        meta: { align: 'right' },
        accessorFn: (o) => o.ReferenceFen,
        cell: ({ row }) =>
          row.original.ReferenceFen > 0 ? formatCNY(row.original.ReferenceFen) : '—',
      },
      {
        id: 'permille',
        header: '日租售比',
        meta: { align: 'right' },
        accessorFn: (o) => orderPermille(o) ?? -1,
        cell: ({ row }) => {
          const v = orderPermille(row.original);
          return v == null ? '—' : formatPermille(v);
        },
      },
      {
        id: 'annualized',
        header: '估算年化',
        meta: { align: 'right' },
        accessorFn: (o) =>
          estimateAnnualizedPct(orderPermille(o), serviceFeePct, subletRatePct) ?? -Infinity,
        cell: ({ row }) => {
          const v = estimateAnnualizedPct(
            orderPermille(row.original),
            serviceFeePct,
            subletRatePct,
          );
          return v == null ? '—' : formatAnnualizedPct(v);
        },
      },
      {
        id: 'share',
        header: '日租金占比',
        meta: { align: 'right' },
        accessorFn: (o) => rentSharePct(o.DailyRentFen, summary.totalRentFen) ?? -1,
        cell: ({ row }) =>
          formatShare(rentSharePct(row.original.DailyRentFen, summary.totalRentFen)),
      },
      {
        id: 'leaseDays',
        header: '出租天数',
        meta: { align: 'right' },
        accessorFn: (o) => o.LeaseDays,
        cell: ({ row }) => (row.original.LeaseDays > 0 ? `${row.original.LeaseDays} 天` : '—'),
      },
      {
        id: 'expires',
        header: '到期时间',
        accessorFn: (o) => o.ExpiresAt,
        cell: ({ row }) => msOrDash(row.original.ExpiresAt),
      },
    ];
  }, [serviceFeePct, subletRatePct, summary.totalRentFen]);

  const mergedColumns = useMemo<ColumnDef<MergedActiveOrder>[]>(() => {
    return [
      { id: 'item', header: '饰品', accessorFn: (o) => o.ItemName },
      {
        id: 'category',
        header: '类型',
        accessorFn: (o) => leaseCategoryLabel(o.Category),
      },
      {
        id: 'count',
        header: '件数',
        meta: { align: 'right' },
        accessorFn: (o) => o.count,
      },
      {
        id: 'dailyRent',
        header: '平均日租金/天',
        meta: { align: 'right' },
        accessorFn: (o) => o.averageRentFen ?? -1,
        cell: ({ row }) =>
          row.original.averageRentFen == null ? '—' : formatCNY(row.original.averageRentFen),
      },
      {
        id: 'totalRent',
        header: '总租金/天',
        meta: { align: 'right' },
        accessorFn: (o) => (o.rentCount > 0 ? o.totalRentFen : -1),
        cell: ({ row }) =>
          row.original.rentCount > 0 ? formatCNY(row.original.totalRentFen) : '—',
      },
      {
        id: 'reference',
        header: '平均参考价值',
        meta: { align: 'right' },
        accessorFn: (o) => o.averageReferenceFen ?? -1,
        cell: ({ row }) =>
          row.original.averageReferenceFen == null
            ? '—'
            : formatCNY(row.original.averageReferenceFen),
      },
      {
        id: 'permille',
        header: '日租售比',
        meta: { align: 'right' },
        accessorFn: (o) => o.permille ?? -1,
        cell: ({ row }) => {
          const v = row.original.permille;
          return v == null ? '—' : formatPermille(v);
        },
      },
      {
        id: 'annualized',
        header: '估算年化',
        meta: { align: 'right' },
        accessorFn: (o) =>
          estimateAnnualizedPct(o.permille, serviceFeePct, subletRatePct) ?? -Infinity,
        cell: ({ row }) => {
          const v = estimateAnnualizedPct(row.original.permille, serviceFeePct, subletRatePct);
          return v == null ? '—' : formatAnnualizedPct(v);
        },
      },
      {
        id: 'share',
        header: '日租金占比',
        meta: { align: 'right' },
        accessorFn: (o) => rentSharePct(o.totalRentFen, summary.totalRentFen) ?? -1,
        cell: ({ row }) =>
          formatShare(rentSharePct(row.original.totalRentFen, summary.totalRentFen)),
      },
      {
        id: 'leaseDays',
        header: '平均出租天数',
        meta: { align: 'right' },
        accessorFn: (o) => o.averageLeaseDays ?? 0,
        cell: ({ row }) =>
          row.original.averageLeaseDays == null
            ? '—'
            : `${row.original.averageLeaseDays.toFixed(1)} 天`,
      },
      {
        id: 'expires',
        header: '最早到期',
        accessorFn: (o) => o.ExpiresAt,
        cell: ({ row }) => msOrDash(row.original.ExpiresAt),
      },
    ];
  }, [serviceFeePct, subletRatePct, summary.totalRentFen]);

  const categoryColumns = useMemo<ColumnDef<ActiveCategoryRow>[]>(() => {
    return [
      { id: 'label', header: '类型', accessorFn: (r) => r.label },
      {
        id: 'count',
        header: '在租件数',
        meta: { align: 'right' },
        accessorFn: (r) => r.count,
      },
      {
        id: 'dailyRent',
        header: '日租金合计/天',
        meta: { align: 'right' },
        accessorFn: (r) => r.totalRentFen,
        cell: ({ row }) =>
          row.original.rentCount > 0 ? formatCNY(row.original.totalRentFen) : '—',
      },
      {
        id: 'reference',
        header: '参考价值合计',
        meta: { align: 'right' },
        accessorFn: (r) => r.totalValueFen,
        cell: ({ row }) =>
          row.original.valueCount > 0 ? formatCNY(row.original.totalValueFen) : '—',
      },
      {
        id: 'permille',
        header: '日租售比',
        meta: { align: 'right' },
        accessorFn: (r) => r.permille ?? -1,
        cell: ({ row }) => {
          const v = row.original.permille;
          return v == null ? '—' : formatPermille(v);
        },
      },
      {
        id: 'annualized',
        header: '估算年化',
        meta: { align: 'right' },
        accessorFn: (r) =>
          estimateAnnualizedPct(r.permille, serviceFeePct, subletRatePct) ?? -Infinity,
        cell: ({ row }) => {
          const v = estimateAnnualizedPct(row.original.permille, serviceFeePct, subletRatePct);
          return v == null ? '—' : formatAnnualizedPct(v);
        },
      },
      {
        id: 'share',
        header: '日租金占比',
        meta: { align: 'right' },
        accessorFn: (r) => rentSharePct(r.totalRentFen, summary.totalRentFen) ?? -1,
        cell: ({ row }) =>
          formatShare(rentSharePct(row.original.totalRentFen, summary.totalRentFen)),
      },
    ];
  }, [serviceFeePct, subletRatePct, summary.totalRentFen]);

  const pendingNote =
    data && data.PendingExcluded > 0 ? `另有待发货/转交中 ${data.PendingExcluded} 件未计入。` : '';
  const { platform, valueFen, permille } = activeValuation(summary, data?.PlatformSummary);
  const annualized = estimateAnnualizedPct(permille, serviceFeePct, subletRatePct);
  const cards = [
    {
      label: '在租件数',
      value: `${summary.count} 件`,
      hint:
        data && data.PendingExcluded > 0
          ? `另有待发货/转交中 ${data.PendingExcluded} 件未计入`
          : '待发货/转交中订单不计入',
    },
    {
      label: '日租金合计',
      value: summary.rentCount > 0 ? `${formatCNY(summary.totalRentFen)}/天` : '—',
      hint: `${summary.rentCount}/${summary.count} 件有日租金`,
    },
    {
      label: platform ? '平台参考价值合计' : '参考价值合计',
      value: valueFen > 0 ? formatCNY(valueFen) : '—',
      hint: platform
        ? `平台汇总 ${platform.Orders} 件 · 缺少单件参考价`
        : `${summary.valueCount}/${summary.count} 件有参考价`,
    },
    {
      label: platform ? '平台汇总估算年化' : '估算年化',
      value: annualized == null ? '—' : formatAnnualizedPct(annualized),
      hint:
        platform && permille != null
          ? `日租售比 ${formatPermille(permille)} · ${formatCNY(platform.RentFen)}/天`
          : `日租售比 ${permille == null ? '—' : formatPermille(permille)} · ${summary.matchedCount}/${summary.count} 件匹配`,
    },
  ];

  return (
    <Accordion defaultExpanded disableGutters sx={{ mb: 1 }}>
      <AccordionSummary
        id="lease-active-analysis-header"
        aria-controls="lease-active-analysis-content"
        expandIcon={<ExpandMoreIcon />}
      >
        <Box component="span" sx={{ display: 'flex', alignItems: 'center', gap: 1, width: '100%' }}>
          <Typography component="span" variant="subtitle2" fontWeight="bold">
            在租饰品分析（当前快照）
          </Typography>
          {data && <Chip component="span" size="small" label={`${summary.count} 件`} />}
          <Box component="span" sx={{ flex: 1 }} />
          <Button
            size="small"
            variant="outlined"
            onClick={(e) => {
              e.stopPropagation();
              void refetch();
            }}
            disabled={isFetching}
          >
            {isFetching ? '刷新中…' : '刷新'}
          </Button>
        </Box>
      </AccordionSummary>
      <AccordionDetails id="lease-active-analysis-content">
        <Box
          sx={{
            display: 'flex',
            flexWrap: 'wrap',
            gap: 1.5,
            alignItems: 'center',
            mb: 1.5,
          }}
        >
          <TextField
            size="small"
            type="number"
            label="自动刷新间隔（小时）"
            value={refreshHours}
            onChange={(e) => setRefreshHours(clampRefreshHours(Number(e.target.value)))}
            inputProps={{ min: 1, step: 1 }}
            sx={{ width: 190 }}
          />
          <Typography variant="caption" color="text.secondary">
            默认 {DEFAULT_LEASE_ACTIVE_REFRESH_HOURS}{' '}
            小时；缓存按账号保存在本地，手动「刷新」立即请求。
          </Typography>
        </Box>
        {error ? (
          <ErrorBanner message={String(error)} />
        ) : isLoading || !data ? (
          <Skeleton variant="rectangular" height={140} />
        ) : orders.length === 0 ? (
          <Typography variant="body2" color="text.secondary">
            当前没有在租订单。{pendingNote}
          </Typography>
        ) : (
          <>
            <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1.5 }}>
              快照时间：{msOrDash(data.CollectedAt)} ·
              基于当前出租订单的日租金测算，不是历史已实现收益；在租件数和日租金不含待发货及转交中订单。
              {platform
                ? '参考价值和年化采用本次查询的平台汇总，可能包含待发货或转交中订单。'
                : '订单缺少参考价时，优先使用最近 24 小时从悠悠记录的同款参考价，其次使用 CSQAQ 自动更新的悠悠售价。运行租赁预览可更新库存和挂单参考价。'}
            </Typography>
            <Box
              sx={{
                display: 'grid',
                gap: 1.5,
                gridTemplateColumns: {
                  xs: '1fr',
                  sm: 'repeat(2, minmax(0, 1fr))',
                  lg: 'repeat(4, minmax(0, 1fr))',
                },
                mb: 2,
              }}
            >
              {cards.map((card) => (
                <Paper key={card.label} variant="outlined" sx={{ p: 1.5, minWidth: 0 }}>
                  <Typography variant="caption" color="text.secondary">
                    {card.label}
                  </Typography>
                  <Typography variant="h6" fontWeight="bold">
                    {card.value}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" display="block">
                    {card.hint}
                  </Typography>
                </Paper>
              ))}
            </Box>
            <Typography variant="subtitle2" fontWeight="bold" sx={{ mb: 1 }}>
              类型收益排行（当前在租）
            </Typography>
            <SortableTable
              columns={categoryColumns}
              data={categoryRows}
              getRowId={(r) => r.category}
            />
            <Box
              sx={{
                mt: 2,
                mb: 1,
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                gap: 1,
              }}
            >
              <Typography variant="subtitle2" fontWeight="bold">
                单件收益排行（当前在租）
              </Typography>
              <FormControlLabel
                sx={{ ml: 'auto' }}
                control={
                  <Switch
                    size="small"
                    checked={mergeSameItem}
                    onChange={(_, checked) => setMergeSameItem(checked)}
                  />
                }
                label="合并同款饰品（取平均值）"
              />
            </Box>
            {mergeSameItem && (
              <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1 }}>
                同名饰品合并为一行，件数和日租金分别求和。平均日租金、平均参考价值和平均出租天数分别按已知值计算。日租售比按匹配订单的日租金合计
                ÷ 参考价值合计计算，日租金占比按合计日租金计算。最早到期取该组最早的到期时间。
              </Typography>
            )}
            {mergeSameItem ? (
              <SortableTable
                localPagination
                columns={mergedColumns}
                data={mergedOrders}
                getRowId={(o) => o.ItemName}
              />
            ) : (
              <SortableTable
                localPagination
                columns={itemColumns}
                data={orders}
                getRowId={(o) => o.OrderID || o.AssetID}
              />
            )}
          </>
        )}
      </AccordionDetails>
    </Accordion>
  );
}
