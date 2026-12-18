import {
  forwardRef,
  useId,
  type ChangeEvent,
  type InputHTMLAttributes,
  type ReactNode,
} from 'react';
import { GlassInput } from '@/components/liquid-glass/glass-input';

// Flat fields: drop the glass drop shadow (WebGL optics) and the pre-WebGL fallback shadow.
const FLAT_OPTICS = { shadow: 0 };

export interface InputProps extends Omit<
  InputHTMLAttributes<HTMLInputElement>,
  'size' | 'onChange' | 'value' | 'defaultValue'
> {
  value?: string | number;
  defaultValue?: string;
  onChange?: (event: ChangeEvent<HTMLInputElement>) => void;
  onValueChange?: (value: string) => void;
  size?: 'sm' | 'md' | 'lg';
  /** Glass adornments. */
  start?: ReactNode;
  end?: ReactNode;
  invalid?: boolean;
  clearable?: boolean;
  clearLabel?: string;
  /** Legacy markup API: rendered around the field exactly as before. */
  label?: string;
  labelExtra?: ReactNode;
  labelSpacer?: boolean;
  hint?: ReactNode;
  error?: string;
  rightElement?: ReactNode;
}

export const Input = forwardRef<HTMLInputElement, InputProps>(function Input(
  {
    value,
    size = 'md',
    start,
    end,
    invalid,
    clearable = false,
    clearLabel,
    label,
    labelExtra,
    labelSpacer,
    hint,
    error,
    rightElement,
    onValueChange,
    className = '',
    id,
    ...rest
  },
  ref
) {
  const autoId = useId();
  const inputId = id ?? autoId;
  const field = (
    <GlassInput
      ref={ref}
      id={inputId}
      size={size}
      start={start}
      end={rightElement ?? end}
      clearable={clearable}
      clearLabel={clearLabel}
      value={value === undefined ? undefined : String(value)}
      onValueChange={onValueChange}
      aria-invalid={invalid || Boolean(error) || undefined}
      optics={FLAT_OPTICS}
      className={`w-full shadow-none! ${className}`}
      {...rest}
    />
  );

  if (!label && !hint && !error && !labelSpacer) return field;

  return (
    <div className="flex w-full flex-col gap-1.5">
      {labelSpacer && !label ? (
        <span className="invisible text-[13px] leading-5" aria-hidden="true">
          &nbsp;
        </span>
      ) : null}
      {label && (
        <div className="flex items-center justify-between gap-2">
          <label htmlFor={inputId} className="text-[13px] font-medium text-foreground">
            {label}
          </label>
          {labelExtra}
        </div>
      )}
      {field}
      {error ? (
        <p className="text-xs text-danger" role="alert">
          {error}
        </p>
      ) : hint ? (
        <p className="text-xs text-faint">{hint}</p>
      ) : null}
    </div>
  );
});

export function SearchInput(props: InputProps) {
  return (
    <Input
      type="search"
      clearable
      start={
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden>
          <circle cx="11" cy="11" r="7" />
          <path d="m21 21-4.3-4.3" strokeLinecap="round" />
        </svg>
      }
      {...props}
    />
  );
}

export interface FieldProps {
  label?: string;
  htmlFor?: string;
  hint?: string;
  error?: string;
  required?: boolean;
  children: ReactNode;
  className?: string;
}

export function Field({
  label,
  htmlFor,
  hint,
  error,
  required,
  children,
  className = '',
}: FieldProps) {
  return (
    <div className={`flex flex-col gap-1.5 ${className}`}>
      {label && (
        <label htmlFor={htmlFor} className="text-[13px] font-medium text-foreground">
          {label}
          {required && <span className="text-danger"> *</span>}
        </label>
      )}
      {children}
      {error ? (
        <p className="text-xs text-danger">{error}</p>
      ) : hint ? (
        <p className="text-xs text-faint">{hint}</p>
      ) : null}
    </div>
  );
}
