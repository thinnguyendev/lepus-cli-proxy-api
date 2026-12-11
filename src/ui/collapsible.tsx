import { useState, type PropsWithChildren, type ReactNode } from 'react';
import {
  GlassAccordion,
  GlassAccordionContent,
  GlassAccordionItem,
  GlassAccordionTrigger,
} from '@/components/liquid-glass/glass-accordion';

const ITEM_VALUE = 'collapsible-item';

interface CollapsibleProps {
  label: ReactNode;
  hint?: ReactNode;
  defaultOpen?: boolean;
  open?: boolean;
  /** Receives the next open state (the legacy `SyntheticEvent` form is gone). */
  onToggle?: (open: boolean) => void;
  flush?: boolean;
  className?: string;
  id?: string;
}

/** Glass accordion tile standing in for the legacy <details> collapsible. Legacy props intact. */
export function Collapsible({
  label,
  hint,
  defaultOpen = false,
  open,
  onToggle,
  flush,
  children,
  className,
  id,
}: PropsWithChildren<CollapsibleProps>) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen);
  const resolvedOpen = open ?? uncontrolledOpen;

  return (
    <GlassAccordion
      id={id}
      variant="tiles"
      collapsible
      value={resolvedOpen ? [ITEM_VALUE] : []}
      onValueChange={(value) => {
        const next = value.includes(ITEM_VALUE);
        if (open === undefined) {
          setUncontrolledOpen(next);
        }
        onToggle?.(next);
      }}
      className={className}
    >
      <GlassAccordionItem value={ITEM_VALUE}>
        <GlassAccordionTrigger>
          <span className="flex items-center gap-2 text-[13px] font-medium">
            <span>{label}</span>
            {hint ? <span className="text-xs text-faint">{hint}</span> : null}
          </span>
        </GlassAccordionTrigger>
        <GlassAccordionContent className={flush ? 'p-0!' : undefined}>
          {children}
        </GlassAccordionContent>
      </GlassAccordionItem>
    </GlassAccordion>
  );
}
