import { apiClient } from './client';

export interface ZaiAccount {
  authFileId?: string;
  disabled?: boolean;
  identity?: string;
  id: string;
  name: string;
}
export interface ZaiQuota {
  level: string;
  limits: {
    type: string;
    percentage: number | null;
    number: number;
    unit: number;
    nextResetTime: number;
  }[];
}
export const zaiQuotaApi = {
  list: async (): Promise<{ accounts: ZaiAccount[] }> => {
    const data = await apiClient.get<{ accounts: Array<ZaiAccount & { auth_file_id?: string }> }>(
      '/zai-quota'
    );
    return {
      accounts: data.accounts.map((account) => ({
        ...account,
        authFileId: account.auth_file_id ?? account.authFileId,
      })),
    };
  },
  get: (id: string) => apiClient.get<ZaiQuota>(`/zai-quota?id=${encodeURIComponent(id)}`),
};

export interface ZaiStartBucket {
  planKey: string;
  period: string;
  periodStart: number | null;
  id: string;
  name: string;
  unit: string;
  total: number | null;
  used: number | null;
  remaining: number | null;
  available: number | null;
  reserved: number | null;
  resetAt: number | null;
  expiresAt: number | null;
}
export interface ZaiStartPlan {
  key: string;
  name: string;
  status: string;
  startsAt: number | null;
  endsAt: number | null;
}
export interface ZaiStartQuota {
  plans: ZaiStartPlan[];
  buckets: ZaiStartBucket[];
}

const record = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
const number = (value: unknown): number | null => {
  if (typeof value !== 'number' && typeof value !== 'string') return null;
  if (typeof value === 'string' && !value.trim()) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : null;
};
const instant = (value: unknown): number | null => {
  const parsed = number(value);
  if (parsed !== null)
    return parsed > 0 && Number.isFinite(new Date(parsed * 1000).getTime()) ? parsed * 1000 : null;
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T/.test(value)) return null;
  const date = Date.parse(value);
  return Number.isFinite(date) ? date : null;
};
const text = (value: unknown) => (typeof value === 'string' ? value : '');

export function parseZaiStartQuota(payload: unknown, now = Date.now()): ZaiStartQuota {
  const data = record(payload);
  if (!Array.isArray(data.plans) || !Array.isArray(data.balances))
    throw new Error('Invalid Start Plan balance response');
  const snapshotTime = instant(data.server_time) ?? now;
  const plans = data.plans.map(record).map((p) => {
    const endsAt = instant(p.ends_at);
    const status = text(p.status);
    return {
      raw: p,
      name: text(p.name),
      status:
        status.toLowerCase() === 'active' && endsAt !== null && endsAt <= snapshotTime
          ? 'expired'
          : status,
      startsAt: instant(p.starts_at),
      endsAt,
    };
  });
  const buckets = data.balances
    .map(record)
    .filter((b) => {
      const owners = plans.filter((p) =>
        text(b.user_plan_id) && text(p.raw.user_plan_id)
          ? b.user_plan_id === p.raw.user_plan_id
          : text(b.plan_id) && b.plan_id === p.raw.plan_id
      );
      return !owners.length || owners.some((p) => p.status.toLowerCase() !== 'expired');
    })
    .map((b, i) => ({
      id: text(b.bucket_id) || String(i),
      planKey: text(b.user_plan_id) || text(b.plan_id),
      period: text(
        plans
          .flatMap((p) => (Array.isArray(p.raw.entitlements) ? p.raw.entitlements.map(record) : []))
          .find((e) => e.entitlement_id === b.entitlement_id)?.period
      ),
      periodStart: instant(b.period_start),
      name: text(b.show_name) || text(b.meter),
      unit: text(b.unit_type),
      total: number(b.total_units),
      used: number(b.used_units),
      remaining: number(b.remaining_units),
      available: number(b.available_units),
      reserved: number(b.reserved_units),
      resetAt: instant(b.period_end),
      expiresAt: instant(b.expires_at),
    }));
  return {
    plans: plans.map(({ raw, name, status, startsAt, endsAt }) => ({
      key: text(raw.user_plan_id) || text(raw.plan_id),
      name,
      status,
      startsAt,
      endsAt,
    })),
    buckets,
  };
}

export async function getZaiStartQuota(id: string): Promise<ZaiStartQuota> {
  const data = await apiClient.get<unknown>(`/zai-quota?plan=start&id=${encodeURIComponent(id)}`);
  return parseZaiStartQuota(data);
}
