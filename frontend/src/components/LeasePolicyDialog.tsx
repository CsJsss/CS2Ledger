import { useEffect, useMemo, useState } from 'react';
import LeaseDepositFields from './LeaseDepositFields';
import { depositDraft, MIN_DEPOSIT_BP, parseDeposit, type DepositDraft } from '../lib/leaseDeposit';
import Autocomplete from '@mui/material/Autocomplete';
import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import FormHelperText from '@mui/material/FormHelperText';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import { useAccounts } from '../hooks/useAccounts';
import {
  useLeaseAssets,
  useLeasePreviewData,
  useLeasePolicies,
  useSaveLeasePolicy,
} from '../hooks/useLease';
import type { model } from '../lib/wails';

const FREE_RENT_CAP_FEN = 71; // 免费租平台日租上限（0.71 元）
const MIN_DEPOSIT_MULTIPLE = MIN_DEPOSIT_BP / 10000;

// isFreeRentRow 识别「免费租」用户标记行：贴地策略 + 0.71 封顶。
function isFreeRentRow(p: model.LeasePolicy): boolean {
  return p.pricingMode === 'lowest_minus_one' && p.maxDailyRentFen === FREE_RENT_CAP_FEN;
}

// freeRentTemplateRow 生成免费租标记对应的模板行。
function freeRentTemplateRow(templateId: string): model.LeasePolicy {
  return {
    ID: 0,
    accountId: 0,
    scopeType: 'template',
    scopeId: templateId,
    revision: 0,
    enabled: true,
    pricingMode: 'lowest_minus_one',
    maxDailyRentFen: FREE_RENT_CAP_FEN,
  } as model.LeasePolicy;
}

