import { useState, useCallback } from 'react';
import {
  Box,
  Typography,
  Tabs,
  Tab,
  Button,
  Stack,
  CircularProgress,
  Alert,
  Snackbar,
} from '@mui/material';
import RefreshIcon from '@mui/icons-material/Refresh';
import SettingsIcon from '@mui/icons-material/Settings';
import ArbitrageFilterBar from './ranking/ArbitrageFilterBar';
import RankingTable from './ranking/RankingTable';
import ArbitrageSettingsDialog from './ranking/ArbitrageSettingsDialog';
import PriceHistoryDrawer from './ranking/PriceHistoryDrawer';
import { useArbitrage, type GoodsPriceFilter } from '../hooks/useArbitrage';
import { useRankingConfig } from '../hooks/useRankingConfig';
import { RefreshPrices, ToggleStar } from '../lib/wails';
import { EventsOn } from '../../wailsjs/runtime/runtime';

export default function RankingPage() {
  const [tab, setTab] = useState(0);
  const [showSettings, setShowSettings] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [progress, setProgress] = useState<{ current: number; total: number } | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [historyOpen, setHistoryOpen] = useState(false);
  const [historyGoodId, setHistoryGoodId] = useState<number | null>(null);
  const [historyVariantKey, setHistoryVariantKey] = useState('');
  const [historyName, setHistoryName] = useState('');

  const { config, saveConfig } = useRankingConfig();

  const [filter, setFilter] = useState<GoodsPriceFilter>({
    sortBy: 'spread_rate',
    sortDir: 'desc',
    page: 1,
    pageSize: 50,
  });

  const { data, isLoading, isError, error } = useArbitrage(filter);

  const handleRefresh = useCallback(async () => {
    setRefreshing(true);
    setProgress(null);
    const unsub = EventsOn('price-refresh-progress', (current: number, total: number) => {
      setProgress({ current, total });
    });
    try {
      await RefreshPrices();
    } catch (err) {
      setErrorMsg(String(err));
    } finally {
      unsub();
      setRefreshing(false);
      setProgress(null);
    }
  }, []);

  const handleToggleStar = useCallback(async (goodId: number, variantKey: string) => {
    try {
      await ToggleStar(goodId, variantKey);
      setFilter((f) => ({ ...f }));
    } catch (err) {
      setErrorMsg(String(err));
    }
  }, []);

  const handleShowHistory = useCallback((goodId: number, variantKey: string, name: string) => {
    setHistoryGoodId(goodId);
    setHistoryVariantKey(variantKey);
    setHistoryName(name);
    setHistoryOpen(true);
  }, []);

  const summaryText = data
    ? `共 ${data.Total.toLocaleString()} 条  |  当前第 ${filter.page} 页`
    : '加载中...';

  return (
    <Box>
      <Typography variant="h5" fontWeight={700} sx={{ mb: 1 }}>
        排行榜
      </Typography>

      <Tabs value={tab} onChange={(_, v: number) => setTab(v)} sx={{ mb: 2 }}>
        <Tab label="套利排行" />
        <Tab label="租赁收益" disabled />
        <Tab label="价格涨跌" disabled />
      </Tabs>

      <Stack direction="row" spacing={1} sx={{ mb: 2 }} alignItems="center">
        <Button
          variant="contained"
          startIcon={refreshing ? <CircularProgress size={16} color="inherit" /> : <RefreshIcon />}
          onClick={() => void handleRefresh()}
          disabled={refreshing}
        >
          {refreshing
            ? progress
              ? `刷新中 ${progress.current}/${progress.total}`
              : '刷新中...'
            : '刷新行情'}
        </Button>
        <Button
          variant="outlined"
          startIcon={<SettingsIcon />}
          onClick={() => setShowSettings(true)}
        >
          设置
        </Button>
        <Typography variant="body2" color="text.secondary" sx={{ ml: 2 }}>
          {summaryText}
        </Typography>
      </Stack>

      {tab === 0 && (
        <ArbitrageFilterBar filter={filter} onChange={(f) => setFilter({ ...f, page: 1 })} />
      )}

      {isError && (
        <Alert severity="error" sx={{ mb: 2 }}>
          {String(error)}
        </Alert>
      )}

      {tab === 0 && (
        <RankingTable
          items={data?.Items ?? []}
          total={data?.Total ?? 0}
          page={filter.page}
          pageSize={filter.pageSize}
          onPageChange={(page) => setFilter({ ...filter, page })}
          onPageSizeChange={(pageSize) => setFilter({ ...filter, page: 1, pageSize })}
          onToggleStar={(id, key) => void handleToggleStar(id, key)}
          onShowHistory={handleShowHistory}
          isLoading={isLoading}
        />
      )}

      {tab !== 0 && (
        <Typography color="text.secondary" sx={{ py: 8, textAlign: 'center' }}>
          即将推出
        </Typography>
      )}

      <ArbitrageSettingsDialog
        open={showSettings}
        config={config}
        onClose={() => setShowSettings(false)}
        onSave={(cfg) => saveConfig(cfg)}
      />
      <PriceHistoryDrawer
        goodId={historyGoodId}
        variantKey={historyVariantKey}
        name={historyName}
        open={historyOpen}
        onClose={() => setHistoryOpen(false)}
      />
      <Snackbar
        open={!!errorMsg}
        message={errorMsg}
        autoHideDuration={6000}
        onClose={() => setErrorMsg(null)}
      />
    </Box>
  );
}
