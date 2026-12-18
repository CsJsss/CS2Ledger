import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { GetAnalyticsConfig, SaveAnalyticsConfig } from '../lib/wails';

export interface AnalyticsConfig {
  nameRegexList: string[];
  platformFees: Record<string, number>;
}

export function useRankingConfig() {
  const queryClient = useQueryClient();

  const query = useQuery({
    queryKey: ['analyticsConfig'],
    queryFn: () => GetAnalyticsConfig() as Promise<AnalyticsConfig>,
    staleTime: Infinity,
  });

  const mutation = useMutation({
    mutationFn: (cfg: AnalyticsConfig) => SaveAnalyticsConfig(cfg),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['analyticsConfig'] });
    },
  });

  return {
    config: query.data,
    isLoading: query.isLoading,
    saveConfig: mutation.mutate,
    isSaving: mutation.isPending,
  };
}