// parseTemplatePricing parses "templateId median5|lowest_minus_one [max元]" lines.
function parseTemplatePricing(text: string): model.LeasePolicy[] {
  const rows: model.LeasePolicy[] = [];
  for (const line of text.split(/\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const parts = trimmed.split(/\s+/);
    const scopeId = parts[0];
    const mode = parts[1] || 'median5';
    if (mode !== 'median5' && mode !== 'lowest_minus_one') {
      throw new Error(`模板定价行无效：${trimmed}`);
    }
    let maxDailyRentFen = 0;
    if (parts[2]) {
      const fen = yuanToFenText(parts[2]);
      if (fen == null) throw new Error(`模板定价上限无效：${trimmed}`);
      maxDailyRentFen = fen;
    }
    rows.push({
      ID: 0,
      accountId: 0,
      scopeType: 'template',
      scopeId,
      revision: 0,
      enabled: true,
      pricingMode: mode,
      maxDailyRentFen,
    } as model.LeasePolicy);
  }
  return rows;
}

const SCOPE_LABELS: Record<string, string> = {
  account: '账号',
  category: '类型',
  item: '单品',
  template: '同款模板',
  exclude: '排除',
};

// 元 → 分（十进制字符串，避免浮点误差）
function yuanToFenText(yuan: string): number | null {
  const m = yuan.trim().match(/^(\d+)(?:\.(\d{0,2}))?$/);
  if (!m) return null;
  const frac = (m[2] ?? '').padEnd(2, '0');
  return Number(m[1]) * 100 + Number(frac);
}

function fenToYuanText(fen: number | null | undefined): string {
  if (fen == null || fen === 0) return '';
  const yuan = Math.floor(fen / 100);
  const frac = String(fen % 100).padStart(2, '0');
  return `${yuan}.${frac}`;
}

interface Props {
  accountId: number;
  open: boolean;
  onClose: () => void;
  onSimulate: () => void;
  policies: model.LeasePolicy[];
}

/**
 * 账号级策略编辑：开关、四种授权位、模式、上下限、定价策略、押金位置、
 * 条款、周期、时区、每轮上限、以及白名单（类型/单品/排除）。
 * 保存策略使用期望版本号（revision）防止覆盖并发修改。
 */
export default function LeasePolicyDialog({
  accountId,
  open,
  onClose,
  onSimulate,
  policies,
}: Props) {
  const save = useSaveLeasePolicy(accountId);
  const assets = useLeaseAssets(accountId, open);
  const { data: preview } = useLeasePreviewData(accountId);
  const labels = useMemo(() => {
    const names = new Map(Object.entries(assets.data ?? {}));
    for (const e of preview?.Entries ?? [])
      if (e.AssetID && e.ItemName && !names.has(e.AssetID)) names.set(e.AssetID, e.ItemName);
    return names;
  }, [assets.data, preview]);
  const [authEnableSublet, setAuthEnableSublet] = useState(false);
  const accountPolicy = policies.find((p) => p.scopeType === 'account' && p.scopeId === '') ?? null;
  const scopePolicies = useMemo(
    () => policies.filter((p) => p.scopeType !== 'account'),
    [policies],
  );

  const [enabled, setEnabled] = useState(false);
  const [mode, setMode] = useState('preview');
  const [confirmManaged, setConfirmManaged] = useState(false);
  const [authList, setAuthList] = useState(false);
  const [authRepriceNormal, setAuthRepriceNormal] = useState(false);
  const [authRepriceSublet, setAuthRepriceSublet] = useState(false);

  const { data: accounts = [] } = useAccounts();
  const [source, setSource] = useState(0);
  const { data: sourcePolicies } = useLeasePolicies(source);
  const [includeNames, setIncludeNames] = useState('');
  const [excludeNames, setExcludeNames] = useState('');
  const [maxCut, setMaxCut] = useState('15');
  const [minRatio, setMinRatio] = useState('10');
  const [minYuan, setMinYuan] = useState('');
  const [maxYuan, setMaxYuan] = useState('');
  const [pricingMode, setPricingMode] = useState('median5');
  const [coefficient, setCoefficient] = useState('100');
  const [longEnabled, setLongEnabled] = useState(true);
  const [longLeaseDays, setLongLeaseDays] = useState('60');
  const [deposit, setDeposit] = useState(() => depositDraft());
  const [overrides, setOverrides] = useState<(DepositDraft & { assetId: string })[]>([]);
  const [maxDays, setMaxDays] = useState('30');
  const [compensation, setCompensation] = useState('');
  const [cycleMinutes, setCycleMinutes] = useState('30');
  const [timezone, setTimezone] = useState('Asia/Shanghai');
  const [roundCap, setRoundCap] = useState('30');
  const [urgeIntervalMinutes, setUrgeIntervalMinutes] = useState('60');

  const [categoryKnife, setCategoryKnife] = useState(false);
  const [categoryGloves, setCategoryGloves] = useState(false);
  const [categoryAgent, setCategoryAgent] = useState(false);
  const [categoryRifle, setCategoryRifle] = useState(false);
  const [templatePricing, setTemplatePricing] = useState('');
  const [freeRentTemplates, setFreeRentTemplates] = useState('');
  const [itemScopes, setItemScopes] = useState('');
  const [excludeScopes, setExcludeScopes] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setEnabled(accountPolicy?.enabled ?? false);
    setAuthEnableSublet(accountPolicy?.authEnableSublet ?? false);
    setMode(accountPolicy?.mode || 'preview');
    setConfirmManaged(false);
    setAuthList(accountPolicy?.authListNormal ?? false);
    setAuthRepriceNormal(accountPolicy?.authRepriceNormal ?? false);
    setAuthRepriceSublet(accountPolicy?.authRepriceSublet ?? false);

    setSource(0);
    setIncludeNames(accountPolicy?.includeNames ?? '');
    setExcludeNames(accountPolicy?.excludeNames ?? '');
    setMaxCut(String((accountPolicy?.maxChangeBp || 1500) / 100));
    setMinRatio(String(accountPolicy?.minRentBp ?? 10));
    setMinYuan(fenToYuanText(accountPolicy?.minDailyRentFen));
    setMaxYuan(fenToYuanText(accountPolicy?.maxDailyRentFen));
    setPricingMode(accountPolicy?.pricingMode || 'median5');
    setCoefficient(String((accountPolicy?.coefficientBp ?? 10000) / 100));
    setLongEnabled(accountPolicy?.longEnabled ?? true);
    setLongLeaseDays(String(accountPolicy?.longLeaseDays || 60));
    setDeposit(
      depositDraft(
        accountPolicy?.depositMinBp,
        accountPolicy?.depositMaxBp,
        accountPolicy?.depositPositionBp ?? 5000,
      ),
    );
    setOverrides(
      (accountPolicy?.depositOverrides ?? []).map((o) => ({
        assetId: o.assetId,
        ...depositDraft(o.minBp, o.maxBp, o.positionBp),
      })),
    );
    setMaxDays(String(accountPolicy?.maxDays || 30));
    setCompensation(
      accountPolicy?.compensationType == null ? '' : String(accountPolicy.compensationType),
    );
    setCycleMinutes(String(accountPolicy?.cycleMinutes ?? 30));
    setTimezone(accountPolicy?.timezone || 'Asia/Shanghai');
    setRoundCap(String(accountPolicy?.roundCap ?? 30));
    setUrgeIntervalMinutes(String(accountPolicy?.urgeIntervalMinutes ?? 60));

    setCategoryKnife(
      scopePolicies.some((p) => p.scopeType === 'category' && p.scopeId === 'knife'),
    );
    setCategoryGloves(
      scopePolicies.some((p) => p.scopeType === 'category' && p.scopeId === 'gloves'),
    );
    setCategoryAgent(
      scopePolicies.some((p) => p.scopeType === 'category' && p.scopeId === 'agent'),
    );
    setCategoryRifle(
      scopePolicies.some((p) => p.scopeType === 'category' && p.scopeId === 'rifle'),
    );
    setItemScopes(
      scopePolicies
        .filter((p) => p.scopeType === 'item')
        .map((p) => p.scopeId)
        .join(' '),
    );
    setExcludeScopes(
      scopePolicies
        .filter((p) => p.scopeType === 'exclude')
        .map((p) => p.scopeId)
        .join(' '),
    );
    setTemplatePricing(
      scopePolicies
        .filter((p) => p.scopeType === 'template' && !isFreeRentRow(p))
        .map(
          (p) =>
            `${p.scopeId} ${p.pricingMode || 'median5'}${p.maxDailyRentFen ? ' ' + fenToYuanText(p.maxDailyRentFen) : ''}`,
        )
        .join('\n'),
    );
    setFreeRentTemplates(
      scopePolicies
        .filter((p) => p.scopeType === 'template' && isFreeRentRow(p))
        .map((p) => p.scopeId)
        .join('\n'),
    );
    setError('');
  }, [open, accountPolicy, scopePolicies]);

  const copyPolicy = () => {
    const p = sourcePolicies?.find((row) => row.scopeType === 'account');
    if (!p) {
      setError('来源账号没有可用的策略');
      return;
    }
    setError('');
    setMaxCut(String((p.maxChangeBp || 1500) / 100));
    setMinRatio(String(p.minRentBp));
    setMinYuan(fenToYuanText(p.minDailyRentFen));
    setMaxYuan(fenToYuanText(p.maxDailyRentFen));
    setCoefficient(String(p.coefficientBp / 100));
    setPricingMode(p.pricingMode || 'median5');
    setLongEnabled(p.longEnabled);
    setLongLeaseDays(String(p.longLeaseDays || 60));
    setDeposit(depositDraft(p.depositMinBp, p.depositMaxBp, p.depositPositionBp ?? 5000));
    setMaxDays(String(p.maxDays));
    setCycleMinutes(String(p.cycleMinutes));
    setRoundCap(String(p.roundCap));
    setUrgeIntervalMinutes(String(p.urgeIntervalMinutes ?? 60));
    setTimezone(p.timezone);
    setIncludeNames(p.includeNames);
    setExcludeNames(p.excludeNames);
    setCategoryKnife(
      !!sourcePolicies?.some((r) => r.scopeType === 'category' && r.scopeId === 'knife'),
    );
    setCategoryGloves(
      !!sourcePolicies?.some((r) => r.scopeType === 'category' && r.scopeId === 'gloves'),
    );
    setCategoryAgent(
      !!sourcePolicies?.some((r) => r.scopeType === 'category' && r.scopeId === 'agent'),
    );
    setCategoryRifle(
      !!sourcePolicies?.some((r) => r.scopeType === 'category' && r.scopeId === 'rifle'),
    );
  };

  const handleSave = () => {
    setError('');
    if (enabled && mode === 'managed' && !confirmManaged) {
      setError('请先确认真实托管会向悠悠提交已授权的出租和转租操作。');
      return;
    }
    if (
      enabled &&
      mode === 'managed' &&
      !authList &&
      !authRepriceNormal &&
      !authRepriceSublet &&
      !authEnableSublet
    ) {
      setError('请选择至少一项租赁自动操作。');
      return;
    }
    const minFen = minYuan.trim() ? yuanToFenText(minYuan) : 0;
    const maxFen = maxYuan.trim() ? yuanToFenText(maxYuan) : 0;
    if (minYuan.trim() && minFen == null) {
      setError('租金下限格式无效');
      return;
    }
    if (maxYuan.trim() && maxFen == null) {
      setError('租金上限格式无效');
      return;
    }
    const coefficientBp = yuanToFenText(coefficient);
    if (coefficientBp == null || coefficientBp <= 0 || coefficientBp > 100000) {
      setError('价格系数应大于 0%，且不超过 1000%');
      return;
    }
    if (!/^[1-9]\d?$/.test(maxCut) || Number(maxCut) > 50) {
      setError('单次降价上限应为 1 至 50 的整数百分比');
      return;
    }
    if (!/^\d+$/.test(minRatio) || Number(minRatio) > 10000) {
      setError('请输入 0 到 10000 的整数租售比');
      return;
    }
    if (authList && Number(minRatio) === 0 && !minFen) {
      setError('普通上架需要设置日租售比或固定底价');
      return;
    }
    const rule = parseDeposit(deposit);
    if (!rule) {
      setError(`请检查账号押金倍数（不低于 ${MIN_DEPOSIT_MULTIPLE}）`);
      return;
    }
    const depositOverrides: model.LeaseDepositOverride[] = [];
    for (const o of overrides) {
      const custom = parseDeposit(o);
      if (!custom) {
        setError('请检查资产 ' + o.assetId + ' 的押金规则');
        return;
      }
      depositOverrides.push({ assetId: o.assetId, ...custom });
    }
    const urgeIntervalNum = Number(urgeIntervalMinutes);
    if (!Number.isInteger(urgeIntervalNum) || urgeIntervalNum <= 30) {
      setError('自动催发货间隔必须为大于 30 的整数分钟');
      return;
    }
    const maxDaysNum = Number(maxDays);
    if (!Number.isInteger(maxDaysNum) || maxDaysNum <= 0) {
      setError('最长天数须为正整数');
      return;
    }
    const compNum = compensation.trim() === '' ? undefined : Number(compensation);
    if (compNum !== undefined && (!Number.isInteger(compNum) || compNum < 0)) {
      setError('赔付方式无效');
      return;
    }
    if (enabled && mode === 'managed' && authList && compNum === undefined) {
      setError('真实自动上架需要明确选择赔付方式。');
      return;
    }
    const longDaysNum = Number(longLeaseDays);
    if (longEnabled && (!Number.isInteger(longDaysNum) || longDaysNum < 22 || longDaysNum > 100)) {
      setError('长租报价天数须在 22–100 之间');
      return;
    }
    let parsedTemplates: model.LeasePolicy[] = [];
    try {
      parsedTemplates = parseTemplatePricing(templatePricing);
      for (const id of freeRentTemplates
        .split(/\r?\n/)
        .map((x) => x.trim())
        .filter(Boolean)) {
        parsedTemplates.push(freeRentTemplateRow(id));
      }
    } catch (e) {
      setError(String(e));
      return;
    }
    const base = accountPolicy ?? ({ ID: 0, revision: 0 } as model.LeasePolicy);
    save.mutate(
      {
        categories: [
          ...(categoryKnife ? ['knife'] : []),
          ...(categoryGloves ? ['gloves'] : []),
          ...(categoryAgent ? ['agent'] : []),
          ...(categoryRifle ? ['rifle'] : []),
        ],
        templates: parsedTemplates,
        items: itemScopes.split(/\s+/).filter(Boolean),
        excludes: excludeScopes.split(/\s+/).filter(Boolean),
        policy: {
          ...base,
          accountId,
          scopeType: 'account',
          scopeId: '',
          enabled,
          mode,
          authListNormal: authList,
          authRepriceNormal,
          authRepriceSublet,
          authEnableSublet,
          minDailyRentFen: minFen,
          maxDailyRentFen: maxFen,
          pricingMode,
          coefficientBp,
          longLeaseDays: Number(longLeaseDays),
          maxChangeBp: Number(maxCut) * 100,
          minRentBp: Number(minRatio),
          includeNames,
          excludeNames,
          longEnabled,
          depositMinBp: rule.minBp,
          depositMaxBp: rule.maxBp,
          depositPositionBp: rule.positionBp,
          depositOverrides,
          maxDays: maxDaysNum,
          compensationType: compNum,
          cycleMinutes: Number(cycleMinutes),
          timezone,
          roundCap: Number(roundCap),
          urgeIntervalMinutes: urgeIntervalNum,
        } as model.LeasePolicy,
      },
      {
        onSuccess: () => {
          onClose();
          if (enabled && mode === 'simulation') onSimulate();
        },
        onError: (e) => setError(String(e)),
      },
    );
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>租赁自动化策略</DialogTitle>
      <DialogContent>
        {error && (
          <Alert severity="error" sx={{ mb: 1 }}>
            {error}
          </Alert>
        )}
        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          复用其他账号的方案
        </Typography>
        <Box sx={{ display: 'flex', gap: 1, mb: 1 }}>
          <TextField
            select
            size="small"
            label="来源账号"
            value={source}
            onChange={(e) => setSource(Number(e.target.value))}
            sx={{ minWidth: 240 }}
          >
            <MenuItem value={0}>请选择账号</MenuItem>
            {accounts
              .filter((a) => a.ID !== accountId && a.platform === 'youpin')
              .map((a) => (
                <MenuItem value={a.ID} key={a.ID}>
                  {a.name}
                </MenuItem>
              ))}
          </TextField>
          <Button disabled={!source || !sourcePolicies} onClick={copyPolicy}>
            载入方案
          </Button>
        </Box>
        <FormHelperText>
          载入定价、默认押金、租期、调度、类型和名称规则。保留本账号的单件押金、开关、权限、赔付和
          ID 规则。保存后各自独立。
        </FormHelperText>
        <Typography variant="subtitle2" sx={{ my: 1 }}>
          基础开关
        </Typography>
        <FormControlLabel
          control={<Checkbox checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />}
          label="启用租赁策略"
        />
        <TextField
          select
          fullWidth
          size="small"
          label="运行模式"
          value={mode}
          onChange={(e) => {
            if (e.target.value === 'managed' && mode !== 'managed') setRoundCap('50');
            setMode(e.target.value);
            setConfirmManaged(false);
            if (e.target.value !== 'preview') setEnabled(true);
          }}
          sx={{ my: 1 }}
        >
          <MenuItem value="preview">只读预览</MenuItem>
          <MenuItem value="simulation">模拟运行（不提交）</MenuItem>
          <MenuItem value="managed">真实自动托管</MenuItem>
        </TextField>
        <FormHelperText sx={{ mb: 1 }}>
          {mode === 'simulation'
            ? enabled
              ? '保存后立即模拟，之后按周期读取真实库存、挂单、订单和所需行情。结果保存在操作历史。'
              : '策略已停用，保存后不会运行。'
            : mode === 'managed'
              ? '保存后按周期真实提交已授权的普通出租上架、普通与转租挂单调价、开启 0CD 转租请求；受保护规则阻止的操作会记录在操作历史。'
              : '只读预览，可手动查看建议。'}
        </FormHelperText>
        {enabled && mode === 'managed' && (
          <FormControlLabel
            control={
              <Checkbox
                checked={confirmManaged}
                onChange={(_, checked) => setConfirmManaged(checked)}
              />
            }
            label="我确认保存后会真实提交已授权的出租和转租操作"
          />
        )}
        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          自动化权限（默认全部关闭）
        </Typography>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 1 }}>
          <FormControlLabel
            control={
              <Checkbox checked={authList} onChange={(e) => setAuthList(e.target.checked)} />
            }
            label="普通出租自动上架"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={authRepriceNormal}
                onChange={(e) => setAuthRepriceNormal(e.target.checked)}
              />
            }
            label="普通出租自动调价"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={authRepriceSublet}
                onChange={(e) => setAuthRepriceSublet(e.target.checked)}
              />
            }
            label="转租挂单自动调价（含即将到期的 0CD 商品）"
          />
          <FormControlLabel
            control={
              <Checkbox checked={authEnableSublet} onChange={(_, v) => setAuthEnableSublet(v)} />
            }
            label="开启 0CD 转租（上架和调价时同步开启，已有合资格订单仍可单独开启）"
          />
        </Box>
        <Divider sx={{ my: 1 }} />

        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          定价
        </Typography>
        <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1, mb: 1 }}>
          <TextField
            select
            fullWidth
            size="small"
            label="定价策略"
            value={pricingMode}
            onChange={(e) => setPricingMode(e.target.value)}
          >
            <MenuItem value="median5">最低五档中位数 × 系数</MenuItem>
            <MenuItem value="lowest_minus_one">市场最低有效租金减 0.01 元</MenuItem>
          </TextField>
          {pricingMode === 'median5' && (
            <TextField
              fullWidth
              size="small"
              label="中位数系数（%）"
              helperText="100 表示原价，98 表示中位数的 98%"
              value={coefficient}
              onChange={(e) => setCoefficient(e.target.value)}
            />
          )}
          <TextField
            fullWidth
            size="small"
            label="日租售比下限（万分之）"
            value={minRatio}
            onChange={(e) => setMinRatio(e.target.value)}
            helperText="例如填 10，参考价 2000 元时，短租和长租均不低于 2 元/天。0 表示关闭。"
          />
          <TextField
            fullWidth
            size="small"
            label="单次降价上限（%）"
            value={maxCut}
            onChange={(e) => setMaxCut(e.target.value)}
            helperText="填 1–50 的整数，默认 15。每次按当前租金计算，冷却结束后可继续降价，无单日累计限制。"
          />
          <details open={!!(accountPolicy?.minDailyRentFen || accountPolicy?.maxDailyRentFen)}>
            <summary>固定金额限制（可选）</summary>
            <TextField
              sx={{ my: 1 }}
              fullWidth
              size="small"
              label="固定日租下限（元）"
              value={minYuan}
              onChange={(e) => setMinYuan(e.target.value)}
            />
            <TextField
              fullWidth
              size="small"
              label="固定日租上限（元）"
              value={maxYuan}
              onChange={(e) => setMaxYuan(e.target.value)}
              helperText="下限取固定底价与租售比底价的较高值。上限留空不限。"
            />{' '}
          </details>
          <FormControlLabel
            control={
              <Checkbox checked={longEnabled} onChange={(e) => setLongEnabled(e.target.checked)} />
            }
            label="启用长租报价"
          />
          {longEnabled && (
            <TextField
              fullWidth
              size="small"
              type="number"
              label="长租报价天数（平台有效范围 22–100）"
              value={longLeaseDays}
              onChange={(e) => setLongLeaseDays(e.target.value)}
              helperText="用于按租期筛选同类长租报价，默认 60 天"
            />
          )}
        </Box>
        <Divider sx={{ my: 1 }} />

        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          押金与条款
        </Typography>
        <LeaseDepositFields
          rule={deposit}
          setRule={setDeposit}
          overrides={overrides}
          setOverrides={setOverrides}
          labels={labels}
        />
        <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1, mb: 1 }}>
          <TextField
            fullWidth
            size="small"
            label="最长天数"
            value={maxDays}
            onChange={(e) => setMaxDays(e.target.value)}
          />
          <TextField
            fullWidth
            size="small"
            select
            label="赔付方式"
            value={compensation}
            onChange={(e) => setCompensation(e.target.value)}
            helperText="决定租客买断或不归还时的赔付方式。未确认可留空，自动上架会跳过。"
          >
            <MenuItem value="">未确认，暂不上架</MenuItem>
            <MenuItem value="7">押金赔付（全额赔押金，赔付服务费）</MenuItem>
            {compensation !== '' && compensation !== '7' && (
              <MenuItem value={compensation}>保持当前方案</MenuItem>
            )}
          </TextField>
        </Box>
        <Divider sx={{ my: 1 }} />

        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          调度
        </Typography>
        <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr 1fr', gap: 1, mb: 1 }}>
          <TextField
            fullWidth
            size="small"
            label="检查间隔（分钟，至少 5）"
            value={cycleMinutes}
            onChange={(e) => setCycleMinutes(e.target.value)}
          />
          <TextField
            fullWidth
            size="small"
            label="时区"
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
          />
          <TextField
            fullWidth
            size="small"
            label="每轮最多处理（件）"
            value={roundCap}
            onChange={(e) => setRoundCap(e.target.value)}
          />{' '}
          <TextField
            fullWidth
            size="small"
            label="催发货间隔（分钟，须大于 30）"
            value={urgeIntervalMinutes}
            onChange={(e) => setUrgeIntervalMinutes(e.target.value)}
          />
          <FormHelperText sx={{ gridColumn: '1/-1' }}>
            每 {cycleMinutes} 分钟检查一次，模拟或托管时每个账号最多处理 {roundCap}{' '}
            件，超出的下轮重新计算。托管模式下会自动催发货，距上次催发货超过{' '}
            {urgeIntervalMinutes || '—'} 分钟才会再次发送（默认 60，必须大于 30）。预览不限件数。
          </FormHelperText>
        </Box>
        <Divider sx={{ my: 1 }} />

        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          出租范围（类型或名称命中即可，排除优先）
        </Typography>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 1 }}>
          <FormControlLabel
            control={
              <Checkbox
                checked={categoryKnife}
                onChange={(e) => setCategoryKnife(e.target.checked)}
              />
            }
            label="匕首（全部刀具，含后续入库）"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={categoryGloves}
                onChange={(e) => setCategoryGloves(e.target.checked)}
              />
            }
            label="手套（自动包含后续入库的同类饰品）"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={categoryAgent}
                onChange={(e) => setCategoryAgent(e.target.checked)}
              />
            }
            label="探员（自动包含后续入库的探员）"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={categoryRifle}
                onChange={(e) => setCategoryRifle(e.target.checked)}
              />
            }
            label="步枪 AK/M4/AWP（自动包含后续入库的同类）"
          />
        </Box>
        <TextField
          fullWidth
          size="small"
          multiline
          minRows={2}
          label="按模板定价覆盖（每行：模板ID 策略 [上限元]）"
          value={templatePricing}
          onChange={(e) => setTemplatePricing(e.target.value)}
          helperText="策略 median5 或 lowest_minus_one，可带上限（元）。示例：54820 lowest_minus_one 0.71"
          sx={{ mb: 1 }}
        />
        <TextField
          fullWidth
          size="small"
          multiline
          minRows={2}
          label="免费租模板（每行一个模板 ID 或名称规则）"
          value={freeRentTemplates}
          onChange={(e) => setFreeRentTemplates(e.target.value)}
          helperText={`用户标记：模板 ID 或名称通配（如 M4A1消音版 | 渐变之色*）；强制贴地策略（市场最低减 0.01 元）并封顶 ¥${(FREE_RENT_CAP_FEN / 100).toFixed(2)}`}
          sx={{ mb: 1 }}
        />
        <TextField
          fullWidth
          size="small"
          multiline
          minRows={2}
          label="按名称纳入"
          value={includeNames}
          onChange={(e) => setIncludeNames(e.target.value)}
          helperText="每行一个规则。普通文字匹配包含该文字的名称，* 可匹配任意字符，例如 蝴蝶刀*虎牙*"
          sx={{ mb: 1 }}
        />
        <TextField
          fullWidth
          size="small"
          multiline
          minRows={2}
          label="按名称排除"
          value={excludeNames}
          onChange={(e) => setExcludeNames(e.target.value)}
          helperText="例如输入 二西莫夫，即使已勾选对应类型也不会上架或调价。"
          sx={{ mb: 1 }}
        />
        <details open={!!(itemScopes || excludeScopes)}>
          <summary>按名称或资产 ID 选择单品</summary>
          <FormHelperText>
            可在库存中展开同款，点击具体饰品查看 Asset
            ID。已挂出的饰品可先运行一次当前策略，再来选择。手动输入 ID 后按回车确认。
          </FormHelperText>
          {assets.isError && (
            <Alert severity="warning">本地库存读取失败，可从预览中选择或手动输入 ID。</Alert>
          )}
          {[
            {
              title: '单品纳入',
              value: itemScopes,
              change: setItemScopes,
              help: '历史挂单须在此明确选中托管',
            },
            {
              title: '单品排除',
              value: excludeScopes,
              change: setExcludeScopes,
              help: '也可输入模板 ID，排除优先',
            },
          ].map(({ title, value, change, help }) => (
            <Autocomplete
              key={title}
              multiple
              freeSolo
              filterSelectedOptions
              size="small"
              sx={{ mt: 1 }}
              options={Array.from(labels.keys())}
              loading={assets.isFetching}
              value={value.split(/\s+/).filter(Boolean)}
              onChange={(_, values) =>
                change(
                  [...new Set(values.flatMap((v) => v.split(/\s+/)).filter(Boolean))].join(' '),
                )
              }
              getOptionLabel={(id) => (labels.get(id) ? labels.get(id) + ' · ' + id : id)}
              renderInput={(params) => <TextField {...params} label={title} helperText={help} />}
            />
          ))}
        </details>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
          {scopePolicies.map((p) => (
            <Box key={`${p.scopeType}:${p.scopeId}`} sx={{ fontSize: 12, color: 'text.secondary' }}>
              {SCOPE_LABELS[p.scopeType] ?? p.scopeType}:{p.scopeId}
            </Box>
          ))}
        </Box>
        <Divider sx={{ my: 1 }} />
        <Alert severity={mode === 'managed' ? 'warning' : 'info'}>
          {mode === 'managed'
            ? '勾选开启 0CD 后，上架和调价会同时提交动态定价配置并回查开关；新上架默认系数 95，已有挂单沿用预检返回的当前系数。未勾选时转租调价可能关闭 0CD。暂不支持租售同挂调价。'
            : '预览与模拟不会向市场提交操作。0CD 转租按平台最低定价比例开启，开启后的实际价格请在悠悠核对。'}
        </Alert>
        <FormHelperText>
          普通同步（SyncAccount）保持只读，不会触发任何租赁市场写操作。
        </FormHelperText>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>取消</Button>
        <Button variant="contained" onClick={handleSave} disabled={save.isPending}>
          {mode === 'simulation' && enabled
            ? '保存并模拟'
            : mode === 'managed' && enabled
              ? '保存并开启真实托管'
              : '保存策略'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
