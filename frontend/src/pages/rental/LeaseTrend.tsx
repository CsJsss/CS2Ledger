import Accordion from '@mui/material/Accordion';
import AccordionDetails from '@mui/material/AccordionDetails';
import AccordionSummary from '@mui/material/AccordionSummary';
import Box from '@mui/material/Box';
import Paper from '@mui/material/Paper';
import Typography from '@mui/material/Typography';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import ReactEChartsCore from 'echarts-for-react/lib/core';
import * as echarts from 'echarts/core';
import { LineChart } from 'echarts/charts';
import { DataZoomComponent, GridComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import { useLeaseTrend } from '../../hooks/useLease';
import ErrorBanner from '../../components/ErrorBanner';
import { formatCNY } from '../../lib/format';
import { DEFAULT_LEASE_SERVICE_FEE_PCT, DEFAULT_LEASE_SUBLET_RATE_PCT } from '../../lib/constants';
import { useUIStore } from '../../store/uiStore';
import LeaseActiveAnalysis from './LeaseActiveAnalysis';
import LeaseRateInputs from './LeaseRateInputs';
import { estimateAnnualizedPct, formatAnnualizedPct, formatPermille } from './trend';

echarts.use([LineChart, GridComponent, TooltipComponent, DataZoomComponent, CanvasRenderer]);

function formatSampleTime(ms: number): string {
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export default function LeaseTrend({ accountId }: { accountId: number }) {
  return (
    <Box>
      <LeaseRateInputs />
      <Accordion defaultExpanded disableGutters sx={{ mb: 1 }}>
        <AccordionSummary
          id="lease-trend-header"
          aria-controls="lease-trend-content"
          expandIcon={<ExpandMoreIcon />}
        >
          <Typography component="span" variant="subtitle2" fontWeight="bold">
            已租出趋势（按小时）
          </Typography>
        </AccordionSummary>
        <AccordionDetails id="lease-trend-content">
          <LeaseTrendContent accountId={accountId} />
        </AccordionDetails>
      </Accordion>
      <LeaseActiveAnalysis accountId={accountId} />
    </Box>
  );
}

function LeaseTrendContent({ accountId }: { accountId: number }) {
  const { data, error, isLoading } = useLeaseTrend(accountId);
  const serviceFeePct = useUIStore((s) => s.leaseServiceFeePct ?? DEFAULT_LEASE_SERVICE_FEE_PCT);
  const subletRatePct = useUIStore((s) => s.leaseSubletRatePct ?? DEFAULT_LEASE_SUBLET_RATE_PCT);
  if (error) return <ErrorBanner message={String(error)} />;
  const last = data?.at(-1);
  if (!data || !last)
    return (
      <Typography>
        {isLoading
          ? '加载中…'
          : '暂无记录。运行租赁预览、模拟或托管后，系统会按小时保存已租出数据。'}
      </Typography>
    );

  const metrics = [
    {
      label: '日租金（元）',
      color: '#16876f',
      count: last.RentCount,
      values: data.map((p) => (p.RentCount || !p.Orders ? p.RentFen / 100 : null)),
      format: (v: number) => formatCNY(Math.round(v * 100)),
    },
    {
      label: '参考价值（元）',
      color: '#4385d1',
      count: last.ValueCount,
      values: data.map((p) => (p.ValueCount || !p.Orders ? p.ValueFen / 100 : null)),
      format: (v: number) => formatCNY(Math.round(v * 100)),
    },
    {
      label: '日租售比（‰）',
      color: '#b57622',
      count: last.MatchedCount,
      values: data.map((p) => p.Permille ?? null),
      format: formatPermille,
    },
    {
      label: '估算年化（%）',
      color: '#7c5cbf',
      count: last.MatchedCount,
      values: data.map((p) => estimateAnnualizedPct(p.Permille, serviceFeePct, subletRatePct)),
      format: formatAnnualizedPct,
    },
  ];
  return (
    <>
      <Typography variant="body2" sx={{ mb: 2 }}>
        {new Date(last.CollectedAt).toLocaleString('zh-CN')} · 已租出 {last.Orders} 件 ·
        每小时保留最近一次完整订单快照，展示最近 720
        个采样点，可拖动滑块或滚轮缩放查看历史数据。各项仅统计有数据的订单，日租售比按同一批订单的日租金合计
        ÷ 参考价值合计 × 1000 计算；优先使用悠悠整批汇总。逐单统计缺少参考价时，优先匹配最近 24
        小时的悠悠参考价，其次使用 CSQAQ 自动更新的悠悠售价。
      </Typography>
      <Box
        sx={{
          display: 'grid',
          gap: 2,
          gridTemplateColumns: {
            xs: '1fr',
            sm: 'repeat(2, minmax(0, 1fr))',
            lg: 'repeat(4, minmax(0, 1fr))',
          },
        }}
      >
        {metrics.map(({ label, color, count, values, format }) => {
          const current = values.at(-1);
          return (
            <Paper key={label} variant="outlined" sx={{ p: 2, minWidth: 0 }}>
              <Typography color="text.secondary">
                {label} · {count}/{last.Orders} 件
              </Typography>
              <Typography variant="h5">{current == null ? '—' : format(current)}</Typography>
              {values.every((v) => v == null) ? (
                <Typography sx={{ mt: 3 }}>暂无可用数据</Typography>
              ) : (
                <ReactEChartsCore
                  echarts={echarts}
                  style={{ height: 270 }}
                  option={{
                    grid: { left: 8, right: 20, top: 20, bottom: 48, containLabel: true },
                    tooltip: {
                      trigger: 'axis',
                      valueFormatter: (v: number | null) => (v == null ? '—' : format(v)),
                    },
                    xAxis: {
                      type: 'category',
                      data: data.map((p) => formatSampleTime(p.CollectedAt)),
                      boundaryGap: false,
                      axisLabel: { hideOverlap: true },
                    },
                    yAxis: { type: 'value', scale: true },
                    dataZoom: [
                      {
                        type: 'slider',
                        height: 18,
                        bottom: 4,
                        borderColor: 'transparent',
                        backgroundColor: 'rgba(128,128,128,0.12)',
                        fillerColor: 'rgba(21,101,192,0.12)',
                        handleStyle: { color, borderColor: color },
                        textStyle: { fontSize: 10, color: '#999' },
                      },
                      { type: 'inside' },
                    ],
                    series: [
                      {
                        type: 'line',
                        name: label,
                        color,
                        showSymbol: data.length < 32,
                        data: values,
                      },
                    ],
                  }}
                />
              )}
            </Paper>
          );
        })}
      </Box>
    </>
  );
}
