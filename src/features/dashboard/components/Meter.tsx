import { toneForSuccessRate, type MeterTone } from '../utils';

const TONE_COLORS: Record<MeterTone, string> = {
  good: 'var(--success)',
  warning: 'var(--warning)',
  critical: 'var(--danger)',
  idle: 'var(--faint)',
};

interface MeterProps {
  /** 0–100；null 表示窗口内无请求 */
  value: number | null;
  tone?: MeterTone;
  ariaLabel: string;
  className?: string;
}

export function Meter({ value, tone, ariaLabel, className }: MeterProps) {
  const resolvedTone = tone ?? toneForSuccessRate(value);
  const clamped = value === null ? 0 : Math.max(0, Math.min(100, value));
  const color = TONE_COLORS[resolvedTone];

  return (
    <div
      className={`h-1 w-full overflow-hidden rounded-full bg-border ${className ?? ''}`}
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={value === null ? undefined : Math.round(clamped)}
      aria-label={ariaLabel}
    >
      <div className="h-full rounded-full" style={{ width: `${clamped}%`, background: color }} />
    </div>
  );
}
