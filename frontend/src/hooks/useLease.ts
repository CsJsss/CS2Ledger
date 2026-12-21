import { useEffect } from 'react';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import {
  type QueryClient,
  useMutation,
  useMutationState,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { DEFAULT_LEASE_ACTIVE_REFRESH_HOURS } from '../lib/constants';
import { useUIStore } from '../store/uiStore';
import {
  GetLeaseActiveAnalysis,
  GetLeaseIncome,
  ListLeaseActions,
  ListLeaseTrend,
  UrgeLeaseDelivery,
  ListLeasePolicies,
  PreviewLeasePlan,
  RunLeaseOnce,
  SimulateLeaseOnce,
  ListLeaseAssets,
  SaveLeaseSettings,
  SaveLeasePolicy,
  type leaseauto,
  type model,
  SetLeasePaused,
} from '../lib/wails';

export function useLeaseAssets(accountId: number, open: boolean) {
  return useQuery({
    queryKey: ['leaseAssets', accountId],
    queryFn: () => ListLeaseAssets(accountId),
    enabled: open && accountId > 0,
    staleTime: 60000,
  });
}

export function updateLeasePreview(client: QueryClient, preview: leaseauto.LeasePreview) {
  const key = ['leasePreview', preview.AccountID];
  const current = client.getQueryData<leaseauto.LeasePreview>(key);
  if (current && current.CollectedAt > preview.CollectedAt) return;
  client.setQueryData(key, preview);
}

export function useLeasePreviewEvents() {
  const client = useQueryClient();
  useEffect(
    () =>
      EventsOn('lease-preview', (preview: leaseauto.LeasePreview) => {
        updateLeasePreview(client, preview);
      }),
    [client],
  );
}

export function useLeasePreviewData(accountId: number | null) {
  return useQuery({
    queryKey: ['leasePreview', accountId],
    queryFn: () => PreviewLeasePlan(accountId!),
    enabled: false, // 由手动运行和后台全量快照更新
    gcTime: Infinity, // 离开页面后保留各账号的最近一次快照，返回时不会自动重跑
  });
}

export function useLeasePolicies(accountId: number | null) {
  return useQuery({
    queryKey: ['leasePolicies', accountId],
    queryFn: () => ListLeasePolicies(accountId!),
    enabled: !!accountId,
    staleTime: 60 * 1000,
  });
}

export function useSaveRentRatio() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      policy,
      assetId,
      value,
    }: {
      policy: model.LeasePolicy;
      assetId: string;
      value: string;
    }) => {
      const ratios = { ...policy.rentRatioOverrides };
      if (value === '') delete ratios[assetId];
      else ratios[assetId] = Number(value);
      return SaveLeasePolicy({ ...policy, rentRatioOverrides: ratios } as model.LeasePolicy);
    },
    onSuccess: (_, { policy }) =>
      client.invalidateQueries({ queryKey: ['leasePolicies', policy.accountId] }),
  });
}

export function useSaveLeasePolicy(accountId: number | null) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      policy,
      categories,
      items,
      excludes,
      templates,
    }: {
      policy: model.LeasePolicy;
      categories: string[];
      items: string[];
      excludes: string[];
      templates: model.LeasePolicy[];
    }) => SaveLeaseSettings(policy, categories, items, excludes, templates),
    onSuccess: async () => {
      await queryClient.resetQueries({ queryKey: ['leasePreview', accountId] });
      await queryClient.invalidateQueries({ queryKey: ['leasePolicies', accountId] });
    },
  });
}

export function useLeaseTrend(accountId: number) {
  return useQuery({
    queryKey: ['leaseTrend', accountId],
    queryFn: () => ListLeaseTrend(accountId),
    enabled: accountId > 0,
    refetchInterval: 60000,
  });
}

type ActiveAnalysisData = Awaited<ReturnType<typeof GetLeaseActiveAnalysis>>;

const ACTIVE_ANALYSIS_CACHE_PREFIX = 'cs2-ledger-lease-active-analysis:v8:';

interface CachedActiveAnalysis {
  data: ActiveAnalysisData;
  savedAt: number;
}

