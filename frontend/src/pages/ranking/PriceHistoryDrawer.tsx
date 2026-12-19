import { Drawer, Box, Typography, IconButton, Divider } from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import ReactEChartsCore from 'echarts-for-react/lib/core';
import * as echarts from 'echarts/core';
import { LineChart } from 'echarts/charts';
import { GridComponent, TooltipComponent, DataZoomComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import { usePriceHistory } from '../../hooks/usePriceHistory';
import { Table, TableBody, TableCell, TableContainer, TableHead, TableRow } from '@mui/material';

echarts.use([LineChart, GridComponent, TooltipComponent, DataZoomComponent, CanvasRenderer]);

function formatPrice(v: number): string {
  return '¥' + v.toLocaleString(undefined, { minimumFractionDigits: 2 });
}

function formatPercent(v: number): string {
  return (v * 100).toFixed(2) + '%';
}

interface Props {
  goodId: number | null;
  variantKey: string;
  name: string;
  open: boolean;
  onClose: () => void;
}

export default function PriceHistoryDrawer({ goodId, variantKey, name, open, onClose }: Props) {
  const { data: history = [], isLoading } = usePriceHistory(goodId, variantKey);

  const chartOption = {
    tooltip: { trigger: 'axis' as const },
    grid: { left: 80, right: 20, top: 20, bottom: 40 },
    xAxis: {
      type: 'category' as const,
      data: history.map((h) => h.recordedAt).reverse(),
    },
    yAxis: {
      type: 'value' as const,
      axisLabel: { formatter: (v: number) => '¥' + v.toFixed(0) },
    },
    dataZoom: [{ type: 'inside' as const }],
    series: [
      {
        name: '价差',
        type: 'line',
        data: history.map((h) => h.maxSpread).reverse(),
        smooth: true,
        lineStyle: { color: '#f97316' },
        itemStyle: { color: '#f97316' },
      },
    ],
  };

  return (
    <Drawer anchor="right" open={open} onClose={onClose}>
      <Box sx={{ width: 520, p: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
          <Typography variant="h6" noWrap sx={{ maxWidth: 400 }}>
            {name}
          </Typography>
          <IconButton onClick={onClose} size="small">
            <CloseIcon />
          </IconButton>
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 2 }}>
          价差历史（仅关注商品记录）
        </Typography>
        <Divider sx={{ mb: 2 }} />

        {history.length === 0 ? (
          <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
            {isLoading ? '加载中...' : '暂无历史数据'}
          </Typography>
        ) : (
          <>
            <Box sx={{ mb: 2 }}>
              <ReactEChartsCore
                echarts={echarts}
                option={chartOption}
                style={{ height: 200 }}
                notMerge
              />
            </Box>
            <TableContainer>
              <Table size="small">
                <TableHead>
                  <TableRow>
                    <TableCell>时间</TableCell>
                    <TableCell>买入平台</TableCell>
                    <TableCell align="right">买入价</TableCell>
                    <TableCell>卖出平台</TableCell>
                    <TableCell align="right">卖出价</TableCell>
                    <TableCell align="right">价差</TableCell>
                    <TableCell align="right">价差率</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {history.map((h, i) => (
                    <TableRow key={i}>
                      <TableCell>{h.recordedAt}</TableCell>
                      <TableCell>{h.bestBuyPlatform}</TableCell>
                      <TableCell align="right">{formatPrice(h.bestBuyPrice)}</TableCell>
                      <TableCell>{h.bestSellPlatform}</TableCell>
                      <TableCell align="right">{formatPrice(h.bestSellPrice)}</TableCell>
                      <TableCell align="right">{formatPrice(h.maxSpread)}</TableCell>
                      <TableCell align="right">{formatPercent(h.maxSpreadRate)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableContainer>
          </>
        )}
      </Box>
    </Drawer>
  );
}
