import type { ReactNode } from 'react';
import { Checkbox as GlassCheckbox } from '@/components/liquid-glass/controls/Checkbox';
import { useThemeStore } from '@/stores';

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

/** Glass checkbox, monochrome fill (near-black light / near-white dark). Legacy props intact. */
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
  const resolvedTheme = useThemeStore((state) => state.resolvedTheme);
  const color = resolvedTheme === 'dark' ? '#fafafa' : '#18181b';
  const glassControl = (
    <GlassCheckbox
      checked={checked}
      onChange={onChange}
      disabled={disabled}
      size="sm"
      color={color}
      label={typeof label === 'string' ? label : (ariaLabel ?? '')}
    />
  );
  const control =
    typeof label === 'string' ? (
      glassControl
    ) : (
      <span className="inline-flex [&_label]:sr-only!">{glassControl}</span>
    );
  return (
    <span
      title={title}
      className={`inline-flex items-center gap-2 ${disabled ? 'cursor-not-allowed opacity-50' : ''} ${className}`}
    >
      {control}
      {label && typeof label !== 'string' && (
        <span
          className={`text-muted cursor-pointer text-[13px] ${labelClassName}`}
          onClick={() => {
            if (!disabled) onChange(!checked);
          }}
        >
          {label}
        </span>
      )}
    </span>
  );
}
