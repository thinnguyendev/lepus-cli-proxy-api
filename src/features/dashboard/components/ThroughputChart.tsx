import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { formatPercent } from '@/utils/format';
import { TRAFFIC_BUCKET_MINUTES, type TrafficWindow } from '../types';
import { axisMax } from '../utils';

const TICK_COUNT = 5;

function bucketRangeLabel(time: string | undefined, index: number, count: number): string {
  if (time) return time;
  const minutesAgo = (count - index) * TRAFFIC_BUCKET_MINUTES;
  return `-${minutesAgo}m`;
}

function bucketStartLabel(time: string | undefined, index: number, count: number): string {
  if (!time) return bucketRangeLabel(time, index, count);
  const [start] = time.split('-');
  return start?.trim() || time;
}

interface ThroughputChartProps {
  traffic: TrafficWindow;
}

export function ThroughputChart({ traffic }: ThroughputChartProps) {
  const { t } = useTranslation();
  const [activeIndex, setActiveIndex] = useState<number | null>(null);

  const { buckets, totalSuccess, totalFailure, total, peakIndex, peakTotal } = traffic;
  const scaleMax = useMemo(() => axisMax(peakTotal, TICK_COUNT - 1), [peakTotal]);

  const ticks = useMemo(
    () =>
      Array.from({ length: TICK_COUNT }, (_, index) => {
        const ratio = 1 - index / (TICK_COUNT - 1);
        return { ratio, value: Math.round(scaleMax * ratio) };
      }),
    [scaleMax],
  );

  const xAxisTicks = useMemo(() => {
    if (buckets.length === 0) return [];
    const positions = [0, Math.floor((buckets.length - 1) / 2), buckets.length - 1];
    return Array.from(new Set(positions)).map((index) => ({
      index,
      label: bucketStartLabel(buckets[index]?.time, index, buckets.length),
    }));
  }, [buckets]);

  const summary = t('dashboard.traffic_chart_summary', {
    total,
    success: totalSuccess,
    failed: totalFailure,
    minutes: traffic.windowMinutes,
  });

  const activeBucket = activeIndex === null ? null : buckets[activeIndex];
  const activeTotal = activeBucket ? activeBucket.success + activeBucket.failed : 0;

  if (buckets.length === 0) {
    return (
      <div className="py-10 text-center">
        <p className="text-[13px] font-medium">{t('dashboard.traffic_unavailable')}</p>
        <p className="mt-1 text-xs text-muted">{t('dashboard.traffic_unavailable_hint')}</p>
      </div>
    );
  }

  return (
    <figure>
      <figcaption className="mb-4 flex flex-wrap items-center gap-4 text-[13px] text-muted">
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block size-2 rounded-full" style={{ background: 'var(--success)' }} aria-hidden="true" />
          {t('stats.success')}
          <b className="font-semibold text-foreground">{totalSuccess.toLocaleString()}</b>
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block size-2 rounded-full" style={{ background: 'var(--danger)' }} aria-hidden="true" />
          {t('stats.failure')}
          <b className="font-semibold text-foreground">{totalFailure.toLocaleString()}</b>
        </span>
      </figcaption>

      <div className="flex">
        <div className="relative mr-2 w-9 shrink-0" aria-hidden="true">
          {ticks.map((tick) => (
            <span
              key={tick.ratio}
              className="absolute right-0 -translate-y-1/2 text-[10px] text-faint"
              style={{ top: `${(1 - tick.ratio) * 100}%` }}
            >
              {tick.value.toLocaleString()}
            </span>
          ))}
        </div>

        <div className="relative h-44 min-w-0 flex-1">
          <div aria-hidden="true">
            {ticks.map((tick) => (
              <span
                key={tick.ratio}
                className="absolute left-0 right-0 border-t border-border/60"
                style={{ top: `${(1 - tick.ratio) * 100}%` }}
              />
            ))}
          </div>

          <div
            className="absolute inset-0 flex items-end gap-[2px]"
            role="img"
            aria-label={summary}
            onMouseLeave={() => setActiveIndex(null)}
          >
            {buckets.map((bucket, index) => {
              const bucketTotal = bucket.success + bucket.failed;
              const successHeight = (bucket.success / scaleMax) * 100;
              const failureHeight = (bucket.failed / scaleMax) * 100;

              return (
                <div
                  key={bucket.time ?? index}
                  className={`relative flex h-full min-w-1 flex-1 cursor-pointer flex-col-reverse items-stretch justify-start rounded-sm transition-opacity ${
                    activeIndex === index ? 'opacity-100' : 'opacity-80 hover:opacity-100'
                  }`}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => setActiveIndex((current) => (current === index ? null : index))}
                >
                  {index === peakIndex && peakTotal > 0 && (
                    <span
                      className="absolute left-1/2 -translate-x-1/2 text-[10px] font-medium text-muted"
                      style={{ bottom: `${Math.min(100, (bucketTotal / scaleMax) * 100)}%` }}
                    >
                      {peakTotal.toLocaleString()}
                    </span>
                  )}
                  {bucket.success > 0 && (
                    <span
                      className="w-full"
                      style={{ height: `${successHeight}%`, background: 'var(--success)', borderRadius: bucket.failed > 0 ? '0' : '2px 2px 0 0' }}
                    />
                  )}
                  {bucket.failed > 0 && (
                    <span
                      className="w-full rounded-t-sm"
                      style={{ height: `${failureHeight}%`, background: 'var(--danger)' }}
                    />
                  )}
                  {bucketTotal === 0 && <span className="h-px w-full bg-border-strong" />}
                </div>
              );
            })}
          </div>

          {total === 0 && (
            <p className="absolute inset-0 grid place-items-center text-[13px] text-faint">{t('status_bar.no_requests')}</p>
          )}

          {activeBucket && (
            <div
              className="absolute top-0 z-10 flex min-w-28 flex-col gap-1 rounded-lg border border-border bg-background px-3 py-2 text-[11px] shadow-lg"
              style={{
                left: `${((activeIndex! + 0.5) / buckets.length) * 100}%`,
                transform:
                  activeIndex! < buckets.length * 0.15
                    ? 'translateX(-12%)'
                    : activeIndex! > buckets.length * 0.85
                      ? 'translateX(-88%)'
                      : 'translateX(-50%)',
              }}
              role="status"
            >
              <span className="font-medium">{bucketRangeLabel(activeBucket.time, activeIndex!, buckets.length)}</span>
              <span className="inline-flex items-center gap-1.5 text-muted">
                <span className="inline-block size-1.5 rounded-full" style={{ background: 'var(--success)' }} aria-hidden="true" />
                {t('stats.success')}
                <b className="ml-auto text-foreground">{activeBucket.success.toLocaleString()}</b>
              </span>
              <span className="inline-flex items-center gap-1.5 text-muted">
                <span className="inline-block size-1.5 rounded-full" style={{ background: 'var(--danger)' }} aria-hidden="true" />
                {t('stats.failure')}
                <b className="ml-auto text-foreground">{activeBucket.failed.toLocaleString()}</b>
              </span>
              <span className="text-faint">
                {activeTotal > 0 ? formatPercent((activeBucket.success / activeTotal) * 100) : t('status_bar.no_requests')}
              </span>
            </div>
          )}
        </div>
      </div>

      <div className="relative ml-11 mt-1 h-4" aria-hidden="true">
        {xAxisTicks.map((tick) => (
          <span
            key={tick.index}
            className="absolute -translate-x-1/2 text-[10px] text-faint"
            style={{ left: `${((tick.index + 0.5) / buckets.length) * 100}%` }}
          >
            {tick.label}
          </span>
        ))}
      </div>

      <details className="mt-3">
        <summary className="cursor-pointer text-[13px] text-muted hover:text-foreground">{t('dashboard.traffic_table')}</summary>
        <div className="mt-2 overflow-x-auto">
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-border text-left text-xs text-faint">
                <th scope="col" className="py-2 pr-3 font-medium">{t('dashboard.traffic_table_window')}</th>
                <th scope="col" className="py-2 pr-3 font-medium">{t('stats.success')}</th>
                <th scope="col" className="py-2 pr-3 font-medium">{t('stats.failure')}</th>
                <th scope="col" className="py-2 font-medium">{t('dashboard.success_rate')}</th>
              </tr>
            </thead>
            <tbody>
              {buckets.map((bucket, index) => {
                const bucketTotal = bucket.success + bucket.failed;
                return (
                  <tr key={bucket.time ?? index} className="border-b border-border/50">
                    <th scope="row" className="py-1.5 pr-3 font-normal">{bucketRangeLabel(bucket.time, index, buckets.length)}</th>
                    <td className="py-1.5 pr-3">{bucket.success.toLocaleString()}</td>
                    <td className="py-1.5 pr-3">{bucket.failed.toLocaleString()}</td>
                    <td className="py-1.5">{bucketTotal > 0 ? formatPercent((bucket.success / bucketTotal) * 100) : '—'}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </details>
    </figure>
  );
}
