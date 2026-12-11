import type { CSSProperties, HTMLAttributes } from 'react';

interface SkeletonProps extends HTMLAttributes<HTMLDivElement> {
  width?: number | string;
  height?: number | string;
  rounded?: number | string;
}

export function Skeleton({ width, height, rounded, className, style, ...rest }: SkeletonProps) {
  const merged: CSSProperties = {
    ...style,
    width: width ?? style?.width,
    height: height ?? style?.height,
    borderRadius: rounded ?? style?.borderRadius,
  };
  return (
    <div
      className={`animate-pulse bg-hover ${className ?? ''}`}
      style={merged}
      aria-hidden="true"
      {...rest}
    />
  );
}

export function LoadingSpinner({ size = 20, className = '' }: { size?: number; className?: string }) {
  return (
    <div
      role="status"
      aria-live="polite"
      className={`inline-block animate-spin rounded-full border-foreground/25 border-t-foreground ${className}`}
      style={{ width: size, height: size, borderWidth: size / 7, borderStyle: 'solid' }}
    />
  );
}
