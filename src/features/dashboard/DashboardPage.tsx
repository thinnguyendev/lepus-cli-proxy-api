import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '@/stores';
import { useHeaderRefresh } from '@/hooks/useHeaderRefresh';
import { formatCompactNumber, formatDateTimeValue, formatDateValue, formatPercent } from '@/utils/format';
import { useDashboardOverview } from './hooks/useDashboardOverview';
import { LiveWire } from './components/LiveWire';
import { Meter } from './components/Meter';
import { Sparkline } from './components/Sparkline';
import { ThroughputChart } from './components/ThroughputChart';
import { useCountUp } from '@/hooks/motion';
import { providerLabel, splitWindowMinutes, toneForSuccessRate, type MeterTone } from './utils';
import { Card, CardBody, CardHeader } from '@/ui/card';

const DASH = '—';

const TONE_COLORS: Record<MeterTone, string> = {
  good: 'var(--success)',
  warning: 'var(--warning)',
  critical: 'var(--danger)',
  idle: 'var(--faint)',
};

const formatHeadline = (value: number): string =>
  value < 100_000 ? value.toLocaleString() : formatCompactNumber(value);

function Section({ eyebrow, title, description, children }: { eyebrow: string; title: string; description?: string; children: React.ReactNode }) {
  return (
    <section className="mb-8">
      <header className="mb-3">
        <p className="text-[11px] font-medium uppercase tracking-wider text-faint">{eyebrow}</p>
        <h2 className="mt-0.5 text-[15px] font-semibold">{title}</h2>
        {description && <p className="mt-0.5 text-[13px] text-muted">{description}</p>}
      </header>
      {children}
    </section>
  );
}

