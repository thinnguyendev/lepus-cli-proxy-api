import { apiClient } from './client';

export interface ModelAccessPolicy {
  'disabled-providers': string[];
  'disabled-models': string[];
}

export interface ModelAccessState {
  policy: ModelAccessPolicy;
  catalog: Record<string, string[]>;
}

export const modelAccessApi = {
  get: () => apiClient.get<ModelAccessState>('/model-access'),
  save: (policy: ModelAccessPolicy) => apiClient.put('/model-access', policy),
};
