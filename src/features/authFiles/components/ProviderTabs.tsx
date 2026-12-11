import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFilterAll } from '@/components/ui/icons';
import { Tabs } from '@/ui/tabs';
import {
  getAuthFileIcon,
  getThemeSurfaceIconBackground,
  getTypeLabel,
  isThemeSurfaceIconProvider,
  type ResolvedTheme,
} from '@/features/authFiles/constants';
import { scrollProviderTabs } from './providerTabsWheel';
import styles from './ProviderTabs.module.scss';

export type ProviderTabsProps = {
  types: string[];
  counts: Record<string, number>;
  active: string;
  resolvedTheme: ResolvedTheme;
  onChange: (type: string) => void;
};

/**
 * Provider filter tabs backed by GlassTabs. Brand colors stay on the icons only;
 * the glass lens carries the active state.
 */
export function ProviderTabs({
  types,
  counts,
  active,
  resolvedTheme,
  onChange,
}: ProviderTabsProps) {
  const { t } = useTranslation();
  const tabsRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const strip = tabsRef.current;
    if (!strip) return;
    const onWheel = (event: WheelEvent) => scrollProviderTabs(strip, event);
    // React delegates wheel events passively; use a local listener to prevent page scrolling.
    strip.addEventListener('wheel', onWheel, { passive: false });
    return () => strip.removeEventListener('wheel', onWheel);
  }, []);

  const options = types.map((type) => {
    const label = type === 'all' ? t('auth_files.filter_all') : getTypeLabel(t, type);
    const iconSrc = type === 'all' ? null : getAuthFileIcon(type, resolvedTheme);
    const icon =
      type === 'all' ? (
        <IconFilterAll className={styles.tabGlyph} size={15} />
      ) : (
        <span
          className={styles.tabIconWrap}
          style={
            isThemeSurfaceIconProvider(type)
              ? { background: getThemeSurfaceIconBackground(resolvedTheme) }
              : undefined
          }
        >
          {iconSrc ? (
            <img src={iconSrc} alt="" className={styles.tabIcon} />
          ) : (
            <span className={styles.tabIconFallback}>{label.slice(0, 1).toUpperCase()}</span>
          )}
        </span>
      );
    return {
      value: type,
      icon,
      label: (
        <span className="flex items-center gap-1.5">
          <span className={styles.tabLabel}>{label}</span>
          <span className={styles.tabCount}>{counts[type] ?? 0}</span>
        </span>
      ),
    };
  });

  return (
    <div ref={tabsRef} className={styles.tabs}>
      <Tabs
        options={options}
        value={active}
        onChange={onChange}
        aria-label={t('auth_files.filter_all')}
      />
    </div>
  );
}