export function DashboardPage() {
  const { t, i18n } = useTranslation();
  const serverVersion = useAuthStore((state) => state.serverVersion);
  const serverBuildDate = useAuthStore((state) => state.serverBuildDate);

  const { connectionStatus, connected, config, counts, traffic, providers, credentials, usageStats, modelSplit, refresh } =
    useDashboardOverview();

  useHeaderRefresh(refresh, connected);

  const animatedTotal = useCountUp(traffic.total, connected);

  const windowLabel = useMemo(() => {
    if (traffic.windowMinutes <= 0) return DASH;
    const { hours, minutes } = splitWindowMinutes(traffic.windowMinutes);
    if (hours === 0) return t('dashboard.window_m', { minutes });
    if (minutes === 0) return t('dashboard.window_h', { hours });
    return t('dashboard.window_hm', { hours, minutes });
  }, [traffic.windowMinutes, t]);

  const heroSparkPoints = useMemo(
    () => traffic.buckets.map((bucket) => bucket.success + bucket.failed),
    [traffic.buckets],
  );

  const routingStrategy = useMemo(() => {
    const raw = config?.routingStrategy?.trim() ?? '';
    if (!raw) return DASH;
    if (raw === 'round-robin') return t('basic_settings.routing_strategy_round_robin');
    if (raw === 'weighted-round-robin') return t('basic_settings.routing_strategy_weighted_round_robin');
    if (raw === 'fill-first') return t('basic_settings.routing_strategy_fill_first');
    return raw;
  }, [config?.routingStrategy, t]);

  const unknownProviderLabel = t('dashboard.provider_unknown');
  const successRateTone = toneForSuccessRate(traffic.successRate);

  const verdict = useMemo(() => {
    if (!connected) {
      return connectionStatus === 'connecting'
        ? { key: 'hero_verdict_connecting', accent: 'var(--warning)' }
        : { key: 'hero_verdict_offline', accent: 'var(--faint)' };
    }
    if (traffic.total === 0 || traffic.successRate === null) {
      return { key: 'hero_verdict_idle', accent: 'var(--faint)' };
    }
    const keyByTone: Record<MeterTone, string> = {
      good: 'hero_verdict_good',
      warning: 'hero_verdict_warning',
      critical: 'hero_verdict_critical',
      idle: 'hero_verdict_idle',
    };
    return { key: keyByTone[successRateTone], accent: TONE_COLORS[successRateTone] };
  }, [connected, connectionStatus, traffic.total, traffic.successRate, successRateTone]);

  const heroAlive = connected && traffic.total > 0;

  const connectionLabel = t(
    connectionStatus === 'connected' ? 'common.connected' : connectionStatus === 'connecting' ? 'common.connecting' : 'common.disconnected',
  );
  const versionLabel = serverVersion ? `v${serverVersion.trim().replace(/^[vV]+/, '')}` : null;
  const heroMetaLine = [versionLabel, connectionLabel].filter(Boolean).join(' · ');

  const usageEnabled = usageStats?.enabled !== false;
  const usageTokens = usageStats?.tokens ?? null;
  const usageModalities = usageStats?.modalities ?? null;
  const textModality = usageModalities?.text ?? null;
  const imageModality = usageModalities?.image ?? null;
  const modalityTokenMax = Math.max(textModality?.tokens.total ?? 0, imageModality?.tokens.total ?? 0, 1);
  const topUsageModels = usageStats?.models ?? [];

  const statTiles = [
    {
      key: 'success',
      label: t('dashboard.success_rate'),
      value: traffic.successRate === null ? DASH : formatPercent(traffic.successRate),
      hint: t('dashboard.stat_success_hint', { total: traffic.total.toLocaleString() }),
      meter: traffic.successRate,
      tone: successRateTone as MeterTone | undefined,
    },
    {
      key: 'credentials',
      label: t('dashboard.stat_credentials'),
      value: credentials ? credentials.total.toLocaleString() : DASH,
      hint: credentials
        ? t('dashboard.stat_credentials_hint', {
            active: credentials.active,
            disabled: credentials.disabled + credentials.unavailable,
          })
        : t('dashboard.stat_credentials_empty'),
      meter: credentials && credentials.total > 0 ? (credentials.active / credentials.total) * 100 : null,
      tone: undefined,
    },
    {
      key: 'providerKeys',
      label: t('dashboard.stat_provider_keys'),
      value: counts.providerKeys === null ? DASH : counts.providerKeys.toLocaleString(),
      hint: t('dashboard.stat_provider_keys_hint'),
      meter: null,
      tone: undefined,
    },
    {
      key: 'models',
      label: t('dashboard.stat_models'),
      value: counts.models === null ? DASH : counts.models.toLocaleString(),
      hint: t('dashboard.stat_models_hint'),
      meter: null,
      tone: undefined,
    },
  ];

  const runtimeRows: Array<{ label: string; value: string; mono?: boolean }> = [
    { label: t('dashboard.runtime_routing'), value: routingStrategy },
    { label: t('dashboard.runtime_retry'), value: String(config?.requestRetry ?? 0) },
    { label: t('dashboard.runtime_management_keys'), value: counts.managementKeys === null ? DASH : String(counts.managementKeys) },
    { label: t('dashboard.runtime_version'), value: serverVersion?.trim() || DASH },
    { label: t('dashboard.runtime_build'), value: formatDateValue(serverBuildDate, i18n.language) || DASH },
    { label: t('dashboard.runtime_proxy'), value: config?.proxyUrl?.trim() || DASH, mono: true },
  ];

  const runtimeToggles = config
    ? [
        { label: t('dashboard.runtime_debug'), on: Boolean(config.debug) },
        { label: t('dashboard.runtime_file_logging'), on: Boolean(config.loggingToFile) },
        { label: t('dashboard.runtime_request_log'), on: Boolean(config.requestLog) },
        { label: t('dashboard.runtime_ws_auth'), on: Boolean(config.wsAuth) },
        { label: t('dashboard.runtime_model_prefix'), on: Boolean(config.forceModelPrefix) },
      ]
    : [];

  return (
    <div>
      {/* Hero */}
      <section className="mb-8 grid gap-6 lg:grid-cols-[1fr_320px]">
        <div>
          <h1 className="text-2xl font-semibold leading-8">
            {t(`dashboard.${verdict.key}`)}
            <span style={{ color: verdict.accent }} className={heroAlive ? 'animate-pulse' : ''}>
              {t('dashboard.hero_period')}
            </span>
          </h1>
          <p className="mt-1 text-[13px] text-muted">{heroMetaLine}</p>
          <div className="mt-4 flex flex-wrap gap-2">
            <Link
              to="/ai-providers"
              className="inline-flex h-10 items-center rounded-lg bg-primary px-5 text-sm font-medium text-primary-foreground transition-opacity hover:opacity-85"
            >
              {t('dashboard.cta_manage_providers')}
            </Link>
            <Link
              to="/logs"
              className="inline-flex h-10 items-center rounded-lg border border-border px-5 text-sm text-muted transition-colors hover:bg-hover hover:text-foreground"
            >
              {t('dashboard.cta_inspect_logs')} →
            </Link>
          </div>
        </div>

        <Card className="overflow-hidden">
          <CardBody className="py-4">
            <div className="flex items-center justify-between">
              <span className="text-[11px] font-medium uppercase tracking-wider text-faint">
                {t('dashboard.hero_requests_label')}
              </span>
              {connected && (
                <span className="inline-flex items-center gap-1.5 text-[11px] text-success">
                  <i className="size-1.5 animate-pulse rounded-full bg-success" aria-hidden="true" />
                  {t('dashboard.hero_live')}
                </span>
              )}
            </div>
            <strong className="mt-1 block text-3xl font-semibold tabular-nums">
              {connected ? formatHeadline(animatedTotal) : DASH}
            </strong>
            <span className="text-xs text-faint">{t('dashboard.hero_window_meta', { window: windowLabel })}</span>
            {traffic.total > 0 && (
              <div className="mt-3 flex h-1 overflow-hidden rounded-full" aria-hidden="true">
                {traffic.totalSuccess > 0 && <span style={{ flexGrow: traffic.totalSuccess, background: 'var(--success)' }} />}
                {traffic.totalFailure > 0 && <span style={{ flexGrow: traffic.totalFailure, background: 'var(--danger)' }} />}
              </div>
            )}
            <div className="mt-2 flex gap-4 text-xs text-muted">
              <span className="inline-flex items-center gap-1.5">
                <i className="size-1.5 rounded-full" style={{ background: 'var(--success)' }} aria-hidden="true" />
                {t('stats.success')} <b className="text-foreground">{traffic.totalSuccess.toLocaleString()}</b>
              </span>
              <span className="inline-flex items-center gap-1.5">
                <i className="size-1.5 rounded-full" style={{ background: 'var(--danger)' }} aria-hidden="true" />
                {t('stats.failure')} <b className="text-foreground">{traffic.totalFailure.toLocaleString()}</b>
              </span>
            </div>
            <LiveWire points={heroSparkPoints} ariaLabel={t('dashboard.hero_spark_label', { window: windowLabel })} className="mt-3" />
          </CardBody>
        </Card>
      </section>

      {/* KPI tiles */}
      <section className="mb-8 grid grid-cols-2 gap-3 lg:grid-cols-4" aria-label={t('dashboard.stats_aria')}>
        {statTiles.map((tile) => (
          <Card key={tile.key}>
            <CardBody className="py-3.5">
              <span className="text-xs text-muted">{tile.label}</span>
              <strong className="mt-0.5 block text-xl font-semibold tabular-nums">{tile.value}</strong>
              {tile.meter !== null && tile.meter !== undefined && (
                <Meter value={tile.meter} tone={tile.tone} ariaLabel={tile.label} className="mt-2" />
              )}
              <span className="mt-1.5 block text-[11px] leading-4 text-faint">{tile.hint}</span>
            </CardBody>
          </Card>
        ))}
      </section>

      {/* Token usage */}
      <Section
        eyebrow={t('dashboard.usage_eyebrow')}
        title={t('dashboard.usage_title')}
        description={
          t('dashboard.usage_description') +
          (usageStats?.started_at ? ` · ${t('dashboard.usage_since', { time: formatDateTimeValue(usageStats.started_at, i18n.language) })}` : '')
        }
      >
        <Card>
          <CardBody>
            {!usageStats ? (
              <p className="py-6 text-center text-[13px] text-faint">{t('dashboard.usage_empty')}</p>
            ) : !usageEnabled ? (
              <p className="py-6 text-center text-[13px] text-faint">{t('dashboard.usage_disabled')}</p>
            ) : usageStats.requests === 0 ? (
              <p className="py-6 text-center text-[13px] text-faint">{t('dashboard.usage_no_requests')}</p>
            ) : (
              <>
                <div className="grid gap-5 lg:grid-cols-[240px_1fr]">
                  <div>
                    <span className="text-[11px] font-medium uppercase tracking-wider text-faint">{t('dashboard.usage_total_label')}</span>
                    <strong className="mt-1 block text-2xl font-semibold tabular-nums">{formatCompactNumber(usageTokens?.total ?? 0)}</strong>
                    <span className="mt-1 block text-xs text-faint">
                      {t('dashboard.usage_requests_meta', {
                        total: usageStats.requests.toLocaleString(),
                        success: usageStats.success.toLocaleString(),
                        failed: usageStats.failed.toLocaleString(),
                      })}
                    </span>
                  </div>
                  <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {(
                      [
                        ['input', usageTokens?.input ?? 0],
                        ['output', usageTokens?.output ?? 0],
                        ['reasoning', usageTokens?.reasoning ?? 0],
                        ['cached', usageTokens?.cached ?? 0],
                      ] as const
                    ).map(([key, value]) => (
                      <li key={key} className="rounded-lg border border-border px-3 py-2.5">
                        <span className="text-[11px] text-faint">{t(`dashboard.usage_${key}`)}</span>
                        <strong className="block text-lg font-semibold tabular-nums">{formatCompactNumber(value)}</strong>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="mt-5">
                  <span className="text-[11px] font-medium uppercase tracking-wider text-faint">{t('dashboard.usage_by_modality')}</span>
                  <ul className="mt-2 flex flex-col gap-2">
                    {(
                      [
                        ['text', textModality],
                        ['image', imageModality],
                      ] as const
                    ).map(([key, bucket]) => (
                      <li key={key} className="flex items-center gap-3">
                        <span className="w-12 shrink-0 text-[13px] text-muted">{t(`dashboard.usage_modality_${key}`)}</span>
                        <span className="h-1.5 min-w-4 flex-1 overflow-hidden rounded-full bg-border" aria-hidden="true">
                          <span
                            className="block h-full rounded-full"
                            style={{
                              width: `${Math.max(2, ((bucket?.tokens.total ?? 0) / modalityTokenMax) * 100)}%`,
                              background: key === 'image' ? 'var(--info)' : 'var(--fg)',
                            }}
                          />
                        </span>
                        <span className="shrink-0 text-[13px] tabular-nums">
                          <b className="font-semibold">{formatCompactNumber(bucket?.tokens.total ?? 0)}</b>
                          <i className="ml-1.5 not-italic text-faint">
                            {t('dashboard.usage_modality_requests', { count: (bucket?.requests ?? 0).toLocaleString() })}
                          </i>
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>

                {topUsageModels.length > 0 && (
                  <div className="mt-5">
                    <span className="text-[11px] font-medium uppercase tracking-wider text-faint">{t('dashboard.usage_top_models')}</span>
                    <ul className="mt-2 flex flex-wrap gap-1.5">
                      {topUsageModels.map((model) => (
                        <li key={model.name} title={model.name} className="rounded-full border border-border px-2.5 py-1 text-xs text-muted">
                          {model.name} <b className="font-semibold text-foreground">{formatCompactNumber(model.tokens)}</b>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </>
            )}
          </CardBody>
        </Card>
      </Section>

      {/* Traffic */}
      <Section eyebrow={t('dashboard.traffic_eyebrow')} title={t('dashboard.traffic_title')} description={t('dashboard.traffic_description', { window: windowLabel })}>
        <Card>
          <CardBody>
            <ThroughputChart traffic={traffic} />
          </CardBody>
        </Card>
      </Section>

      {/* Provider fleet */}
      <Section eyebrow={t('dashboard.fleet_eyebrow')} title={t('dashboard.fleet_title')} description={t('dashboard.fleet_description')}>
        <Card>
          {providers.length === 0 ? (
            <CardBody>
              <p className="py-6 text-center text-[13px] text-faint">{t('dashboard.fleet_empty')}</p>
            </CardBody>
          ) : (
            <ul className="divide-y divide-border">
              {providers.map((provider) => (
                <li key={provider.id} className="flex items-center gap-4 px-5 py-3">
                  <div className="min-w-0 w-44 shrink-0">
                    <span className="block truncate text-[13px] font-medium">{providerLabel(provider.id, unknownProviderLabel)}</span>
                    <span className="text-[11px] text-faint">{t('dashboard.fleet_credentials', { value: provider.credentials })}</span>
                  </div>
                  <Sparkline
                    points={provider.buckets.map((bucket) => bucket.success + bucket.failed)}
                    ariaLabel={t('dashboard.fleet_spark_label', { provider: providerLabel(provider.id, unknownProviderLabel) })}
                    className="hidden min-w-0 flex-1 sm:block"
                  />
                  <div className="w-20 shrink-0 text-right">
                    <span className="block text-[13px] font-semibold tabular-nums">{provider.total.toLocaleString()}</span>
                    <span className="text-[10px] text-faint">{t('dashboard.fleet_requests')}</span>
                  </div>
                  <div className="w-24 shrink-0">
                    <span className="block text-[13px] font-semibold tabular-nums">
                      {provider.successRate === null ? DASH : formatPercent(provider.successRate)}
                    </span>
                    <Meter value={provider.successRate} ariaLabel={t('dashboard.success_rate')} className="mt-1" />
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </Section>

      {/* Model catalog split */}
      <Section eyebrow={t('dashboard.models_eyebrow')} title={t('dashboard.models_title')} description={t('dashboard.models_description')}>
        <div className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader title={`${modelSplit.text === null ? DASH : modelSplit.text.toLocaleString()} ${t('dashboard.models_text_title')}`} description={t('dashboard.models_text_eyebrow')} />
            <CardBody>
              {modelSplit.textNames.length === 0 ? (
                <p className="py-4 text-center text-[13px] text-faint">{t('dashboard.models_empty')}</p>
              ) : (
                <ul className="flex max-h-48 flex-wrap gap-1.5 overflow-y-auto">
                  {modelSplit.textNames.map((name) => (
                    <li key={name} title={name} className="rounded-full border border-border px-2.5 py-1 font-mono text-xs text-muted">
                      {name}
                    </li>
                  ))}
                </ul>
              )}
            </CardBody>
          </Card>
          <Card>
            <CardHeader title={`${modelSplit.image === null ? DASH : modelSplit.image.toLocaleString()} ${t('dashboard.models_image_title')}`} description={t('dashboard.models_image_eyebrow')} />
            <CardBody>
              {modelSplit.imageNames.length === 0 ? (
                <p className="py-4 text-center text-[13px] text-faint">{t('dashboard.models_empty')}</p>
              ) : (
                <ul className="flex max-h-48 flex-wrap gap-1.5 overflow-y-auto">
                  {modelSplit.imageNames.map((name) => (
                    <li key={name} className="rounded-full border border-info/40 px-2.5 py-1 font-mono text-xs text-info">
                      {name}
                    </li>
                  ))}
                </ul>
              )}
            </CardBody>
          </Card>
        </div>
      </Section>

      {/* Health + runtime */}
      <div className="mb-8 grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title={t('dashboard.health_title')} description={t('dashboard.health_eyebrow')} />
          <CardBody>
            {!credentials || credentials.total === 0 ? (
              <p className="py-4 text-center text-[13px] text-faint">{t('dashboard.health_empty')}</p>
            ) : (
              <>
                <div className="flex h-1.5 overflow-hidden rounded-full">
                  {credentials.active > 0 && <span style={{ flexGrow: credentials.active, background: 'var(--success)' }} />}
                  {credentials.unavailable > 0 && <span style={{ flexGrow: credentials.unavailable, background: 'var(--warning)' }} />}
                  {credentials.disabled > 0 && <span style={{ flexGrow: credentials.disabled, background: 'var(--faint)' }} />}
                </div>
                <ul className="mt-3 flex flex-wrap gap-4 text-[13px] text-muted">
                  <li className="inline-flex items-center gap-1.5">
                    <i className="size-2 rounded-full" style={{ background: 'var(--success)' }} aria-hidden="true" />
                    {t('dashboard.health_active')} <b className="font-semibold text-foreground">{credentials.active.toLocaleString()}</b>
                  </li>
                  <li className="inline-flex items-center gap-1.5">
                    <i className="size-2 rounded-full" style={{ background: 'var(--warning)' }} aria-hidden="true" />
                    {t('dashboard.health_unavailable')} <b className="font-semibold text-foreground">{credentials.unavailable.toLocaleString()}</b>
                  </li>
                  <li className="inline-flex items-center gap-1.5">
                    <i className="size-2 rounded-full" style={{ background: 'var(--faint)' }} aria-hidden="true" />
                    {t('dashboard.health_disabled')} <b className="font-semibold text-foreground">{credentials.disabled.toLocaleString()}</b>
                  </li>
                </ul>
                <div className="mt-4">
                  <span className="text-[11px] font-medium uppercase tracking-wider text-faint">{t('dashboard.health_by_type')}</span>
                  <ul className="mt-2 flex flex-wrap gap-1.5">
                    {credentials.byType.map((entry) => (
                      <li key={entry.type} className="rounded-full border border-border px-2.5 py-1 text-xs text-muted">
                        {providerLabel(entry.type, unknownProviderLabel)} <b className="font-semibold text-foreground">{entry.count.toLocaleString()}</b>
                      </li>
                    ))}
                  </ul>
                </div>
                <Link to="/auth-files" className="mt-4 inline-block text-[13px] text-muted underline-offset-4 hover:text-foreground hover:underline">
                  {t('dashboard.health_link')} →
                </Link>
              </>
            )}
          </CardBody>
        </Card>

        <Card>
          <CardHeader title={t('dashboard.runtime_title')} description={t('dashboard.runtime_eyebrow')} />
          <CardBody>
            <dl className="flex flex-col divide-y divide-border/60">
              {runtimeRows.map((row) => (
                <div key={row.label} className="flex items-center justify-between gap-3 py-2">
                  <dt className="text-[13px] text-muted">{row.label}</dt>
                  <dd className={`truncate text-[13px] font-medium ${row.mono ? 'font-mono text-xs' : ''}`}>{row.value}</dd>
                </div>
              ))}
            </dl>
            {runtimeToggles.length > 0 && (
              <ul className="mt-3 flex flex-wrap gap-1.5">
                {runtimeToggles.map((toggle) => (
                  <li
                    key={toggle.label}
                    className={`rounded-full border px-2.5 py-1 text-xs ${toggle.on ? 'border-border text-muted' : 'border-border/50 text-faint line-through'}`}
                  >
                    {toggle.label}
                  </li>
                ))}
              </ul>
            )}
            <Link to="/config" className="mt-4 inline-block text-[13px] text-muted underline-offset-4 hover:text-foreground hover:underline">
              {t('dashboard.runtime_link')} →
            </Link>
          </CardBody>
        </Card>
      </div>
    </div>
  );
}
