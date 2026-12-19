import {
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TablePagination,
  Avatar,
  IconButton,
  Typography,
  Box,
  Skeleton,
} from '@mui/material';
import StarIcon from '@mui/icons-material/Star';
import StarBorderIcon from '@mui/icons-material/StarBorder';
import TimelineIcon from '@mui/icons-material/Timeline';
import type { GoodsPriceItem } from '../../hooks/useArbitrage';

const PLATFORM_COLORS: Record<string, string> = {
  buff: '#f97316',
  yyyp: '#06b6d4',
  c5: '#8b5cf6',
  igxe: '#22c55e',
  eco: '#ef4444',
};

function formatPrice(v: number): string {
  if (v <= 0) return '-';
  return '¥' + v.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function formatPercent(v: number): string {
  if (v === 0) return '-';
  return (v * 100).toFixed(2) + '%';
}

function plColor(v: number): string {
  if (v > 0) return '#16a34a';
  if (v < 0) return '#dc2626';
  return '#6b7280';
}

interface Props {
  items: GoodsPriceItem[];
  total: number;
  page: number;
  pageSize: number;
  onPageChange: (page: number) => void;
  onPageSizeChange: (size: number) => void;
  onToggleStar: (goodId: number, variantKey: string) => void;
  onShowHistory: (goodId: number, variantKey: string, name: string) => void;
  isLoading: boolean;
}

export default function RankingTable({
  items,
  total,
  page,
  pageSize,
  onPageChange,
  onPageSizeChange,
  onToggleStar,
  onShowHistory,
  isLoading,
}: Props) {
  if (isLoading) {
    return (
      <Box>
        {Array.from({ length: 5 }).map((_, i) => (
          <Skeleton key={i} variant="rectangular" height={56} sx={{ mb: 1, borderRadius: 1 }} />
        ))}
      </Box>
    );
  }

  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell sx={{ width: 40 }} />
              <TableCell sx={{ width: 40 }} />
              <TableCell sx={{ width: 48 }} />
              <TableCell>饰品名称</TableCell>
              <TableCell>类型</TableCell>
              <TableCell>磨损</TableCell>
              <TableCell>买入平台</TableCell>
              <TableCell align="right">买入价</TableCell>
              <TableCell>卖出平台</TableCell>
              <TableCell align="right">卖出价</TableCell>
              <TableCell align="right">价差</TableCell>
              <TableCell align="right">价差率</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {items.length === 0 && (
              <TableRow>
                <TableCell colSpan={12} align="center" sx={{ py: 4 }}>
                  <Typography color="text.secondary">暂无数据，请先刷新行情</Typography>
                </TableCell>
              </TableRow>
            )}
            {items.map((item) => (
              <TableRow key={`${item.goodId}-${item.variantKey}`} hover>
                <TableCell>
                  <IconButton
                    size="small"
                    onClick={() => onToggleStar(item.goodId, item.variantKey)}
                  >
                    {item.isStarred ? (
                      <StarIcon color="warning" fontSize="small" />
                    ) : (
                      <StarBorderIcon fontSize="small" />
                    )}
                  </IconButton>
                </TableCell>
                <TableCell>
                  {item.isStarred && (
                    <IconButton
                      size="small"
                      onClick={() => onShowHistory(item.goodId, item.variantKey, item.name)}
                    >
                      <TimelineIcon fontSize="small" />
                    </IconButton>
                  )}
                </TableCell>
                <TableCell>
                  <Avatar src={item.img} variant="rounded" sx={{ width: 36, height: 36 }} />
                </TableCell>
                <TableCell>
                  <Typography variant="body2" fontWeight={500} noWrap sx={{ maxWidth: 280 }}>
                    {item.name}
                  </Typography>
                  {item.variantLabel && (
                    <Typography variant="caption" color="text.secondary">
                      {item.variantLabel}
                    </Typography>
                  )}
                </TableCell>
                <TableCell>{item.typeLocalizedName || '-'}</TableCell>
                <TableCell>{item.exteriorLocalizedName || '-'}</TableCell>
                <TableCell>
                  <Typography
                    variant="body2"
                    color={PLATFORM_COLORS[item.bestBuyPlatform] || undefined}
                  >
                    {item.bestBuyPlatform?.toUpperCase() || '-'}
                  </Typography>
                </TableCell>
                <TableCell align="right">{formatPrice(item.bestBuyPrice)}</TableCell>
                <TableCell>
                  <Typography
                    variant="body2"
                    color={PLATFORM_COLORS[item.bestSellPlatform] || undefined}
                  >
                    {item.bestSellPlatform?.toUpperCase() || '-'}
                  </Typography>
                </TableCell>
                <TableCell align="right">{formatPrice(item.bestSellPrice)}</TableCell>
                <TableCell align="right">
                  <Typography variant="body2" fontWeight={600} color={plColor(item.maxSpread)}>
                    {formatPrice(item.maxSpread)}
                  </Typography>
                </TableCell>
                <TableCell align="right">
                  <Typography variant="body2" fontWeight={600} color={plColor(item.maxSpreadRate)}>
                    {formatPercent(item.maxSpreadRate)}
                  </Typography>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        component="div"
        count={total}
        page={page - 1}
        rowsPerPage={pageSize}
        onPageChange={(_, p) => onPageChange(p + 1)}
        onRowsPerPageChange={(e) => onPageSizeChange(Number(e.target.value))}
        rowsPerPageOptions={[20, 50, 100]}
        labelRowsPerPage="每页:"
      />
    </>
  );
}
