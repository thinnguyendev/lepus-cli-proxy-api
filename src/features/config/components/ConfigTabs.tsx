import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { GlassTabs } from '@/components/liquid-glass/glass-tabs';
import { prefersReducedMotion } from '@/hooks/motion';
import { CONFIG_TAB_ICONS, CONFIG_TAB_IDS, type ConfigTabId } from '../constants';
import styles from './ConfigTabs.module.scss';

export type ConfigTabsProps = {
  active: ConfigTabId;
  /** Validation error count per tab (from uiState.countSectionErrors); values >0 show a failure badge. */
  errorCounts: Partial<Record<ConfigTabId, number>>;
  /** Tabs with unsaved changes (from uiState.resolveDirtyTabs), shown with an amber dirty dot. */
  dirtyTabs: ReadonlySet<ConfigTabId>;
  disabled?: boolean;
  onChange: (id: ConfigTabId) => void;
};

/** Section tabs built on the glass segmented control, with error badges and dirty dots. */
export function ConfigTabs({
  active,
  errorCounts,
  dirtyTabs,
  disabled = false,
  onChange,
}: ConfigTabsProps) {
  const { t } = useTranslation();
  const listRef = useRef<HTMLDivElement | null>(null);

  // Keep the active item visible when the strip scrolls horizontally on narrow screens.
  useEffect(() => {
    const scroller = listRef.current;
    const activeItem = scroller?.querySelector<HTMLElement>('[aria-checked="true"]');
    if (!scroller || !activeItem) return;
    if (scroller.scrollWidth <= scroller.clientWidth) return;
    activeItem.scrollIntoView({
      behavior: prefersReducedMotion() ? 'auto' : 'smooth',
      block: 'nearest',
      inline: 'center',
    });
  }, [active]);

  const options = CONFIG_TAB_IDS.map((id) => {
    const Icon = CONFIG_TAB_ICONS[id];
    const errorCount = errorCounts[id] ?? 0;
    const isDirty = dirtyTabs.has(id);
    const tabLabel = t(`config_management.visual.sections.${id}.title`);
    const accessibleLabel = [
      tabLabel,
      errorCount > 0 ? t('config_management.meta_errors', { count: errorCount }) : null,
      isDirty ? t('config_management.status_dirty_short') : null,
    ]
      .filter(Boolean)
      .join(', ');

    return {
      value: id,
      icon: <Icon size={15} />,
      label: (
        <span className={styles.tabLabel}>
          <span>{tabLabel}</span>
          {errorCount > 0 ? (
            <span className={styles.tabBadge} aria-hidden="true">
              {errorCount}
            </span>
          ) : null}
          {isDirty ? <span className={styles.tabDirtyDot} aria-hidden="true" /> : null}
        </span>
      ),
      'aria-label': accessibleLabel,
    };
  });

  return (
    <div
      className={`${styles.tabs} ${disabled ? 'pointer-events-none opacity-50' : ''}`}
      aria-disabled={disabled || undefined}
      ref={listRef}
    >
      <GlassTabs
        aria-label={t('config_management.title')}
        options={options}
        value={active}
        onValueChange={(id) => {
          if (!disabled) onChange(id);
        }}
        size="sm"
        className="max-w-max"
      />
    </div>
  );
}
