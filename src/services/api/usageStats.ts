import { apiClient } from './client';

export interface UsageTokenTotals {
  total: number;
  input: number;
  output: number;
  reasoning: number;
  cached: number;
}

export interface UsageBucketStats {
  requests: number;
  success: number;
  failed: number;
  tokens: UsageTokenTotals;
}

export interface UsageModelStat {
  name: string;
  requests: number;
  tokens: number;
}

export interface UsageStatsResponse {
  enabled: boolean;
  started_at: string;
  requests: number;
  success: number;
  failed: number;
  tokens: UsageTokenTotals;
  modalities: Record<string, UsageBucketStats>;
  models: UsageModelStat[];
}

const USAGE_STATS_TIMEOUT_MS = 15 * 1000;

export const usageStatsApi = {
  getStats: () =>
    apiClient.get<UsageStatsResponse>('/usage-stats', {
      timeout: USAGE_STATS_TIMEOUT_MS,
    }),
};
