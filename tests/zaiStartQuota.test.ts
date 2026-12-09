import { describe, expect, test } from 'bun:test';
import { parseZaiStartQuota } from '../src/services/api/zaiQuota';

describe('Z.ai Start Plan quota', () => {
  test('reads numeric balances and Unix-second reset timestamps', () => {
    const quota = parseZaiStartQuota(
      {
        plans: [
          { name: 'Start Plan', status: 'active', user_plan_id: 'instance', ends_at: 2000000000 },
        ],
        balances: [
          {
            bucket_id: 'daily',
            user_plan_id: 'instance',
            show_name: 'GLM',
            total_units: '100',
            used_units: 25,
            remaining_units: '75',
            available_units: '70',
            reserved_units: 5,
            period_end: '1900000000',
          },
        ],
      },
      1800000000000
    );
    expect(quota.plans[0].status).toBe('active');
    expect(quota.buckets[0]).toMatchObject({
      total: 100,
      used: 25,
      remaining: 75,
      available: 70,
      reserved: 5,
      resetAt: 1900000000000,
    });
  });
  test('missing numbers stay unknown while explicit zero remains zero', () => {
    const quota = parseZaiStartQuota({
      plans: [],
      balances: [{ total_units: '', used_units: null, remaining_units: 0, available_units: 'bad' }],
    });
    expect(quota.buckets[0]).toMatchObject({
      total: null,
      used: null,
      remaining: 0,
      available: null,
      resetAt: null,
    });
  });
  test('uses server time and exact plan instance when excluding expired plans', () => {
    const quota = parseZaiStartQuota(
      {
        server_time: 1900000000,
        plans: [
          { user_plan_id: 'old', plan_id: 'same', status: 'active', ends_at: 1800000000 },
          { user_plan_id: 'new', plan_id: 'same', status: 'active', ends_at: 2000000000 },
        ],
        balances: [
          { bucket_id: 'expired', user_plan_id: 'old', plan_id: 'same' },
          { bucket_id: 'current', user_plan_id: 'new', plan_id: 'same' },
        ],
      },
      1700000000000
    );
    expect(quota.plans[0].status).toBe('expired');
    expect(quota.buckets.map((b) => b.id)).toEqual(['current']);
  });
  test('accepts an empty plan list and rejects incomplete responses', () => {
    expect(parseZaiStartQuota({ plans: [], balances: [] })).toEqual({ plans: [], buckets: [] });
    expect(() => parseZaiStartQuota({})).toThrow();
  });
});
