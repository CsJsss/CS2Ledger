import LeaseTrend from './rental/LeaseTrend';
import { useCallback, useMemo, useState } from 'react';
import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import FormControlLabel from '@mui/material/FormControlLabel';
import Switch from '@mui/material/Switch';
import MenuItem from '@mui/material/MenuItem';
import { useAccounts } from '../hooks/useAccounts';
import { useBillColumns } from '../hooks/useBillColumns';
import { rentSeries } from './rental/income';
import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import Chip from '@mui/material/Chip';
import Paper from '@mui/material/Paper';
import Skeleton from '@mui/material/Skeleton';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import IconButton from '@mui/material/IconButton';
import Tab from '@mui/material/Tab';
import TextField from '@mui/material/TextField';
import PauseIcon from '@mui/icons-material/Pause';
import PlayArrowIcon from '@mui/icons-material/PlayArrow';
import Tabs from '@mui/material/Tabs';
import Typography from '@mui/material/Typography';
import { type ColumnDef } from '@tanstack/react-table';
import ReactEChartsCore from 'echarts-for-react/lib/core';
import * as echarts from 'echarts/core';
import { LineChart, BarChart } from 'echarts/charts';
import { GridComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import EmptyState from '../components/EmptyState';
import ErrorBanner from '../components/ErrorBanner';
import LeasePolicyDialog from '../components/LeasePolicyDialog';
import SortableTable from '../components/SortableTable';
import {
  useLeaseActions,
  useLeaseIncome,
  useLeasePolicies,
  useLeasePreviewData,
  useLeaseRun,
  useSetLeasePaused,
  useSaveRentRatio,
  useSaveLeasePolicy,
  useUrgeLeaseDelivery,
} from '../hooks/useLease';
import { useUIStore } from '../store/uiStore';
import { formatCNY } from '../lib/format';
import type { leaseauto, model } from '../lib/wails';
import {
  GROUP_LABELS,
  actionItemLabel,
  actionLabel,
  actionStatusLabel,
  groupEntries,
  isExcluded,
  operationLabel,
} from './rental/groups';

echarts.use([LineChart, BarChart, GridComponent, TooltipComponent, CanvasRenderer]);

const fenOrDash = (v: number | null | undefined) => (v == null ? '—' : formatCNY(v));
const msOrDash = (v: number) => (v ? new Date(v).toLocaleString('zh-CN') : '—');

function rentText(raw: string) {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object') return '—';
    const short =
      'short' in parsed && typeof parsed.short === 'number' ? formatCNY(parsed.short) : '—';
    const long = 'long' in parsed && typeof parsed.long === 'number' ? formatCNY(parsed.long) : '—';
    const days =
      'maxDays' in parsed && typeof parsed.maxDays === 'number' ? ` · ${parsed.maxDays} 天` : '';
    return short + ' / ' + long + days;
  } catch {
    return '—';
  }
}

function RentRatioInput({
  policy,
  assetId,
  disabled,
  save,
}: {
  policy: model.LeasePolicy;
  assetId: string;
  disabled: boolean;
  save: (assetId: string, value: string) => void;
}) {
  const saved = String(policy.rentRatioOverrides?.[assetId] ?? '');
  const [value, setValue] = useState(saved);
  const invalid = value !== '' && (!/^[1-9]\d*$/.test(value) || Number(value) > 10000);
  return (
    <Box display="flex" alignItems="center">
      <TextField
        size="small"
        sx={{ width: 100 }}
        disabled={disabled}
        value={value}
        placeholder={policy.minRentBp ? '继承 ' + policy.minRentBp : '未设置'}
        error={invalid}
        helperText={invalid ? '填 1–10000' : undefined}
        inputProps={{
          inputMode: 'numeric',
          'aria-label': '资产 ' + assetId + ' 日租售比下限（万分之）',
        }}
        onChange={(e) => setValue(e.target.value)}
      />
      {value !== saved && (
        <Button size="small" disabled={disabled || invalid} onClick={() => save(assetId, value)}>
          {value ? '保存' : '恢复默认'}
        </Button>
      )}
    </Box>
  );
}

const todoColumns: ColumnDef<leaseauto.PlanEntry>[] = [
  { header: '饰品', accessorFn: (e) => e.ItemName || '—' },
  { header: '悠悠待办消息', accessorFn: (e) => e.Reason || '请到悠悠查看订单' },
  {
    header: '订单号',
    accessorFn: (e) => e.ExternalID,
    cell: ({ getValue }) => <span style={{ userSelect: 'all' }}>{String(getValue())}</span>,
  },
];

