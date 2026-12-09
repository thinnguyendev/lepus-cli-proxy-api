import type { AuthFileItem } from '@/types';
import {
  getZaiStartQuota,
  zaiQuotaApi,
  type ZaiStartQuota,
  type ZaiQuota,
} from '@/services/api/zaiQuota';
import type { QuotaProviderData } from '../types';

export interface ZaiQuotaData {
  start?: ZaiStartQuota;
  coding?: ZaiQuota;
  startError?: string;
  codingError?: string;
}
export interface ZaiQuotaState extends ZaiQuotaData {
  status: 'idle' | 'loading' | 'success' | 'error';
  error?: string;
  errorStatus?: number;
}

export const ZAI_CONFIG: QuotaProviderData<ZaiQuotaState, ZaiQuotaData> = {
  type: 'zai',
  i18nPrefix: 'zai_quota',
  filterFn: (file) =>
    file.type === 'zai' && !file.disabled && String(file.zaiAccountId ?? '').trim() !== '',
  async fetchQuota(file: AuthFileItem) {
    const id = String(file.zaiAccountId ?? '').trim();
    if (!id) throw new Error('Missing Z.ai account ID');
    const [start, coding] = await Promise.allSettled([getZaiStartQuota(id), zaiQuotaApi.get(id)]);
    const message = (error: unknown) => (error instanceof Error ? error.message : String(error));
    if (start.status === 'rejected' && coding.status === 'rejected') {
      throw new Error(`${message(start.reason)}; ${message(coding.reason)}`);
    }
    return {
      ...(start.status === 'fulfilled'
        ? { start: start.value }
        : { startError: message(start.reason) }),
      ...(coding.status === 'fulfilled'
        ? { coding: coding.value }
        : { codingError: message(coding.reason) }),
    };
  },
  storeSelector: (state) => state.zaiQuota,
  storeSetter: 'setZaiQuota',
  buildLoadingState: () => ({ status: 'loading' }),
  buildSuccessState: (data) => ({ ...data, status: 'success' }),
  buildErrorState: (error, errorStatus) => ({ status: 'error', error, errorStatus }),
};
