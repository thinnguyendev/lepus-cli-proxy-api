import { useState, type HTMLAttributes, type PropsWithChildren, type ReactNode } from 'react';

interface CollapsibleProps extends HTMLAttributes<HTMLDetailsElement> {
  label: ReactNode;
  hint?: ReactNode;
  defaultOpen?: boolean;
  open?: boolean;
  onToggle?: (event: React.SyntheticEvent<HTMLDetailsElement>) => void;
  flush?: boolean;
}

export function Collapsible({
  label,
  hint,
  defaultOpen = false,
  open,
  onToggle,
  flush,
  children,
  className,
  ...rest
}: PropsWithChildren<CollapsibleProps>) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen);
  const resolvedOpen = open ?? uncontrolledOpen;

  return (
    <details
      className={`rounded-lg border border-border bg-surface ${className ?? ''}`}
      open={resolvedOpen}
      onToggle={(event) => {
        if (open === undefined) {
          setUncontrolledOpen(event.currentTarget.open);
        }
        onToggle?.(event);
      }}
      {...rest}
    >
      <summary className="flex cursor-pointer select-none items-center justify-between gap-2 px-4 py-3 text-[13px] font-medium [&::-webkit-details-marker]:hidden">
        <span className="flex items-center gap-2">
          <span>{label}</span>
          {hint ? <span className="text-xs text-faint">{hint}</span> : null}
        </span>
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          aria-hidden
          className="size-4 text-faint transition-transform [[open]>&]:rotate-180"
        >
          <path d="m6 9 6 6 6-6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </summary>
      <div className={flush ? '' : 'border-t border-border px-4 py-3'}>{children}</div>
    </details>
  );
}
