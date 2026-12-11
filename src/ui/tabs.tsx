import type { ReactNode } from 'react';
import { GlassTabs } from '@/components/liquid-glass/glass-tabs';

export interface TabOption<T extends string> {
  value: T;
  label: ReactNode;
  icon?: ReactNode;
  'aria-label'?: string;
}

export interface TabsProps<T extends string> {
  options: readonly TabOption<T>[];
  value: T;
  onChange: (value: T) => void;
  'aria-label': string;
  size?: 'sm' | 'md' | 'lg';
  className?: string;
}

export function Tabs<T extends string>({ options, value, onChange, size = 'md', className = '', ...rest }: TabsProps<T>) {
  return (
    <GlassTabs
      options={options}
      value={value}
      onValueChange={onChange}
      size={size}
      className={className}
      {...rest}
    />
  );
}
