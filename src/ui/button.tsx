import type { ButtonHTMLAttributes, MouseEvent, PropsWithChildren } from 'react';
import { GlassButton } from '@/components/liquid-glass';

export type ButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger';
export type ButtonSize = 'sm' | 'md' | 'lg';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
  loading?: boolean;
}

const variantClasses: Record<ButtonVariant, string> = {
  primary: 'bg-primary text-primary-foreground font-medium',
  secondary: 'bg-hover text-foreground border border-border',
  outline: 'text-foreground',
  ghost: 'text-muted',
  danger: 'bg-danger text-white font-medium',
};

/** Glass-backed button. Legacy props (`variant`, `size`, `loading`, `fullWidth`) intact. */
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
  const tinted = variant === 'primary' || variant === 'secondary' || variant === 'danger';
  return (
    <GlassButton
      type={rest.type ?? 'button'}
      size={size}
      material={tinted ? 'tinted' : 'clear'}
      icon={
        loading ? (
          <span className="inline-block size-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
        ) : undefined
      }
      disabled={disabled || loading}
      className={`${variantClasses[variant]} ${fullWidth ? 'w-full' : ''} ${className}`}
      onClick={(event) => {
        if (!loading && !disabled) {
          onClick?.(event as unknown as MouseEvent<HTMLButtonElement>);
        }
      }}
      {...rest}
    >
      {children}
    </GlassButton>
  );
}
