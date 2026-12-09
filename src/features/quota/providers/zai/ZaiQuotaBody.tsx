import { useTranslation } from 'react-i18next';
import { useNow } from '@/hooks/useNow';
import { buildResetDisplay } from '@/utils/quota';
import { QuotaMeter } from '../../components/QuotaMeter';
import { QuotaResetLabel } from '../../components/QuotaResetLabel';
import type { QuotaBodyProps } from '../../types';
import type { ZaiQuotaState } from './data';

export function ZaiQuotaBody({ quota, classes }: QuotaBodyProps<ZaiQuotaState>) {
  const { t, i18n } = useTranslation();
  const now = useNow();
  const format = (value: number | null) =>
    value === null
      ? '—'
      : value.toLocaleString(i18n.resolvedLanguage, { maximumFractionDigits: 2 });
  const start = quota.start;
  const groups = start
    ? [
        ...start.plans.map((plan) => ({
          plan,
          buckets: start.buckets.filter((b) => b.planKey === plan.key),
        })),
        {
          plan: null,
          buckets: start.buckets.filter((b) => !start.plans.some((p) => p.key === b.planKey)),
        },
      ].filter((g) => g.plan || g.buckets.length)
    : [];
  return (
    <>
      {groups.map(({ plan, buckets }, groupIndex) => (
        <section className={classes.antigravityQuotaGroup} key={plan?.key || groupIndex}>
          <div className={classes.antigravityQuotaGroupHeader}>
            <div className={classes.codexPlan}>
              <span className={classes.codexPlanValue}>{plan?.name || 'Start Plan'}</span>
              {plan && (
                <span className={classes.antigravityQuotaGroupDescription}>
                  {t(`zai_quota.status_${plan.status.toLowerCase()}`, {
                    defaultValue: plan.status,
                  })}
                </span>
              )}
            </div>
            {plan?.endsAt && (
              <span className={classes.antigravityQuotaGroupDescription}>
                {t('zai_quota.expires')}:{' '}
                {new Date(plan.endsAt).toLocaleString(i18n.resolvedLanguage)}
              </span>
            )}
          </div>
          {buckets.map((bucket, index) => {
            const remaining =
              bucket.expiresAt !== null && bucket.expiresAt <= now
                ? 0
                : (bucket.available ?? bucket.remaining);
            const percent =
              remaining !== null && bucket.total !== null && bucket.total > 0
                ? Math.min(100, Math.max(0, (remaining / bucket.total) * 100))
                : null;
            const reset = buildResetDisplay(null, bucket.resetAt, now, i18n.resolvedLanguage);
            return (
              <div className={classes.quotaRow} key={bucket.id}>
                <div className={classes.quotaRowHeader}>
                  <span className={classes.quotaModel}>{bucket.name}</span>
                  <span className={classes.quotaMeta}>
                    <span className={classes.quotaPercent}>
                      {percent === null ? '—' : `${Math.round(percent * 10) / 10}%`}
                    </span>
                  </span>
                </div>
                <QuotaMeter percent={percent} classes={classes} index={index} />
                <div className={classes.antigravityQuotaGroupDescription}>
                  <span className={classes.quotaAmount}>
                    {t('zai_quota.remaining_amount', {
                      remaining: format(remaining),
                      total: format(bucket.total),
                    })}
                  </span>
                  {bucket.reserved !== null && bucket.reserved > 0 && (
                    <span>
                      {' '}
                      · {t('zai_quota.reserved')}: {format(bucket.reserved)}
                    </span>
                  )}
                </div>
                {reset && (
                  <span className={classes.quotaMeta}>
                    <span className={classes.quotaReset}>
                      {t(bucket.period === 'daily' ? 'zai_quota.reset' : 'zai_quota.expires')}:
                    </span>
                    <QuotaResetLabel display={reset} classes={classes} />
                  </span>
                )}
              </div>
            );
          })}
          {buckets.length === 0 && (
            <div className={classes.quotaMessage}>{t('zai_quota.no_buckets')}</div>
          )}
        </section>
      ))}
      {start && start.plans.length === 0 && start.buckets.length === 0 && (
        <div className={classes.quotaMessage}>{t('zai_quota.no_start_plan')}</div>
      )}
      {quota.startError && (
        <div className={classes.codexResetCreditsError} role="alert">
          Start Plan: {quota.startError}
        </div>
      )}
      {quota.coding && (
        <section className={classes.antigravityQuotaGroup}>
          <div className={classes.codexPlan}>
            <span className={classes.codexPlanValue}>Coding Plan · {quota.coding.level}</span>
          </div>
          {quota.coding.limits.map((limit, index) => {
            const percent = typeof limit.percentage === 'number' ? 100 - limit.percentage : null;
            const reset = buildResetDisplay(
              null,
              limit.nextResetTime || null,
              now,
              i18n.resolvedLanguage
            );
            const label =
              limit.unit === 6
                ? t('zai_quota.weekly')
                : `${limit.number} ${t(`zai_quota.unit_${limit.unit}`, { defaultValue: '' })}`;
            return (
              <div className={classes.quotaRow} key={index}>
                <div className={classes.quotaRowHeader}>
                  <span className={classes.quotaModel}>{label}</span>
                  <span className={classes.quotaPercent}>
                    {percent === null ? '—' : `${Math.round(percent * 10) / 10}%`}
                  </span>
                </div>
                <QuotaMeter percent={percent} classes={classes} index={index} />
                {reset && (
                  <span className={classes.quotaMeta}>
                    <QuotaResetLabel display={reset} classes={classes} />
                  </span>
                )}
              </div>
            );
          })}
        </section>
      )}
      {quota.codingError && (
        <div className={classes.antigravityQuotaGroupDescription}>
          {quota.codingError === 'Z.ai account has no active Coding Plan'
            ? t('zai_quota.no_coding_plan')
            : `Coding Plan: ${quota.codingError}`}
        </div>
      )}
    </>
  );
}
