import { apiClient } from './client';

export interface AccountRoutingSettings {
  strategy: string;
  batch_size: number;
  max_credentials: number;
  retry_rounds: number;
  cooldown_wait_seconds: number;
  zai_concurrency: number;
  session_affinity: boolean;
}

export const accountRoutingApi = {
  get: () => apiClient.get<AccountRoutingSettings>('/account-routing'),
  save: (settings: AccountRoutingSettings) => apiClient.put('/account-routing', settings),
  syncZai: () => apiClient.post<{ total: number; active: number }>('/zai-start-routing/sync'),
};
