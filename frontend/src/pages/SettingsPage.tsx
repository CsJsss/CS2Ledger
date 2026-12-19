import { useState, useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import Typography from '@mui/material/Typography';
import Box from '@mui/material/Box';
import FormControl from '@mui/material/FormControl';
import InputLabel from '@mui/material/InputLabel';
import Select from '@mui/material/Select';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Button from '@mui/material/Button';
import Alert from '@mui/material/Alert';
import { GetSettings, UpdateSettings } from '../lib/wails';
import { priceSourceLabel } from '../lib/constants';

const DEFAULT_PRICE_SOURCE = 'buff';

export default function SettingsPage() {
  const queryClient = useQueryClient();
  const [priceSource, setPriceSource] = useState(DEFAULT_PRICE_SOURCE);
  const [cacheTTL, setCacheTTL] = useState(30);
  const [intervalMin, setIntervalMin] = useState('30');
  const minutes = Number(intervalMin);
  const invalidInterval = !Number.isInteger(minutes) || minutes < 1 || minutes > 1440;
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    GetSettings()
      .then((s) => {
        if (s) {
          setPriceSource(s.priceSource);
          setCacheTTL(s.priceCacheTtl);
          setIntervalMin(String(s.autoSyncIntervalMin));
        }
      })
      .catch(() => {});
  }, []);

  const handleSave = async () => {
    try {
      await UpdateSettings({ priceSource, priceCacheTtl: cacheTTL, autoSyncIntervalMin: minutes });
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] });
      void queryClient.invalidateQueries({ queryKey: ['inventory'] });
      setSaved(true);
      setError(null);
      setTimeout(() => setSaved(false), 2000);
    } catch (e) {
      setError(String(e));
    }
  };

  return (
    <Box>
      <Typography variant="h4" gutterBottom>
        设置
      </Typography>

      <Typography variant="h6" sx={{ mt: 3, mb: 2 }}>
        行情数据
      </Typography>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 400 }}>
        <FormControl size="small" fullWidth>
          <InputLabel>默认价格来源</InputLabel>
          <Select
            value={priceSource}
            label="默认价格来源"
            onChange={(e) => setPriceSource(e.target.value)}
          >
            {Object.entries(priceSourceLabel).map(([k, v]) => (
              <MenuItem key={k} value={k}>
                {v}
              </MenuItem>
            ))}
          </Select>
        </FormControl>

        <TextField
          label="缓存时间（分钟）"
          type="number"
          value={cacheTTL}
          onChange={(e) => setCacheTTL(Number(e.target.value))}
          inputProps={{ min: 5, max: 1440 }}
          size="small"
          fullWidth
          helperText="范围 5-1440 分钟（最长 24 小时）"
        />

        <Typography variant="h6" sx={{ mt: 1 }}>
          账户同步
        </Typography>
        <TextField
          label="自动同步间隔（分钟）"
          type="number"
          value={intervalMin}
          onChange={(e) => setIntervalMin(e.target.value)}
          inputProps={{ min: 1, max: 1440, step: 1 }}
          size="small"
          fullWidth
          error={invalidInterval}
          helperText={
            invalidInterval
              ? '请输入 1 至 1440 之间的整数'
              : '应用运行时生效，适用于账户管理中已开启自动同步的账户。'
          }
        />

        <Button
          disabled={invalidInterval}
          variant="contained"
          onClick={() => {
            void handleSave();
          }}
          sx={{ alignSelf: 'flex-start' }}
        >
          保存
        </Button>

        {saved && <Alert severity="success">设置已保存</Alert>}
        {error && <Alert severity="error">{error}</Alert>}
      </Box>
    </Box>
  );
}
