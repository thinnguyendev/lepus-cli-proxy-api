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

/** Glass switch, monochrome track. Dark uses a smoky track so the white glass knob stays visible. */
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
  const color = resolvedTheme === 'dark' ? '#52525b' : '#18181b';
  // The vendored switch fades to opacity-40 when disabled; on the monochrome theme that reads
  // as nearly invisible. It accepts no className, so override through the wrapper (`!` wins).
  const glassControl = (
    <span className="inline-flex [&_button]:disabled:opacity-60!">
      <GlassSwitch
        checked={checked}
        onChange={onChange}
        disabled={disabled}
        size={size}
        color={color}
        label={typeof label === 'string' ? label : (ariaLabel ?? '')}
        labelSide={labelPosition}
      />
    </span>
  );
  const control =
    typeof label === 'string' ? (
      glassControl
    ) : (
      <span className="inline-flex [&_label]:sr-only!">{glassControl}</span>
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
