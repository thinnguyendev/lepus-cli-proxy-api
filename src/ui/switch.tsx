import type { ReactNode } from 'react';
import { Switch as GlassSwitch } from '@/components/liquid-glass/controls/Switch';
import { useThemeStore } from '@/stores';

export interface ToggleSwitchProps {
  checked: boolean;
  onChange: (value: boolean) => void;
  label?: ReactNode;
  ariaLabel?: string;
  disabled?: boolean;
  labelPosition?: 'left' | 'right';
  size?: 'sm' | 'md' | 'lg';
}

/** Glass switch, monochrome track (near-black light / near-white dark). Legacy props intact. */
export function ToggleSwitch({
  checked,
  onChange,
  label,
  ariaLabel,
  disabled = false,
  labelPosition = 'right',
  size = 'sm',
}: ToggleSwitchProps) {
  const resolvedTheme = useThemeStore((state) => state.resolvedTheme);
  const color = resolvedTheme === 'dark' ? '#fafafa' : '#18181b';
  const control = (
    <GlassSwitch
      checked={checked}
      onChange={onChange}
      disabled={disabled}
      size={size}
      color={color}
      label={typeof label === 'string' ? label : (ariaLabel ?? '')}
      labelSide={labelPosition}
    />
  );
  if (label && typeof label !== 'string') {
    return (
      <span className="inline-flex items-center gap-2">
        {labelPosition === 'left' && <span className="text-[13px]">{label}</span>}
        {control}
        {labelPosition === 'right' && <span className="text-[13px]">{label}</span>}
      </span>
    );
  }
  return control;
}

export { ToggleSwitch as Switch };
