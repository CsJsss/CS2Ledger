import Box from '@mui/material/Box';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import { DEFAULT_LEASE_SERVICE_FEE_PCT, DEFAULT_LEASE_SUBLET_RATE_PCT } from '../../lib/constants';
import { useUIStore } from '../../store/uiStore';
import { clampPercent } from './trend';

export default function LeaseRateInputs() {
  const serviceFeePct = useUIStore((s) => s.leaseServiceFeePct ?? DEFAULT_LEASE_SERVICE_FEE_PCT);
  const subletRatePct = useUIStore((s) => s.leaseSubletRatePct ?? DEFAULT_LEASE_SUBLET_RATE_PCT);
  const setServiceFeePct = useUIStore((s) => s.setLeaseServiceFeePct);
  const setSubletRatePct = useUIStore((s) => s.setLeaseSubletRatePct);

  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center', mb: 2 }}>
      <TextField
        size="small"
        type="number"
        label="租赁服务费（%）"
        value={serviceFeePct}
        onChange={(e) => setServiceFeePct(clampPercent(Number(e.target.value)))}
        inputProps={{ min: 0, max: 100, step: 0.1 }}
        sx={{ width: 160 }}
      />
      <TextField
        size="small"
        type="number"
        label="转租率（%）"
        value={subletRatePct}
        onChange={(e) => setSubletRatePct(clampPercent(Number(e.target.value)))}
        inputProps={{ min: 0, max: 100, step: 1 }}
        sx={{ width: 150 }}
      />
      <Typography variant="caption" color="text.secondary">
        估算年化 = 日租售比 ÷ 1000 × 365 × (1 - 租赁服务费) × 转租率（简单年化，未计复利）
      </Typography>
    </Box>
  );
}