function readActiveAnalysisCache(accountId: number): CachedActiveAnalysis | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.localStorage.getItem(ACTIVE_ANALYSIS_CACHE_PREFIX + accountId);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<CachedActiveAnalysis> | null;
    if (!parsed || typeof parsed.savedAt !== 'number' || !parsed.data) return null;
    return { data: parsed.data, savedAt: parsed.savedAt };
  } catch {
    return null;
  }
}

function writeActiveAnalysisCache(accountId: number, data: ActiveAnalysisData) {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(
      ACTIVE_ANALYSIS_CACHE_PREFIX + accountId,
      JSON.stringify({ data, savedAt: Date.now() }),
    );
  } catch {
    // Storage can be unavailable; the query cache still works for this session.
  }
}

export function useLeaseActiveAnalysis(accountId: number | null) {
  const refreshHours = useUIStore(
    (s) => s.leaseActiveRefreshHours ?? DEFAULT_LEASE_ACTIVE_REFRESH_HOURS,
  );
  const hours =
    Number.isFinite(refreshHours) && refreshHours > 0
      ? refreshHours
      : DEFAULT_LEASE_ACTIVE_REFRESH_HOURS;
  const intervalMs = hours * 60 * 60 * 1000;
  const cached = accountId && accountId > 0 ? readActiveAnalysisCache(accountId) : null;
  return useQuery({
    queryKey: ['leaseActiveAnalysis', accountId],
    queryFn: async () => {
      const data = await GetLeaseActiveAnalysis(accountId!);
      writeActiveAnalysisCache(accountId!, data);
      return data;
    },
    enabled: !!accountId && accountId > 0,
    staleTime: intervalMs,
    gcTime: Infinity,
    refetchInterval: intervalMs,
    initialData: cached?.data,
    initialDataUpdatedAt: cached?.savedAt,
  });
}

export function useUrgeLeaseDelivery(accountId: number | null) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (orderId: string) => UrgeLeaseDelivery(accountId!, orderId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['leasePreview', accountId] });
      void queryClient.invalidateQueries({ queryKey: ['leaseActions', accountId] });
      void queryClient.invalidateQueries({ queryKey: ['leaseActiveAnalysis', accountId] });
    },
  });
}

export function useLeaseActions(accountId: number | null, limit = 100) {
  return useQuery({
    queryKey: ['leaseActions', accountId, limit],
    queryFn: () => ListLeaseActions(accountId!, limit),
    refetchInterval: 60000,
    enabled: !!accountId,
    staleTime: 60 * 1000,
  });
}

type LeaseRunMode = 'preview' | 'simulation' | 'managed';

export function useLeaseRun(accountId: number | null) {
  const queryClient = useQueryClient();
  const mutationKey = ['leaseRun', accountId];
  const pendingModes = useMutationState({
    filters: { mutationKey, status: 'pending' },
    select: (mutation) => mutation.state.variables as LeaseRunMode,
  });
  const mutation = useMutation({
    mutationKey,
    mutationFn: (mode: LeaseRunMode) => {
      switch (mode) {
        case 'preview':
          return PreviewLeasePlan(accountId!);
        case 'simulation':
          return SimulateLeaseOnce(accountId!);
        case 'managed':
          return RunLeaseOnce(accountId!);
      }
    },
    onSuccess: (preview) => {
      updateLeasePreview(queryClient, preview);
      void queryClient.invalidateQueries({ queryKey: ['leaseTrend', accountId] });
      void queryClient.invalidateQueries({ queryKey: ['leaseActions', accountId] });
      void queryClient.invalidateQueries({ queryKey: ['leaseActiveAnalysis', accountId] });
    },
  });
  return { ...mutation, pendingMode: pendingModes.at(0) };
}

export function useSetLeasePaused(accountId: number | null) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (args: { resourceKey: string; reason: string; paused: boolean }) =>
      SetLeasePaused(accountId!, args.resourceKey, args.reason, args.paused),
    onSuccess: () => {
      void queryClient.resetQueries({ queryKey: ['leasePreview', accountId] });
      void queryClient.invalidateQueries({ queryKey: ['leaseActions', accountId] });
    },
  });
}

export function useLeaseIncome(
  accountId: number | null,
  fromMs: number,
  toMs: number,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ['leaseIncome', accountId, fromMs, toMs],
    queryFn: () => GetLeaseIncome(accountId!, fromMs, toMs),
    enabled: accountId != null && enabled,
    staleTime: 5 * 60 * 1000,
  });
}
