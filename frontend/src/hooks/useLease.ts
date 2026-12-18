import { useMutation, useMutationState, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  GetLeaseIncome,
  ListLeaseActions,
  ListLeasePolicies,
  PreviewLeasePlan,
  RunLeaseOnce,
  SimulateLeaseOnce,
  ListLeaseAssets,
  SaveLeaseSettings,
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

export function useLeasePreviewData(accountId: number | null) {
  return useQuery({
    queryKey: ['leasePreview', accountId],
    queryFn: () => PreviewLeasePlan(accountId!),
    enabled: false, // 由当前模式的运行结果更新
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
      queryClient.setQueryData(['leasePreview', accountId], preview);
      void queryClient.invalidateQueries({ queryKey: ['leaseActions', accountId] });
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
