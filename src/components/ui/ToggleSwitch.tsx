import type { ReactNode } from 'react';
import { Switch } from '@/components/liquid-glass/controls/Switch';

interface ToggleSwitchProps {
  checked: boolean;
  onChange: (value: boolean) => void;
  label?: ReactNode;
  ariaLabel?: string;
  disabled?: boolean;
  labelPosition?: 'left' | 'right';
}

/**
 * Legacy toggle API backed by the liquid-glass Switch. String labels are
 * handed to the control; rich labels render beside it as before.
 */
export function ToggleSwitch({
  checked,
  onChange,
  label,
  ariaLabel,
  disabled = false,
  labelPosition = 'right',
}: ToggleSwitchProps) {
  const labelText = typeof label === 'string' ? label : undefined;
  const control = (
    <Switch
      checked={checked}
      onChange={onChange}
      label={labelText ?? ariaLabel ?? ''}
      labelSide={labelPosition === 'left' ? 'left' : 'right'}
      disabled={disabled}
      size="md"
    />
  );

  if (!label || labelText) {
    return control;
  }

  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
      {labelPosition === 'left' && <span>{label}</span>}
      {control}
      {labelPosition !== 'left' && <span>{label}</span>}
    </span>
  );
}
