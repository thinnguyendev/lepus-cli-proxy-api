import { useId, useMemo } from 'react';
import { buildSmoothLinePath, type CurvePoint } from './curve';

const VIEW_WIDTH = 100;
const VIEW_HEIGHT = 40;
const TOP_PADDING = 6;

interface LiveWireProps {
  points: number[];
  ariaLabel: string;
  className?: string;
}

export function LiveWire({ points, ariaLabel, className }: LiveWireProps) {
  const gradientId = useId();

  const geometry = useMemo(() => {
    const values = points.filter((value) => Number.isFinite(value));
    if (values.length < 2) return null;

    const max = Math.max(...values);
    const usableHeight = VIEW_HEIGHT - TOP_PADDING;
    const stepX = VIEW_WIDTH / (values.length - 1);

    const coordinates: CurvePoint[] = values.map((value, index) => ({
      x: index * stepX,
      y: VIEW_HEIGHT - (max > 0 ? value / max : 0) * usableHeight,
    }));

    const line = buildSmoothLinePath(coordinates, TOP_PADDING, VIEW_HEIGHT);
    const last = coordinates[coordinates.length - 1];
    const area = `${line} L${VIEW_WIDTH} ${VIEW_HEIGHT} L0 ${VIEW_HEIGHT} Z`;

    return { line, area, isFlat: max <= 0, lastYRatio: last.y / VIEW_HEIGHT };
  }, [points]);

  const idle = !geometry || geometry.isFlat;

  return (
    <div className={`relative h-10 w-full ${className ?? ''}`} style={{ '--wire-color': 'var(--fg)' } as React.CSSProperties}>
      {idle ? (
        <svg
          className="h-full w-full"
          viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
          preserveAspectRatio="none"
          role="img"
          aria-label={ariaLabel}
        >
          <path
            d={`M0 ${VIEW_HEIGHT - 1} L${VIEW_WIDTH} ${VIEW_HEIGHT - 1}`}
            pathLength={1}
            vectorEffect="non-scaling-stroke"
            fill="none"
            stroke="var(--border-strong)"
            strokeDasharray="0.02 0.04"
            strokeWidth={1}
          />
        </svg>
      ) : (
        <>
          <svg
            className="h-full w-full"
            viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
            preserveAspectRatio="none"
            role="img"
            aria-label={ariaLabel}
          >
            <defs>
              <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--wire-color)" stopOpacity="0.2" />
                <stop offset="100%" stopColor="var(--wire-color)" stopOpacity="0" />
              </linearGradient>
            </defs>
            <path d={geometry.area} fill={`url(#${gradientId})`} />
            <path
              d={geometry.line}
              pathLength={1}
              fill="none"
              stroke="var(--wire-color)"
              strokeWidth={1.5}
              vectorEffect="non-scaling-stroke"
            />
          </svg>
          <span
            className="absolute right-0 size-1.5 animate-pulse rounded-full"
            style={{ top: `${(geometry.lastYRatio * 100).toFixed(2)}%`, background: 'var(--fg)' }}
            aria-hidden="true"
          />
        </>
      )}
    </div>
  );
}
