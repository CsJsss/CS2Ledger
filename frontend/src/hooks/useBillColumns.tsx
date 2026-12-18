import { useMemo } from 'react';
import { type ColumnDef } from '@tanstack/react-table';
import Chip from '@mui/material/Chip';
import Typography from '@mui/material/Typography';
import { platformLabel } from '../lib/constants';
import { formatCNY } from '../lib/format';
import type { model } from '../lib/wails';

// Color mapping for internal BillType constants.
// TypeName (platform's original label) is always displayed as the Chip label.
// When TypeID == 99 (BillTypeOther), the platform-specific TypeName is shown as-is.
const TYPE_COLORS: Record<number, 'default' | 'success' | 'error' | 'warning' | 'info'> = {
  1: 'error',
  2: 'success',
  3: 'success',
  4: 'success',
  5: 'error',
  6: 'info',
  7: 'warning',
  8: 'info',
  9: 'info',
  10: 'success',
  99: 'default',
};

export function useBillColumns(accountMap: Map<number, string>) {
  const columns: ColumnDef<model.BillRecord>[] = useMemo(
    () => [
      {
        accessorKey: 'addTime',
        header: '时间',
        cell: (info) => {
          const v = info.getValue() as number;
          return (
            <Typography variant="body2" fontSize={13}>
              {new Date(v).toLocaleString('zh-CN')}
            </Typography>
          );
        },
      },
      {
        accessorKey: 'platform',
        header: '平台',
        cell: (info) => (
          <Typography variant="body2" color="text.secondary">
            {platformLabel[info.getValue() as string] ?? (info.getValue() as string)}
          </Typography>
        ),
      },
      {
        id: 'account',
        header: '账户',
        accessorFn: (b) => accountMap.get(b.accountId) ?? String(b.accountId),
        cell: (info) => (
          <Typography variant="body2" color="text.secondary">
            {accountMap.get(info.row.original.accountId) ??
              String(info.row.original.accountId ?? '—')}
          </Typography>
        ),
      },
      {
        accessorKey: 'typeName',
        header: '类型',
        cell: (info) => {
          const typeId = info.row.original.typeId;
          return (
            <Chip
              label={info.getValue() as string}
              size="small"
              color={TYPE_COLORS[typeId] ?? 'default'}
              variant="outlined"
            />
          );
        },
      },
      {
        accessorKey: 'thisMoney',
        header: '金额',
        meta: { align: 'right' },
        cell: (info) => {
          const v = info.getValue() as number;
          return (
            <Typography
              variant="body2"
              fontWeight={500}
              color={v >= 0 ? 'success.main' : 'error.main'}
            >
              {formatCNY(v)}
            </Typography>
          );
        },
      },
      {
        accessorKey: 'orderNo',
        header: '订单号',
        cell: (info) => {
          const v = info.getValue() as string;
          if (!v)
            return (
              <Typography variant="body2" color="text.disabled">
                —
              </Typography>
            );
          return (
            <Typography variant="body2" fontSize={12} color="text.secondary">
              {v.length > 24 ? v.slice(0, 24) + '...' : v}
            </Typography>
          );
        },
      },
    ],
    [accountMap],
  );
  return columns;
}
