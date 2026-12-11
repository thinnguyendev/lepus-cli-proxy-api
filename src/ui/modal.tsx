import { useEffect, useId, type PropsWithChildren, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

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
  const titleId = useId();

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !closeDisabled) onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open, onClose, closeDisabled]);

  if (!open) return null;

  const widthStyle =
    typeof width === 'number'
      ? { maxWidth: `${width}px` }
      : width === 'sm'
        ? { maxWidth: '24rem' }
        : width === 'lg'
          ? { maxWidth: '42rem' }
          : width === 'md'
            ? { maxWidth: '32rem' }
            : { maxWidth: width };

  return createPortal(
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4"
      role="presentation"
      onClick={(event) => {
        if (event.target === event.currentTarget && !closeDisabled) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        className={`w-full rounded-xl border border-border bg-background shadow-2xl ${className}`}
        style={widthStyle}
      >
        {title && (
          <header className="flex items-center justify-between gap-3 border-b border-border px-5 py-4">
            <h2 id={titleId} className="text-[15px] font-semibold">
              {title}
            </h2>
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
        <div className="max-h-[70vh] overflow-y-auto px-5 py-4">{children}</div>
        {footer && <footer className="flex justify-end gap-2 border-t border-border px-5 py-3">{footer}</footer>}
      </div>
    </div>,
    document.body,
  );
}
