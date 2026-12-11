import { useId, type InputHTMLAttributes, type ReactNode } from 'react';
import { GlassInput } from '@/components/liquid-glass/glass-input';

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  /** 渲染在标签正下方的小字行（如赞助跳转链接）。 */
  labelExtra?: ReactNode;
  /** 渲染在标签上方的占位行（用于与同排带 labelExtra 的字段保持输入框对齐）。 */
  topExtra?: ReactNode;
  hint?: ReactNode;
  error?: string;
  rightElement?: ReactNode;
}

/**
 * Legacy input API backed by the liquid-glass field. The surrounding form
 * markup (label, hint, error) is unchanged; only the field surface is glass.
 */
export function Input({
  label,
  labelExtra,
  topExtra,
  hint,
  error,
  rightElement,
  className = '',
  id,
  // Native `size` (characters) conflicts with the glass size scale; glass sizes own the look.
  size: _size,
  value,
  defaultValue,
  ...rest
}: InputProps) {
  // The glass field is text-only: widen legacy numeric/array values to strings.
  const textValue = value === undefined ? undefined : String(value);
  const textDefault = defaultValue === undefined ? undefined : String(defaultValue);
  const generatedId = useId();
  const inputId = id ?? generatedId;
  const hintId = hint ? `${inputId}-hint` : undefined;
  const errorId = error ? `${inputId}-error` : undefined;
  const describedBy =
    [rest['aria-describedby'], errorId, hintId].filter(Boolean).join(' ') || undefined;

  return (
    <div className="form-group">
      {topExtra}
      {label && <label htmlFor={inputId}>{label}</label>}
      {labelExtra}
      <GlassInput
        id={inputId}
        className={`w-full ${className}`.trim()}
        material="tinted"
        tint={0.9}
        clearable={false}
        shake={false}
        end={rightElement}
        value={textValue}
        defaultValue={textDefault}
        aria-invalid={Boolean(error) || rest['aria-invalid']}
        aria-describedby={describedBy}
        {...rest}
      />
      {hint && (
        <div id={hintId} className="hint">
          {hint}
        </div>
      )}
      {error && (
        <div id={errorId} className="error-box">
          {error}
        </div>
      )}
    </div>
  );
}
