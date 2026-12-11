import type { CSSProperties, PropsWithChildren, ReactNode } from 'react';
import {
  GlassDialog,
  GlassDialogContent,
  GlassDialogTitle,
} from '@/components/liquid-glass/glass-dialog';

export interface ModalProps {
  open: boolean;
  onClose: () => void;
  title?: ReactNode;
  footer?: ReactNode;
  /** Legacy numeric width (px) or a size token. */
  width?: number | string | 'sm' | 'md' | 'lg';
  className?: string;
  closeDisabled?: boolean;
  children?: ReactNode;
}

/** Glass-backed dialog pane. Legacy props (`width`, `footer`, `closeDisabled`) intact. */
export function Modal({
  open,
  onClose,
  title,
  footer,
  width = 'md',
  className = '',
  closeDisabled = false,
  children,
}: PropsWithChildren<ModalProps>) {
  const maxWidth =
    typeof width === 'number'
      ? `${width}px`
      : width === 'sm'
        ? '24rem'
        : width === 'lg'
          ? '42rem'
          : width === 'md'
            ? '32rem'
            : width;

  // The pane's baked width is a class; an inline style beats it regardless of CSS order.
  const widthStyle: CSSProperties = { width: `min(${maxWidth}, calc(100% - 2rem))` };

  return (
    <GlassDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      dismissible={!closeDisabled}
      closeOnOutsidePress={!closeDisabled}
    >
      <GlassDialogContent className={className} style={widthStyle}>
        {title && (
          <header className="flex items-center justify-between gap-3">
            <GlassDialogTitle>{title}</GlassDialogTitle>
            <button
              type="button"
              onClick={() => {
                if (!closeDisabled) onClose();
              }}
              disabled={closeDisabled}
              aria-label="Close"
              className="rounded-md p-1 text-muted transition-colors hover:bg-hover hover:text-foreground disabled:opacity-40"
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-4" aria-hidden>
                <path d="M18 6 6 18M6 6l12 12" strokeLinecap="round" />
              </svg>
            </button>
          </header>
        )}
        <div className="max-h-[70vh] overflow-y-auto">{children}</div>
        {footer && <footer className="flex flex-wrap justify-end gap-2">{footer}</footer>}
      </GlassDialogContent>
    </GlassDialog>
  );
}