function entryColumns(
  onPause: (e: leaseauto.PlanEntry) => void,
  onInclude: (e: leaseauto.PlanEntry) => void,
  onUrge: (e: leaseauto.PlanEntry) => void,
  urgePending: boolean,
  urgedOrders: Set<string>,
  overridden: Set<string>,
  policy: model.LeasePolicy | undefined,
  ratioDisabled: boolean,
  saveRatio: (assetId: string, value: string) => void,
): ColumnDef<leaseauto.PlanEntry>[] {
  return [
    { id: 'item', header: '饰品', accessorFn: (e) => e.ItemName },
    {
      id: 'assetId',
      header: '资产 ID',
      accessorFn: (e) => e.AssetID || '—',
      cell: ({ getValue }) => <span style={{ userSelect: 'all' }}>{String(getValue())}</span>,
    },
    {
      id: 'source',
      header: '来源',
      accessorFn: (e) => {
        if (e.DeliveryState === 'sublet_pending') return '待老租客发货';
        if (e.Kind === 'listing' && e.Expiring) {
          return e.Channel === 'zero_cd' ? '临期 0CD 挂单' : '临期普通挂单';
        }
        if (e.DeliveryState === 'check') return '待核对';
        if (e.Kind === 'listing') return e.Channel === 'zero_cd' ? '转租挂单' : '普通挂单';
        return e.Kind === 'order' ? '订单' : '空闲库存';
      },
    },
    { id: 'expires', header: '到期时间', accessorFn: (e) => msOrDash(e.ExpiresAt) },
    {
      id: 'currentShort',
      header: '当前短租',
      accessorFn: (e) => e.CurrentShortFen ?? 0,
      cell: (info) => fenOrDash(info.row.original.CurrentShortFen),
    },
    {
      id: 'currentLong',
      header: '当前长租',
      accessorFn: (e) => e.CurrentLongFen ?? 0,
      cell: (info) => fenOrDash(info.row.original.CurrentLongFen),
    },
    {
      id: 'suggestedShort',
      header: '建议短租',
      accessorFn: (e) => e.SuggestedShortFen ?? 0,
      cell: (info) => fenOrDash(info.row.original.SuggestedShortFen),
    },
    {
      id: 'suggestedLong',
      header: '建议长租',
      accessorFn: (e) => e.SuggestedLongFen ?? 0,
      cell: (info) => fenOrDash(info.row.original.SuggestedLongFen),
    },
    {
      id: 'marketLow',
      header: '市场最低价',
      accessorFn: (e) => e.MarketLowShortFen ?? 0,
      cell: (info) => fenOrDash(info.row.original.MarketLowShortFen),
    },
    {
      id: 'reference',
      header: '平台参考价',
      accessorFn: (e) => e.ReferenceFen,
      cell: (info) => fenOrDash(info.row.original.ReferenceFen || null),
    },
    {
      id: 'floor',
      header: '日租底价',
      accessorFn: (e) => e.RentFloorFen,
      cell: (info) => fenOrDash(info.row.original.RentFloorFen || null),
    },
    {
      id: 'deposit',
      header: '押金',
      accessorFn: (e) => e.DepositFen ?? 0,
      cell: ({ row }) => {
        const { DepositFen: deposit, DepositRange: range } = row.original;
        if (!range) return fenOrDash(deposit);
        return (
          <Box sx={{ whiteSpace: 'nowrap' }}>
            {fenOrDash(deposit)} {overridden.has(row.original.AssetID) ? '（单件）' : '（默认）'}
            <Typography variant="caption" display="block" color="text.secondary">
              {formatCNY(range.MinFen)} – {formatCNY(range.MaxFen)}
            </Typography>
          </Box>
        );
      },
    },
    {
      id: 'action',
      header: '动作',
      accessorFn: (e) =>
        actionLabel(e.Action) +
        (e.EnableZeroCD && ['reprice', 'list_asset'].includes(e.Action) ? ' + 0CD' : ''),
    },
    {
      id: 'reason',
      header: '处理说明',
      accessorFn: (e) => [e.Reason, e.PricingReason].filter(Boolean).join('；') || '—',
    },
    { id: 'nextCheck', header: '下次检查', accessorFn: (e) => msOrDash(e.NextCheckAt) },
    {
      id: 'rentRatio',
      header: '单件日租售比（万分之）',
      cell: ({ row }) => {
        const id = row.original.AssetID;
        return id && policy && row.original.DeliveryState !== 'sublet_pending' ? (
          <RentRatioInput
            key={id + ':' + (policy.rentRatioOverrides?.[id] ?? '')}
            assetId={id}
            policy={policy}
            disabled={ratioDisabled}
            save={saveRatio}
          />
        ) : (
          '—'
        );
      },
    },
    {
      id: 'pause',
      header: '托管',
      cell: (info) => {
        const e = info.row.original;
        if (e.DeliveryState === 'sublet_pending') {
          const urged = urgedOrders.has(e.ExternalID);
          return (
            <Button
              size="small"
              variant="outlined"
              disabled={urgePending || urged}
              title={urged ? '本次已发送催发货提醒' : '提醒原租客尽快发货'}
              onClick={() => onUrge(e)}
            >
              {urged ? '已催发货' : '催发货'}
            </Button>
          );
        }
        if (!e.PausedReason && isExcluded(e)) return '已排除';
        if (!e.PausedReason && (e.Reason === '未托管' || e.OutOfScope)) {
          if (!e.AssetID || e.AssetID === '0') return '缺少资产 ID';
          return (
            <Button
              size="small"
              variant="outlined"
              disabled={!policy?.enabled || ratioDisabled}
              onClick={() => onInclude(e)}
            >
              托管
            </Button>
          );
        }
        return (
          <IconButton
            size="small"
            onClick={() => onPause(e)}
            title={e.PausedReason ? '恢复托管' : '暂停托管'}
          >
            {e.PausedReason ? (
              <PlayArrowIcon fontSize="small" color="success" />
            ) : (
              <PauseIcon fontSize="small" color="warning" />
            )}
          </IconButton>
        );
      },
      enableSorting: false,
    },
  ];
}

