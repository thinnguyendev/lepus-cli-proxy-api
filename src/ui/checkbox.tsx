import type { ReactNode } from 'react';

export interface SelectionCheckboxProps {
  checked: boolean;
  onChange: (value: boolean) => void;
  label?: ReactNode;
  ariaLabel?: string;
  title?: string;
  disabled?: boolean;
  className?: string;
  labelClassName?: string;
}

export function SelectionCheckbox({
  checked,
  onChange,
  label,
  ariaLabel,
  title,
  disabled = false,
  className = '',
  labelClassName = '',
}: SelectionCheckboxProps) {
  return (
    <label
      title={title}
      className={`inline-flex cursor-pointer items-center gap-2 text-[13px] ${disabled ? 'cursor-not-allowed opacity-50' : ''} ${className}`}
    >
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        aria-label={ariaLabel}
        onChange={(event) => onChange(event.target.checked)}
        className="size-3.5 accent-current"
      />
      {label && <span className={`text-muted ${labelClassName}`}>{label}</span>}
    </label>
  );
}
