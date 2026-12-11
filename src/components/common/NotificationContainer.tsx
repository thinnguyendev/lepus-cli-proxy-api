import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { useTranslation } from 'react-i18next';
import { useNotificationStore } from '@/stores';
import { NOTIFICATION_DURATION_MS } from '@/utils/constants';
import type { Notification } from '@/types';
import { createNotificationTimer } from './notificationTimer';

interface AnimatedNotification extends Notification {
  isExiting?: boolean;
}

const EXIT_DURATION_MS = 160;

const typeStyles: Record<Notification['type'], string> = {
  success: 'border-success/40 text-success',
  info: 'border-info/40 text-info',
  warning: 'border-warning/40 text-warning',
  error: 'border-danger/40 text-danger',
};

const typeIcons: Record<Notification['type'], React.ReactNode> = {
  success: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-[18px]" aria-hidden>
      <circle cx="12" cy="12" r="9" />
      <path d="m8.5 12.5 2.5 2.5 5-5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  ),
  info: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-[18px]" aria-hidden>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 8h.01M12 11v5" strokeLinecap="round" />
    </svg>
  ),
  warning: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-[18px]" aria-hidden>
      <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" strokeLinejoin="round" />
      <path d="M12 9v4M12 17h.01" strokeLinecap="round" />
    </svg>
  ),
  error: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-[18px]" aria-hidden>
      <circle cx="12" cy="12" r="9" />
      <path d="m9 9 6 6M15 9l-6 6" strokeLinecap="round" />
    </svg>
  ),
};

function NotificationCard({
  notification,
  onExited,
  returnFocusRef,
}: {
  notification: AnimatedNotification;
  onExited: (id: string) => void;
  returnFocusRef: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const removeNotification = useNotificationStore((state) => state.removeNotification);
  const timerRef = useRef<ReturnType<typeof createNotificationTimer> | null>(null);
  const cardRef = useRef<HTMLDivElement>(null);
  const { id, type, message, duration = NOTIFICATION_DURATION_MS, isExiting } = notification;

  useEffect(() => {
    if (isExiting) {
      const exitTimer = setTimeout(() => onExited(id), EXIT_DURATION_MS);
      return () => clearTimeout(exitTimer);
    }
    const timer = createNotificationTimer(duration, () => removeNotification(id));
    timerRef.current = timer;
    const syncVisibility = () => timer.setPaused('hidden', document.hidden);
    syncVisibility();
    timer.setPaused('focus', Boolean(cardRef.current?.contains(document.activeElement)));
    timer.setPaused('hover', Boolean(cardRef.current?.matches(':hover')));
    document.addEventListener('visibilitychange', syncVisibility);
    return () => {
      document.removeEventListener('visibilitychange', syncVisibility);
      timer.dispose();
      timerRef.current = null;
    };
  }, [duration, id, isExiting, onExited, removeNotification]);

  const dismiss = (skipAnimation = false) => {
    const card = cardRef.current;
    if (card?.contains(document.activeElement)) {
      const buttons = Array.from(
        card.parentElement?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [],
      );
      const index = buttons.indexOf(card.querySelector('button')!);
      const target = buttons[index + 1] ?? buttons[index - 1] ?? returnFocusRef.current;
      if (target?.isConnected) target.focus({ preventScroll: true });
    }
    removeNotification(id);
    if (skipAnimation) onExited(id);
  };

  return (
    <div
      ref={cardRef}
      className={`pointer-events-auto flex items-start gap-2.5 rounded-xl border bg-background px-4 py-3 shadow-lg transition-all duration-150 ${typeStyles[type]} ${
        isExiting ? 'translate-x-4 opacity-0' : 'translate-x-0 opacity-100'
      }`}
      aria-hidden={isExiting || undefined}
      inert={isExiting || undefined}
      onPointerEnter={(event) => {
        if (event.pointerType !== 'touch') timerRef.current?.setPaused('hover', true);
      }}
      onPointerLeave={() => timerRef.current?.setPaused('hover', false)}
      onFocusCapture={() => timerRef.current?.setPaused('focus', true)}
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) timerRef.current?.setPaused('focus', false);
      }}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return;
        event.stopPropagation();
        dismiss(true);
      }}
    >
      <span className="mt-0.5 shrink-0" aria-hidden="true">
        {typeIcons[type]}
      </span>
      <div className="min-w-0 flex-1 text-[13px] text-foreground" role={type === 'error' ? 'alert' : 'status'} aria-atomic="true">
        <span className="sr-only">{t(`notification.type_${type}`)}: </span>
        {message}
      </div>
      <button
        type="button"
        onClick={(event) => dismiss(event.detail === 0)}
        disabled={isExiting}
        aria-label={t('common.close')}
        className="shrink-0 rounded-md p-0.5 text-muted transition-colors hover:bg-hover hover:text-foreground"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-4" aria-hidden>
          <path d="M18 6 6 18M6 6l12 12" strokeLinecap="round" />
        </svg>
      </button>
    </div>
  );
}

export function NotificationContainer() {
  const { t } = useTranslation();
  const notifications = useNotificationStore((state) => state.notifications);
  const [rendered, setRendered] = useState<AnimatedNotification[]>(notifications);
  const returnFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    setRendered((previous) => {
      const current = new Map(notifications.map((notification) => [notification.id, notification]));
      const previousIds = new Set(previous.map((notification) => notification.id));
      return [
        ...previous.map((notification) =>
          current.has(notification.id) ? current.get(notification.id)! : { ...notification, isExiting: true },
        ),
        ...notifications.filter((notification) => !previousIds.has(notification.id)),
      ];
    });
  }, [notifications]);

  const handleExited = useCallback((id: string) => {
    setRendered((previous) => previous.filter((notification) => notification.id !== id));
  }, []);

  return (
    <section
      className="pointer-events-none fixed right-4 top-4 z-[60] flex w-full max-w-sm flex-col gap-2"
      aria-label={t('notification.region_label')}
      onFocusCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          returnFocusRef.current = event.relatedTarget instanceof HTMLElement ? event.relatedTarget : null;
        }
      }}
    >
      {rendered.map((notification) => (
        <NotificationCard key={notification.id} notification={notification} onExited={handleExited} returnFocusRef={returnFocusRef} />
      ))}
    </section>
  );
}
