import { forwardRef } from 'react';

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectProps {
  value: string;
  options: ReadonlyArray<SelectOption>;
  onChange: (value: string) => void;
  placeholder?: string;
  ariaLabel?: string;
  ariaLabelledBy?: string;
  ariaDescribedBy?: string;
  invalid?: boolean;
  fullWidth?: boolean;
  size?: 'sm' | 'md';
  className?: string;
  disabled?: boolean;
  id?: string;
}

const heights = { sm: 'h-8 text-xs', md: 'h-9 text-[13px]' };

/** Monochrome native select — compact enough for dense filter bars. */
export const Select = forwardRef<HTMLSelectElement, SelectProps>(function Select(
  {
    value,
    options,
    onChange,
    placeholder,
    ariaLabel,
    ariaLabelledBy,
    ariaDescribedBy,
    invalid,
    fullWidth = true,
    size = 'md',
    className = '',
    disabled,
    id,
  },
  ref,
) {
  return (
    <span className={`relative inline-flex items-center ${fullWidth ? 'w-full' : ''}`}>
      <select
        ref={ref}
        id={id}
        value={value}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-describedby={ariaDescribedBy}
        onChange={(event) => onChange(event.target.value)}
        className={`appearance-none rounded-lg border bg-surface pl-3 pr-8 text-foreground transition-colors hover:border-border-strong disabled:cursor-not-allowed disabled:opacity-50 ${heights[size]} ${
          invalid ? 'border-danger' : 'border-border'
        } ${fullWidth ? 'w-full' : ''} ${className}`}
      >
        {placeholder !== undefined && (
          <option value="" disabled>
            {placeholder}
          </option>
        )}
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        aria-hidden
        className="pointer-events-none absolute right-2.5 size-3.5 text-faint"
      >
        <path d="m6 9 6 6 6-6" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </span>
  );
});
