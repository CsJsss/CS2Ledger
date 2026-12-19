import { useState, useEffect } from 'react';
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Button,
  TextField,
  Box,
  Typography,
  Chip,
  Stack,
  Divider,
  InputAdornment,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import type { AnalyticsConfig } from '../../hooks/useRankingConfig';

const PLATFORM_LABELS: Record<string, string> = {
  buff: 'BUFF',
  yyyp: '悠悠有品',
  c5: 'C5GAME',
  igxe: 'IGXE',
  eco: 'ECO Steam',
};

interface Props {
  open: boolean;
  config: AnalyticsConfig | undefined;
  onClose: () => void;
  onSave: (cfg: AnalyticsConfig) => void;
}

export default function ArbitrageSettingsDialog({ open, config, onClose, onSave }: Props) {
  const [regexList, setRegexList] = useState<string[]>([]);
  const [newRegex, setNewRegex] = useState('');
  const [fees, setFees] = useState<Record<string, number>>({});

  useEffect(() => {
    if (config) {
      setRegexList(config.nameRegexList ?? []);
      setFees({ ...config.platformFees });
    }
  }, [config, open]);

  const handleSave = () => {
    if (!config) return;
    onSave({ ...config, nameRegexList: regexList, platformFees: fees });
    onClose();
  };

  const addRegex = () => {
    const trimmed = newRegex.trim();
    if (trimmed && !regexList.includes(trimmed)) {
      setRegexList([...regexList, trimmed]);
    }
    setNewRegex('');
  };

  const removeRegex = (idx: number) => {
    setRegexList(regexList.filter((_, i) => i !== idx));
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle sx={{ fontWeight: 600 }}>套利排行设置</DialogTitle>
      <DialogContent dividers>
        <Typography variant="subtitle2" sx={{ mb: 1 }}>
          饰品名称匹配
        </Typography>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1.5 }}>
          支持通配符 *，例如 *AK-47* 匹配所有 AK-47 皮肤。仅匹配的商品会被获取行情数据。
        </Typography>
        <Box sx={{ display: 'flex', gap: 1, mb: 1 }}>
          <TextField
            size="small"
            fullWidth
            placeholder="例: *爪子刀*"
            value={newRegex}
            onChange={(e) => setNewRegex(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') addRegex();
            }}
          />
          <Button
            variant="outlined"
            startIcon={<AddIcon />}
            onClick={addRegex}
            sx={{ flexShrink: 0 }}
          >
            添加
          </Button>
        </Box>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5, mb: 3 }}>
          {regexList.map((r, i) => (
            <Chip key={i} label={r} size="small" onDelete={() => removeRegex(i)} />
          ))}
          {regexList.length === 0 && (
            <Typography variant="caption" color="text.disabled">
              暂未添加任何匹配规则
            </Typography>
          )}
        </Box>

        <Divider sx={{ my: 2 }} />

        <Typography variant="subtitle2" sx={{ mb: 1.5 }}>
          平台卖出手续费率 (%)
        </Typography>
        <Stack spacing={1.5}>
          {Object.entries(PLATFORM_LABELS).map(([key, label]) => (
            <TextField
              key={key}
              size="small"
              label={label}
              type="number"
              value={(fees[key] ?? 0.01) * 100}
              onChange={(e) => setFees({ ...fees, [key]: Number(e.target.value) / 100 })}
              InputProps={{ endAdornment: <InputAdornment position="end">%</InputAdornment> }}
              inputProps={{ step: 0.1, min: 0, max: 100 }}
            />
          ))}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>取消</Button>
        <Button variant="contained" onClick={handleSave}>
          保存
        </Button>
      </DialogActions>
    </Dialog>
  );
}
