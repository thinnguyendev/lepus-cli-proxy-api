import { beforeAll, describe, expect, spyOn, test } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import i18n from '@/i18n';
import { ZaiQuotaBody } from '@/features/quota/providers/zai/ZaiQuotaBody';
import { ZAI_CONFIG } from '@/features/quota/providers/zai/data';
import { QUOTA_CLASS_KEYS, bindQuotaClasses } from '@/features/quota/types';
import { parseZaiStartQuota } from '@/services/api/zaiQuota';
import { apiClient } from '@/services/api/client';
import { getQuotaCacheKey } from '@/utils/quota/identity';
import { classifyQuotaFiles, buildTabCounts } from '@/features/quota/logic';

const classes = bindQuotaClasses(
  Object.fromEntries(QUOTA_CLASS_KEYS.map((key) => [key, key])),
  'test'
);
beforeAll(async () => {
  await i18n.changeLanguage('en');
});
describe('Z.ai unified quota cards', () => {
  test('groups equal model names by plan and reuses the shared meter', () => {
    const start = parseZaiStartQuota({
      plans: [
        { user_plan_id: 'daily', name: 'Daily plan', status: 'active' },
        { user_plan_id: 'bonus', name: 'Bonus plan', status: 'active' },
      ],
      balances: [
        {
          user_plan_id: 'daily',
          bucket_id: '1',
          show_name: 'GLM-5.3',
          total_units: 100,
          available_units: 75,
        },
        {
          user_plan_id: 'bonus',
          bucket_id: '2',
          show_name: 'GLM-5.3',
          total_units: 100,
          available_units: 50,
        },
      ],
    });
    const html = renderToStaticMarkup(
      createElement(ZaiQuotaBody, { quota: { status: 'success', start }, classes })
    );
    expect(html).toContain('Daily plan');
    expect(html).toContain('Bonus plan');
    expect(html).toContain('75%');
    expect(html).toContain('50%');
    expect(html).toContain('quotaBarFillHigh');
    expect(html).toContain('quotaBarFillMedium');
    expect(html).not.toContain('<progress');
    expect(html).not.toContain('Reserved: Unknown');
  });
  test('a missing paid plan does not hide Start Plan balances', async () => {
    const get = spyOn(apiClient, 'get').mockImplementation(async (url) => {
      if (String(url).includes('plan=start'))
        return { plans: [], balances: [{ show_name: 'GLM-5.3', remaining_units: 10 }] };
      throw new Error('Z.ai account has no active Coding Plan');
    });
    try {
      const data = await ZAI_CONFIG.fetchQuota(
        { name: 'Z.ai · 1', type: 'zai', zaiAccountId: '0:0' },
        i18n.t
      );
      expect(data.start?.buckets[0].remaining).toBe(10);
      expect(data.codingError).toBe('Z.ai account has no active Coding Plan');
    } finally {
      get.mockRestore();
    }
  });
  test('participates in filters and separates replaced account caches', () => {
    const file = {
      name: 'Z.ai · 1',
      type: 'zai',
      zaiAccountId: '0:0',
      zaiAccountIdentity: 'first',
    };
    expect(buildTabCounts(classifyQuotaFiles([file])).zai).toBe(1);
    expect(getQuotaCacheKey(file)).not.toBe(
      getQuotaCacheKey({ ...file, zaiAccountIdentity: 'second' })
    );
  });
});