const RUN_MODES = {
  preview: {
    label: '立即预览',
    pending: '预览中…',
    description: '查看库存、挂单和订单的租赁建议。预览不会提交市场操作。',
  },
  simulation: {
    label: '立即模拟',
    pending: '模拟中…',
    description: '按策略检查上架、调价和转租条件，结果会记录在操作历史中。模拟不会提交市场操作。',
  },
  managed: {
    label: '立即执行托管',
    pending: '执行中…',
    description: '按本账号授权执行普通上架、普通或转租挂单调价、开启 0CD 转租，并记录操作结果。',
  },
};

const INCOME_RANGES = [
  { key: '7d', label: '近 7 天', ms: 7 * 24 * 3600 * 1000 },
  { key: '30d', label: '近 30 天', ms: 30 * 24 * 3600 * 1000 },
  { key: 'all', label: '累计', ms: 0 },
  { key: 'custom', label: '自定义', ms: 0 },
];

export default function RentalPage() {
  const selectedAccountId = useUIStore((s) => s.selectedAccountId);

  return <AccountRental key={selectedAccountId} selectedAccountId={selectedAccountId ?? 0} />;
}
function AccountRental({ selectedAccountId }: { selectedAccountId: number }) {
  const [tab, setTab] = useState(selectedAccountId ? 0 : 2);
  const [incomeAccount, setIncomeAccount] = useState(selectedAccountId);
  const { data: accounts = [] } = useAccounts();
  const accountMap = useMemo(() => new Map(accounts.map((a) => [a.ID, a.name])), [accounts]);
  const billColumns = useBillColumns(accountMap);
  const [billSearch, setBillSearch] = useState('');
  const [billType, setBillType] = useState(0);
  const [managedConfirmation, setManagedConfirmation] = useState<{
    revision: number;
    checked: boolean;
  } | null>(null);
  const [policyOpen, setPolicyOpen] = useState(false);
  const [incomeRange, setIncomeRange] = useState('30d');

  const { data: preview } = useLeasePreviewData(selectedAccountId);
  const previewPolicy = preview?.Policies?.find(
    (p) => p.scopeType === 'account' && p.scopeId === '',
  );
  const { mutate: runLease, pendingMode, error: runError } = useLeaseRun(selectedAccountId);
  const pauseMutation = useSetLeasePaused(selectedAccountId);
  const includeMutation = useSaveLeasePolicy(selectedAccountId);
  const resetInclude = includeMutation.reset;
  const [includeTarget, setIncludeTarget] = useState<leaseauto.PlanEntry | null>(null);
  const urgeMutation = useUrgeLeaseDelivery(selectedAccountId);
  const [urgeTarget, setUrgeTarget] = useState<leaseauto.PlanEntry | null>(null);
  const [urgedOrders, setUrgedOrders] = useState<Set<string>>(new Set());
  const [urgeNotice, setUrgeNotice] = useState<{
    severity: 'success' | 'error';
    text: string;
  } | null>(null);
  const [pauseTarget, setPauseTarget] = useState<leaseauto.PlanEntry | null>(null);
  const [pauseReason, setPauseReason] = useState('用户手动暂停');
  const {
    data: policies = [],
    isSuccess: policiesReady,
    error: policyError,
  } = useLeasePolicies(selectedAccountId);
  const { data: actions = [] } = useLeaseActions(selectedAccountId, 200);

  const rangeMs = INCOME_RANGES.find((r) => r.key === incomeRange)?.ms ?? INCOME_RANGES[1].ms;
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');
  const [asOf, setAsOf] = useState(Date.now);
  const custom = incomeRange === 'custom';
  const from = custom ? new Date(start + 'T00:00:00').getTime() : rangeMs ? asOf - rangeMs : 0;
  const to = custom ? new Date(end + 'T23:59:59.999').getTime() + 1 : asOf + 1;
  const { data: income, error: incomeError } = useLeaseIncome(
    incomeAccount,
    from,
    to,
    tab === 2 && to > from,
  );

  const filteredBills = useMemo(() => {
    const search = billSearch.trim().toLowerCase();
    return (income?.Bills ?? [])
      .filter(
        (b) =>
          (!billType || b.typeId === billType) &&
          [b.orderNo, b.typeName, accountMap.get(b.accountId), b.platform].some((s) =>
            s?.toLowerCase().includes(search),
          ),
      )
      .reverse();
  }, [income, billSearch, billType, accountMap]);
  const [showOutOfScope, setShowOutOfScope] = useState(false);
  const [hideExcluded, setHideExcluded] = useState(true);
  const excludedCount = preview?.Entries?.filter(isExcluded).length ?? 0;
  const groups = useMemo(
    () => groupEntries(preview?.Entries ?? [], { showOutOfScope, hideExcluded }),
    [preview, showOutOfScope, hideExcluded],
  );
  const outOfScope = preview?.Entries?.filter((e) => e.OutOfScope).length ?? 0;
  const handleUrge = useCallback((e: leaseauto.PlanEntry) => {
    setUrgeNotice(null);
    setUrgeTarget(e);
  }, []);
  const confirmUrge = () => {
    if (!urgeTarget) return;
    const target = urgeTarget;
    setUrgeNotice(null);
    urgeMutation.mutate(target.ExternalID, {
      onSuccess: () => {
        setUrgedOrders((prev) => {
          const next = new Set(prev);
          next.add(target.ExternalID);
          return next;
        });
        setUrgeNotice({
          severity: 'success',
          text: `已向原租客发送催发货提醒（订单 ${target.ExternalID}）`,
        });
        setUrgeTarget(null);
      },
      onError: (err) => {
        setUrgeNotice({ severity: 'error', text: String(err) });
        setUrgeTarget(null);
      },
    });
  };
  const policy = policies.find((p) => p.scopeType === 'account' && p.scopeId === '');
  const { mutate: saveRatio, isPending: savingRatio, error: ratioError } = useSaveRentRatio();
  const ratioDisabled = savingRatio || !!pendingMode || includeMutation.isPending;
  const columns = useMemo(
    () =>
      entryColumns(
        (e) => setPauseTarget(e),
        (e) => {
          resetInclude();
          setIncludeTarget(e);
        },
        handleUrge,
        urgeMutation.isPending,
        urgedOrders,
        new Set(previewPolicy?.depositOverrides?.map((o) => o.assetId)),
        policy,
        ratioDisabled,
        (assetId, value) => {
          if (policy) saveRatio({ policy, assetId, value });
        },
      ),
    [
      previewPolicy,
      resetInclude,
      handleUrge,
      urgeMutation.isPending,
      urgedOrders,
      policy,
      ratioDisabled,
      saveRatio,
    ],
  );

  const mode =
    policy?.mode === 'simulation' || policy?.mode === 'managed' ? policy.mode : 'preview';
  const run = RUN_MODES[mode];
  const canRun = !!selectedAccountId && policiesReady && !!policy?.enabled && !pendingMode;
  const canConfirm =
    canRun && mode === 'managed' && managedConfirmation?.revision === policy?.revision;

  function includeAsset() {
    if (!includeTarget?.AssetID || !policy || !canRun) return;
    const ids = (type: string) =>
      policies.filter((p) => p.scopeType === type).map((p) => p.scopeId);
    includeMutation.mutate(
      {
        policy,
        categories: ids('category'),
        items: [...new Set([...ids('item'), includeTarget.AssetID])],
        excludes: ids('exclude'),
        templates: policies.filter((p) => p.scopeType === 'template'),
      },
      {
        onSuccess: () => {
          setIncludeTarget(null);
          startRun('preview');
        },
      },
    );
  }

  const simulated =
    preview?.Actions?.filter((a) => a.status === 'simulated' && a.operation !== 'simulation_round')
      .length ?? 0;
  const blocked = preview?.Actions?.filter((a) => a.status === 'simulation_blocked').length ?? 0;
  function startRun(runMode: keyof typeof RUN_MODES) {
    if (!selectedAccountId || pendingMode) return;
    setTab(0);
    runLease(runMode);
  }

  const incomeChartOption = useMemo(() => {
    const days = income?.Days ?? [];
    return {
      grid: { left: 80, right: 16, top: 16, bottom: 28 },
      tooltip: { trigger: 'axis' as const, valueFormatter: (n: number) => formatCNY(n) },
      xAxis: { type: 'category' as const, data: days.map((d) => d.Day) },
      yAxis: {
        type: 'value' as const,
        axisLabel: { formatter: (v: number) => `¥${(v / 100).toFixed(0)}` },
      },
      series: rentSeries(days),
    };
  }, [income]);

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, mb: 2 }}>
        <Typography variant="h5" fontWeight="bold">
          租赁
        </Typography>
        <Box sx={{ flex: 1 }} />
        <Button
          variant="outlined"
          disabled={!policiesReady || !!pendingMode}
          onClick={() => setPolicyOpen(true)}
        >
          策略配置
        </Button>
        {selectedAccountId > 0 && mode !== 'preview' && (
          <Button
            variant="outlined"
            disabled={!canRun}
            onClick={() => startRun('preview')}
            title="重新读取平台数据，不提交上架、调价、转租或催发货操作"
          >
            {pendingMode === 'preview' ? '刷新中…' : '刷新预览'}
          </Button>
        )}
        <Button
          variant="contained"
          disabled={!canRun}
          onClick={() => {
            if (mode === 'managed' && policy) {
              setManagedConfirmation({ revision: policy.revision, checked: false });
              return;
            }
            startRun(mode);
          }}
        >
          {pendingMode === mode ? run.pending : run.label}
        </Button>
      </Box>

      {runError && <ErrorBanner message={String(runError)} />}
      {pauseMutation.isError && <ErrorBanner message={String(pauseMutation.error)} />}
      {policyError && <ErrorBanner message={String(policyError)} />}
      {urgeNotice && (
        <Alert severity={urgeNotice.severity} onClose={() => setUrgeNotice(null)} sx={{ mb: 2 }}>
          {urgeNotice.text}
        </Alert>
      )}
      {(preview?.Warnings ?? []).length > 0 && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          {preview!.Warnings.join('；')}
        </Alert>
      )}

      <Tabs
        value={tab}
        onChange={(_, v: number) => {
          setTab(v);
          if (v === 2) setAsOf(Date.now());
        }}
        sx={{ mb: 2 }}
      >
        <Tab
          disabled={!selectedAccountId}
          aria-describedby={selectedAccountId ? undefined : 'lease-account-hint'}
          label="托管预览"
        />
        <Tab
          disabled={!selectedAccountId}
          aria-describedby={selectedAccountId ? undefined : 'lease-account-hint'}
          label="操作历史"
        />
        <Tab label="收益分析" />
        <Tab disabled={!selectedAccountId} label="出租分析" />
      </Tabs>

      {!selectedAccountId && (
        <Alert id="lease-account-hint" role="note" severity="info" sx={{ mb: 2 }}>
          「托管预览」和「操作历史」按账号查看。请点击右上角的<strong>「所有账号」</strong>
          ，选择一个悠悠有品账号。
          <Typography variant="body2">下方的「收益账号」只用于筛选收益数据。</Typography>
        </Alert>
      )}

      {tab === 3 && !!selectedAccountId && <LeaseTrend accountId={selectedAccountId} />}
      {tab === 0 && (
        <>
          {!preview && !pendingMode && policiesReady && (
            <EmptyState
              title={
                policy?.enabled
                  ? `点击右上角「${mode === 'preview' ? run.label : '刷新预览'}」查看结果`
                  : '配置策略并预览'
              }
              description={
                policy?.enabled
                  ? RUN_MODES.preview.description
                  : '请在「策略配置」中启用租赁策略，并选择运行模式和出租范围。'
              }
            />
          )}
          {((!policiesReady && !policyError) || pendingMode) && (
            <Skeleton variant="rectangular" height={200} />
          )}
          {preview?.Actions?.some(
            (a) => a.status === 'simulated' || a.status === 'simulation_blocked',
          ) && (
            <Alert severity={blocked ? 'warning' : 'info'}>
              本轮模拟通过 {simulated} 件，未通过 {blocked} 件。未向平台提交操作。
            </Alert>
          )}
          {preview && (
            <Box>
              <Typography variant="caption" color="text.secondary">
                快照采集时间：{msOrDash(preview.CollectedAt)}
                {previewPolicy && (
                  <>
                    {' '}
                    · 本轮账号日租售比下限{' '}
                    {previewPolicy.minRentBp ? '万分之 ' + previewPolicy.minRentBp : '未设置'} ·
                    固定底价{' '}
                    {previewPolicy.minDailyRentFen
                      ? formatCNY(previewPolicy.minDailyRentFen)
                      : '未设置'}{' '}
                    · 两者取高，向上取整到分
                  </>
                )}
              </Typography>
              <Typography display="block" variant="caption">
                单件日租售比填 5
                表示万分之五，清空并保存可恢复账号设置。修改从下一轮生效，当前快照保留本轮价格。
              </Typography>
              {ratioError && <Alert severity="error">{String(ratioError)}</Alert>}
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      size="small"
                      checked={showOutOfScope}
                      onChange={(_, checked) => setShowOutOfScope(checked)}
                    />
                  }
                  label={`显示未纳入范围的饰品（${outOfScope} 件）`}
                />
                <FormControlLabel
                  control={
                    <Switch
                      size="small"
                      checked={hideExcluded}
                      onChange={(_, checked) => setHideExcluded(checked)}
                    />
                  }
                  label={`隐藏已排除的饰品（${excludedCount} 件）`}
                />
              </Box>
              {(
                ['todo', 'delivery', 'normal', 'sublet', 'expiring', 'review', 'delisted'] as const
              ).map((g) =>
                (g === 'todo' || g === 'delivery' || g === 'delisted') &&
                !groups[g].length ? null : (
                  <Accordion
                    key={g}
                    defaultExpanded={g !== 'delisted'}
                    disableGutters
                    sx={{ mb: 1 }}
                  >
                    <AccordionSummary
                      id={`lease-${g}-header`}
                      aria-controls={`lease-${g}-content`}
                      expandIcon={<ExpandMoreIcon />}
                      sx={{ '& .MuiAccordionSummary-content': { alignItems: 'center', gap: 1 } }}
                    >
                      <Typography component="span" variant="subtitle1" fontWeight="bold">
                        {GROUP_LABELS[g]}
                      </Typography>
                      <Chip component="span" size="small" label={`${groups[g].length} 件`} />
                    </AccordionSummary>
                    <AccordionDetails>
                      {g === 'sublet' && groups[g].some((e) => e.Kind === 'order') && (
                        <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>
                          0CD 订单的建议租金仅供参考。模拟会复查开启资格，无法保证平台按建议价开通。
                        </Typography>
                      )}
                      {groups[g].length === 0 ? (
                        <Typography variant="body2" color="text.secondary">
                          暂无
                        </Typography>
                      ) : (
                        <SortableTable
                          columns={g === 'todo' ? todoColumns : columns}
                          data={groups[g]}
                          getRowId={(e) => `${e.Kind}:${e.ExternalID}`}
                        />
                      )}
                    </AccordionDetails>
                  </Accordion>
                ),
              )}
            </Box>
          )}
        </>
      )}

      {tab === 1 && (
        <Box>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>
            最近 200 条操作记录。预览和模拟均未提交，实际生效以「已确认」为准。金额单位为元/天。
          </Typography>
          <SortableTable
            localPagination
            columns={[
              {
                id: 'time',
                header: '时间',
                accessorFn: (a) => msOrDash(a.CreatedAt ? Date.parse(String(a.CreatedAt)) : 0),
              },
              { id: 'item', header: '饰品', accessorFn: (a) => actionItemLabel(a.itemName) },
              { id: 'resource', header: '对象', accessorFn: (a) => a.resourceKey },
              { id: 'operation', header: '操作', accessorFn: (a) => operationLabel(a.operation) },
              { id: 'before', header: '原短租 / 长租', accessorFn: (a) => rentText(a.beforeJson) },
              {
                id: 'desired',
                header: '目标短租 / 长租',
                accessorFn: (a) => rentText(a.desiredJson),
              },
              { id: 'status', header: '状态', accessorFn: (a) => actionStatusLabel(a.status) },
              { id: 'reason', header: '原因', accessorFn: (a) => a.reason || '—' },
            ]}
            data={actions}
            getRowId={(a) => String(a.ID)}
          />
        </Box>
      )}

      {tab === 2 && (
        <Box>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 2 }}>
            <TextField
              select
              size="small"
              label="收益账号"
              sx={{ minWidth: 175 }}
              value={incomeAccount}
              onChange={(e) => {
                setIncomeAccount(Number(e.target.value));
                setBillSearch('');
                setAsOf(Date.now());
              }}
            >
              <MenuItem value={0}>全部账号</MenuItem>
              {accounts.map((a) => (
                <MenuItem key={a.ID} value={a.ID}>
                  {a.name}
                </MenuItem>
              ))}
            </TextField>
            {INCOME_RANGES.map((r) => (
              <Chip
                key={r.key}
                label={r.label}
                color={incomeRange === r.key ? 'primary' : 'default'}
                onClick={() => {
                  setIncomeRange(r.key);
                  setAsOf(Date.now());
                }}
              />
            ))}
          </Box>
          {custom && (
            <Box sx={{ display: 'flex', gap: 1, mb: 2 }}>
              <TextField
                size="small"
                type="date"
                label="开始日期"
                InputLabelProps={{ shrink: true }}
                value={start}
                onChange={(e) => setStart(e.target.value)}
              />
              <TextField
                size="small"
                type="date"
                label="结束日期"
                InputLabelProps={{ shrink: true }}
                value={end}
                onChange={(e) => setEnd(e.target.value)}
              />
            </Box>
          )}
          {!(to > from) ? (
            <Alert severity="info">请选择有效日期范围</Alert>
          ) : incomeError ? (
            <ErrorBanner message={String(incomeError)} />
          ) : !income ? (
            <Skeleton variant="rectangular" height={120} />
          ) : (
            <>
              <Box
                sx={{
                  display: 'grid',
                  gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))',
                  gap: 1.5,
                  mb: 2,
                }}
              >
                {[
                  ['租金收入', income.RentFen],
                  ['续租收入', income.RenewalFen],
                  ['租赁服务费', income.FeeFen],
                  ['净租金收入', income.NetFen],
                ].map(([label, v]) => (
                  <Paper key={label as string} sx={{ p: 1.5 }}>
                    <Typography variant="caption" color="text.secondary">
                      {label}
                    </Typography>
                    <Typography variant="h6" fontWeight="bold">
                      {formatCNY(v as number)}
                    </Typography>
                  </Paper>
                ))}
              </Box>
              <Typography variant="caption" color="text.secondary" sx={{ mb: 1, display: 'block' }}>
                {incomeAccount === 0
                  ? `全部账号按北京时间汇总 · ${accounts.filter((a) => a.billLastSyncAt).length}/${accounts.length} 个账号有账单同步记录`
                  : income.LastBillSyncAt
                    ? '账单同步至 ' + msOrDash(income.LastBillSyncAt)
                    : '尚无账单同步记录'}
              </Typography>
              <Accordion defaultExpanded disableGutters sx={{ mb: 1 }}>
                <AccordionSummary
                  id="lease-income-chart-header"
                  aria-controls="lease-income-chart-content"
                  expandIcon={<ExpandMoreIcon />}
                >
                  <Typography component="span" variant="subtitle2" fontWeight="bold">
                    区间累计净租金（折线）与每日净租金（柱形）
                  </Typography>
                </AccordionSummary>
                <AccordionDetails id="lease-income-chart-content">
                  {(income.Days ?? []).length === 0 ? (
                    <Typography variant="body2" color="text.secondary">
                      该区间暂无租金账单（口径与仪表盘出租收益一致：租金 + 续租 + 带符号的服务费）。
                    </Typography>
                  ) : (
                    <ReactEChartsCore
                      echarts={echarts}
                      option={incomeChartOption}
                      style={{ height: 240 }}
                    />
                  )}
                </AccordionDetails>
              </Accordion>
              <Accordion defaultExpanded disableGutters sx={{ mb: 1 }}>
                <AccordionSummary
                  id="lease-income-bills-header"
                  aria-controls="lease-income-bills-content"
                  expandIcon={<ExpandMoreIcon />}
                >
                  <Box component="span" sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                    <Typography component="span" variant="subtitle2" fontWeight="bold">
                      租赁账单明细
                    </Typography>
                    <Chip component="span" size="small" label={`${filteredBills.length} 条`} />
                  </Box>
                </AccordionSummary>
                <AccordionDetails id="lease-income-bills-content">
                  <Box sx={{ display: 'flex', gap: 1, mb: 1 }}>
                    <TextField
                      size="small"
                      value={billSearch}
                      label="搜索订单号、账号或类型"
                      onChange={(e) => setBillSearch(e.target.value)}
                    />
                    <TextField
                      size="small"
                      select
                      label="账单类型"
                      value={billType}
                      sx={{ minWidth: 145 }}
                      onChange={(e) => setBillType(Number(e.target.value))}
                    >
                      <MenuItem value={0}>全部类型</MenuItem>
                      <MenuItem value={3}>租金</MenuItem>
                      <MenuItem value={4}>续租</MenuItem>
                      <MenuItem value={5}>租赁服务费</MenuItem>
                    </TextField>
                  </Box>
                  <SortableTable
                    localPagination
                    columns={billColumns}
                    data={filteredBills}
                    getRowId={(b) => String(b.ID)}
                  />
                </AccordionDetails>
              </Accordion>
            </>
          )}
        </Box>
      )}

      <Dialog
        open={!!managedConfirmation}
        onClose={() => setManagedConfirmation(null)}
        aria-labelledby="managed-run-title"
        maxWidth="xs"
        fullWidth
      >
        <DialogTitle id="managed-run-title">确认立即执行托管</DialogTitle>
        <DialogContent>
          <Typography>
            账号「{accountMap.get(selectedAccountId) || selectedAccountId}」将立即执行一轮真实托管。
          </Typography>
          {managedConfirmation &&
            (canConfirm ? (
              <FormControlLabel
                control={
                  <Checkbox
                    checked={managedConfirmation.checked}
                    onChange={(_, checked) =>
                      setManagedConfirmation({ ...managedConfirmation, checked })
                    }
                  />
                }
                label="我确认本次执行会向悠悠真实提交已授权的出租和转租操作"
              />
            ) : (
              <Alert severity="warning">策略或运行状态已变化，请取消后重新检查。</Alert>
            ))}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setManagedConfirmation(null)}>取消</Button>
          <Button
            variant="contained"
            disabled={!canConfirm || !managedConfirmation?.checked}
            onClick={() => {
              if (!canConfirm || !managedConfirmation?.checked) return;
              setManagedConfirmation(null);
              startRun('managed');
            }}
          >
            确认执行
          </Button>
        </DialogActions>
      </Dialog>
      <LeasePolicyDialog
        accountId={selectedAccountId ?? 0}
        onSimulate={() => startRun('simulation')}
        open={policyOpen && policiesReady}
        onClose={() => setPolicyOpen(false)}
        policies={policies}
      />
      <Dialog
        open={!!urgeTarget}
        onClose={() => !urgeMutation.isPending && setUrgeTarget(null)}
        maxWidth="xs"
        fullWidth
      >
        <DialogTitle>确认催发货</DialogTitle>
        <DialogContent>
          <Typography variant="body2">
            将向悠悠提交一次催发货提醒，催促原租客尽快发货。确认后仅提交一次。
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
            对象：{urgeTarget?.ItemName}（订单 {urgeTarget?.ExternalID}）
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setUrgeTarget(null)} disabled={urgeMutation.isPending}>
            取消
          </Button>
          <Button variant="contained" disabled={urgeMutation.isPending} onClick={confirmUrge}>
            {urgeMutation.isPending ? '提交中…' : '确认催发货'}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog
        open={!!includeTarget}
        onClose={() => !includeMutation.isPending && setIncludeTarget(null)}
        maxWidth="xs"
        fullWidth
      >
        <DialogTitle>纳入单件托管</DialogTitle>
        <DialogContent>
          <Typography>{includeTarget?.ItemName}</Typography>
          <Typography variant="body2" color="text.secondary">
            资产 ID：{includeTarget?.AssetID}
          </Typography>
          <Typography sx={{ mt: 1 }}>
            将这件饰品加入当前账号的单件范围。保存后只刷新预览，后续按账号的运行模式和已有授权处理。
          </Typography>
          {includeMutation.isError && <ErrorBanner message={String(includeMutation.error)} />}
        </DialogContent>
        <DialogActions>
          <Button disabled={includeMutation.isPending} onClick={() => setIncludeTarget(null)}>
            取消
          </Button>
          <Button variant="contained" disabled={!canRun || ratioDisabled} onClick={includeAsset}>
            确认托管
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog open={!!pauseTarget} onClose={() => setPauseTarget(null)} maxWidth="xs" fullWidth>
        <DialogTitle>{pauseTarget?.PausedReason ? '恢复托管' : '暂停托管'}</DialogTitle>
        <DialogContent>
          {!pauseTarget?.PausedReason && (
            <TextField
              fullWidth
              size="small"
              label="暂停原因"
              value={pauseReason}
              onChange={(e) => setPauseReason(e.target.value)}
              sx={{ mt: 1 }}
            />
          )}
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
            对象：{pauseTarget?.ItemName}（
            {pauseTarget?.Kind === 'listing'
              ? '挂单'
              : pauseTarget?.Kind === 'order'
                ? '订单'
                : '资产'}{' '}
            {pauseTarget?.ExternalID}）
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPauseTarget(null)}>取消</Button>
          <Button
            variant="contained"
            color={pauseTarget?.PausedReason ? 'success' : 'warning'}
            disabled={pauseMutation.isPending}
            onClick={() => {
              if (!pauseTarget) return;
              const resume = !!pauseTarget.PausedReason;
              pauseMutation.mutate(
                {
                  resourceKey: pauseTarget.ExternalID,
                  reason: resume ? '' : pauseReason,
                  paused: !resume,
                },
                { onSuccess: () => setPauseTarget(null) },
              );
            }}
          >
            {pauseTarget?.PausedReason ? '恢复' : '暂停'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
}
