import { Autocomplete, Box, Button, FormHelperText, TextField, Typography } from '@mui/material';
import { MIN_DEPOSIT_BP, parseDeposit, type DepositDraft } from '../lib/leaseDeposit';

type Override = DepositDraft & { assetId: string };
const MIN_MULTIPLE = MIN_DEPOSIT_BP / 10000;

function RuleFields({ rule, change }: { rule: DepositDraft; change: (r: DepositDraft) => void }) {
  const parsed = parseDeposit(rule);
  return (
    <>
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3,1fr)', gap: 1 }}>
        <TextField
          size="small"
          label="押金倍数（参考售价 ×）"
          value={rule.multiple}
          onChange={(e) => change({ ...rule, multiple: e.target.value })}
          inputProps={{ inputMode: 'decimal' }}
        />
      </Box>
      <FormHelperText error={!parsed}>
        {parsed
          ? `押金 = 参考售价 × ${Number(parsed.minBp / 10000)}，四舍五入到分。`
          : `倍数不能低于 ${MIN_MULTIPLE}，最多四位小数。`}
      </FormHelperText>
    </>
  );
}

export default function LeaseDepositFields({
  rule,
  setRule,
  overrides,
  setOverrides,
  labels,
}: {
  rule: DepositDraft;
  setRule: (r: DepositDraft) => void;
  overrides: Override[];
  setOverrides: (r: Override[]) => void;
  labels: Map<string, string>;
}) {
  const label = (id: string) => (labels.get(id) ? labels.get(id) + ' · ' + id : id);
  const selected = new Set(overrides.map((o) => o.assetId));
  return (
    <Box sx={{ mb: 2 }}>
      <Typography variant="body2" sx={{ mb: 1.5 }}>
        普通上架按悠悠库存参考售价计算押金：押金 = 参考售价 × 倍数（至少 {MIN_MULTIPLE}）。
        已有挂单保留原押金。
      </Typography>
      <RuleFields rule={rule} change={setRule} />
      <Autocomplete
        size="small"
        sx={{ mt: 2 }}
        value={null}
        blurOnSelect
        options={Array.from(labels.keys()).filter((id) => !selected.has(id))}
        getOptionLabel={label}
        noOptionsText="暂无可选饰品，请先同步库存或运行租赁策略"
        onChange={(_, assetId) => {
          if (assetId) setOverrides([...overrides, { ...rule, assetId }]);
        }}
        renderInput={(params) => (
          <TextField {...params} label="添加单件押金规则" placeholder="按饰品名称或资产 ID 搜索" />
        )}
      />
      <FormHelperText>
        单件规则仅对本账号的指定资产生效，不改变出租范围。移除后恢复账号默认规则。
      </FormHelperText>
      {overrides.map(({ assetId, ...r }) => (
        <Box
          key={assetId}
          sx={{ mt: 1, p: 1.5, border: 1, borderColor: 'divider', borderRadius: 1 }}
        >
          <Box
            sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}
          >
            <Typography variant="body2">{label(assetId)}</Typography>
            <Button
              size="small"
              onClick={() => setOverrides(overrides.filter((o) => o.assetId !== assetId))}
            >
              恢复默认
            </Button>
          </Box>
          <RuleFields
            rule={r}
            change={(next) =>
              setOverrides(overrides.map((o) => (o.assetId === assetId ? { ...next, assetId } : o)))
            }
          />
        </Box>
      ))}
    </Box>
  );
}
