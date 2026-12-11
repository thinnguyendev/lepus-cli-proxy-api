import type { ButtonHTMLAttributes, MouseEvent, PropsWithChildren } from 'react';
import { GlassButton } from '@/components/liquid-glass';

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
type ButtonSize = 'md' | 'sm';

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
  loading?: boolean;
}

// Variant → monochrome glass treatments; semantic red stays for danger.
const variantClasses: Record<ButtonVariant, string> = {
  primary: 'bg-neutral-900 text-white dark:bg-neutral-100 dark:text-neutral-900',
  secondary: 'bg-neutral-200 text-neutral-900 dark:bg-neutral-700 dark:text-neutral-100',
  danger: 'bg-red-600 text-white dark:bg-red-500',
  ghost: '',
};

/**
 * Legacy button API backed by the liquid-glass engine. Pages keep their
 * existing props; the glass renderer draws the surface underneath.
 */
export function Button({
  children,
  variant = 'primary',
  size = 'md',
  fullWidth = false,
  loading = false,
  className = '',
  disabled,
  onClick,
  ...rest
}: PropsWithChildren<ButtonProps>) {
  const classes = [
    variantClasses[variant],
    fullWidth ? 'w-full' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <GlassButton
      material={variant === 'ghost' ? 'clear' : 'tinted'}
      size={size}
      className={classes}
      disabled={disabled || loading}
      // UI SDK types the event as HTMLElement; the host is always a button here.
      onClick={(event) => onClick?.(event as MouseEvent<HTMLButtonElement>)}
      {...rest}
    >
      {loading && <span className="loading-spinner" aria-hidden="true" />}
      {children}
    </GlassButton>
  );
}
