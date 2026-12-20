import { useEffect } from 'react';
import { useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { SyncAccount } from '../lib/wails';

const syncedQueries = new Set([
  'accounts',
  'dashboard',
  'inventory',
  'inventoryProfits',
  'itemDetail',
  'dailyBuys',
  'dailySells',
  'completedTrades',
  'completedTradesSummary',
  'unmatchedSells',
  'pnlSummary',
  'monthlyBreakdown',
  'billRecords',
  'billChartData',
  'rentalHistory',
]);

function refreshAccountData(client: QueryClient) {
  void client.invalidateQueries({
    predicate: ({ queryKey }) => syncedQueries.has(String(queryKey[0])),
  });
}

export function useAutoSyncEvents() {
  const client = useQueryClient();
  useEffect(() => EventsOn('account-auto-sync', () => refreshAccountData(client)), [client]);
}

export function useSyncAccount() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (params: { accountId: number }) => SyncAccount(params.accountId),
    onSuccess: () => refreshAccountData(queryClient),
  });
}
