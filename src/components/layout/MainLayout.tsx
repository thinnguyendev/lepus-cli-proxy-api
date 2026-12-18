import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode, type SVGProps } from 'react';
import { NavLink, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { MainRoutes } from '@/router/MainRoutes';
import { authFilesApi, pluginsApi } from '@/services/api';
import {
  useAuthStore,
  useConfigStore,
  useLanguageStore,
  useNotificationStore,
  useThemeStore,
} from '@/stores';
import { AUTH_FILES_CHANGED_EVENT } from '@/features/authFiles/authFilesEvents';
import {
  collectPluginResourceEntries,
  PLUGIN_RESOURCES_REFRESH_EVENT,
  resolvePluginAssetURL,
  type PluginResourceEntry,
} from '@/features/plugins/pluginResources';
import { triggerHeaderRefresh } from '@/hooks/useHeaderRefresh';
import { LANGUAGE_LABEL_KEYS, LANGUAGE_ORDER } from '@/utils/constants';
import { isSupportedLanguage } from '@/utils/language';
import { GlassButton } from '@/components/liquid-glass/glass-button';
import { GlassLayer } from '@/components/liquid-glass/glass-layer';
import { INLINE_LOGO_JPEG } from '@/assets/logoInline';
import {
  GlassDropdownMenu,
  GlassDropdownMenuContent,
  GlassDropdownMenuItem,
  GlassDropdownMenuTrigger,
} from '@/components/liquid-glass/glass-dropdown-menu';
import { isSidebarToggleShortcut } from '@/utils/sidebarShortcut';
import type { Theme } from '@/types';

const iconProps: SVGProps<SVGSVGElement> = {
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.8,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
  'aria-hidden': true,
  className: 'size-[18px] shrink-0',
};

const icons = {
  dashboard: (
    <svg {...iconProps}>
      <rect x="3" y="3" width="7" height="7" rx="1.5" />
      <rect x="14" y="3" width="7" height="7" rx="1.5" />
      <rect x="3" y="14" width="7" height="7" rx="1.5" />
      <rect x="14" y="14" width="7" height="7" rx="1.5" />
    </svg>
  ),
  providers: (
    <svg {...iconProps}>
      <path d="M12 2 2 7l10 5 10-5-10-5z" />
      <path d="m2 17 10 5 10-5" />
      <path d="m2 12 10 5 10-5" />
    </svg>
  ),
  modelAccess: (
    <svg {...iconProps}>
      <path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3" />
      <circle cx="4" cy="12" r="2" />
      <circle cx="12" cy="10" r="2" />
      <circle cx="20" cy="14" r="2" />
    </svg>
  ),
  authFiles: (
    <svg {...iconProps}>
      <path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0 3 3L22 7l-3-3m-3.5 3.5L19 4" />
    </svg>
  ),
  oauth: (
    <svg {...iconProps}>
      <rect x="3" y="11" width="18" height="10" rx="2" />
      <path d="M7 11V7a5 5 0 0 1 10 0v4" />
    </svg>
  ),
  quota: (
    <svg {...iconProps}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5l3 3" />
    </svg>
  ),
  logs: (
    <svg {...iconProps}>
      <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />
    </svg>
  ),
  config: (
    <svg {...iconProps}>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
    </svg>
  ),
  plugins: (
    <svg {...iconProps}>
      <path d="M14 7V4a1 1 0 0 0-1-1h-2a1 1 0 0 0-1 1v3H7a1 1 0 0 0-1 1v2a1 1 0 0 0 1 1h3v3a1 1 0 0 0 1 1h2a1 1 0 0 0 1-1v-3h3a1 1 0 0 0 1-1V8a1 1 0 0 0-1-1h-3z" />
    </svg>
  ),
  store: (
    <svg {...iconProps}>
      <path d="m2 7 4.41-4.41A2 2 0 0 1 7.83 2h8.34a2 2 0 0 1 1.42.59L22 7" />
      <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8" />
      <path d="M15 22v-4a2 2 0 0 0-2-2h-2a2 2 0 0 0-2 2v4" />
      <path d="M2 7h20" />
    </svg>
  ),
  system: (
    <svg {...iconProps}>
      <rect x="2" y="3" width="20" height="14" rx="2" />
      <path d="M8 21h8M12 17v4" />
    </svg>
  ),
  users: (
    <svg {...iconProps}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" />
    </svg>
  ),
  account: (
    <svg {...iconProps}>
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21v-1a8 8 0 0 1 16 0v1" />
    </svg>
  ),
  access: (
    <svg {...iconProps}>
      <circle cx="8" cy="15" r="5" />
      <path d="m11.5 11.5 9-9M15 4l3 3M18 7l2 2" />
    </svg>
  ),
  refresh: (
    <svg {...iconProps}>
      <path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8" />
      <path d="M21 3v5h-5" />
    </svg>
  ),
  language: (
    <svg {...iconProps}>
      <circle cx="12" cy="12" r="10" />
      <path d="M2 12h20" />
      <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
    </svg>
  ),
  sun: (
    <svg {...iconProps}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
    </svg>
  ),
  moon: (
    <svg {...iconProps}>
      <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z" />
    </svg>
  ),
  auto: (
    <svg {...iconProps}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor" stroke="none" />
    </svg>
  ),
  logout: (
    <svg {...iconProps}>
      <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
      <path d="m16 17 5-5-5-5M21 12H9" />
    </svg>
  ),
  menu: (
    <svg {...iconProps}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </svg>
  ),
  collapse: (
    <svg {...iconProps}>
      <path d="m14 18-6-6 6-6" />
    </svg>
  ),
  chevron: (
    <svg {...iconProps} className="size-3.5 shrink-0 transition-transform group-aria-expanded:rotate-180">
      <path d="m6 9 6 6 6-6" />
    </svg>
  ),
};

interface NavItem {
  path: string;
  label: string;
  icon: ReactNode;
  badge?: number;
}

interface NavGroup {
  id: string;
  label: string;
  items: NavItem[];
  drawers?: { id: string; label: string; icon: ReactNode; children: NavItem[] }[];
}

function PluginIcon({ src }: { src: string }) {
  const [failed, setFailed] = useState(false);
  if (src && !failed) {
    return <img src={src} alt="" onError={() => setFailed(true)} className="size-[18px] shrink-0 rounded-sm object-contain" />;
  }
  return icons.plugins;
}

function IconButton({ label, onClick, children, active }: { label: string; onClick: () => void; children: ReactNode; active?: boolean }) {
  return (
    <GlassButton
      size="md"
      icon={children}
      aria-label={label}
      title={label}
      aria-pressed={active}
      onClick={onClick}
      className="size-10! px-0! text-muted"
    />
  );
}

function HeaderMenu({ label, icon, items, active }: { label: string; icon: ReactNode; active?: boolean; items: { key: string; label: string; active?: boolean; onSelect: () => void }[] }) {
  return (
    <GlassDropdownMenu>
      <GlassDropdownMenuTrigger
        aria-label={label}
        title={label}
        aria-pressed={active}
        className="size-10! px-0! text-muted"
      >
        {icon}
      </GlassDropdownMenuTrigger>
      <GlassDropdownMenuContent align="end">
        {items.map((item) => (
          <GlassDropdownMenuItem key={item.key} onSelect={item.onSelect}>
            {item.label}
            {item.active && (
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" className="ml-auto size-3.5" aria-hidden>
                <path d="m5 13 4 4L19 7" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            )}
          </GlassDropdownMenuItem>
        ))}
      </GlassDropdownMenuContent>
    </GlassDropdownMenu>
  );
}

function NavLinkRow({
  item,
  collapsed,
  active = false,
  onNavigate,
}: {
  item: NavItem;
  collapsed: boolean;
  active?: boolean;
  onNavigate?: () => void;
}) {
  return (
    <NavLink
      to={item.path}
      end={item.path === '/'}
      title={collapsed ? item.label : undefined}
      onClick={onNavigate}
      className={`group relative flex items-center gap-2.5 rounded-xl px-2.5 py-2 text-[13px] transition-colors ${
        active
          ? 'font-medium text-foreground'
          : 'text-muted hover:bg-hover/60 hover:text-foreground'
      } ${collapsed ? 'justify-center px-0' : ''}`}
    >
      {item.icon && <span className="relative z-20 flex shrink-0">{item.icon}</span>}
      {!collapsed && <span className="relative z-20 min-w-0 flex-1 truncate">{item.label}</span>}
      {!collapsed && typeof item.badge === 'number' && (
        <span className="relative z-20 rounded-full border border-border px-1.5 text-[11px] leading-4 text-faint">
          {item.badge}
        </span>
      )}
    </NavLink>
  );
}

export function MainLayout() {
  const { t } = useTranslation();
  const { showNotification } = useNotificationStore();
  const location = useLocation();

  const localAuth = useAuthStore((state) => state.localAuth);
  const localUser = useAuthStore((state) => state.localUser);
  const canManage = !localAuth || (localUser?.role === 'admin' && !localUser.must_change_password);
  const connectionStatus = useAuthStore((state) => state.connectionStatus);
  const apiBase = useAuthStore((state) => state.apiBase);
  const supportsPlugin = useAuthStore((state) => state.supportsPlugin);

  const fetchConfig = useConfigStore((state) => state.fetchConfig);
  const theme = useThemeStore((state) => state.theme);
  const setTheme = useThemeStore((state) => state.setTheme);
  const language = useLanguageStore((state) => state.language);
  const setLanguage = useLanguageStore((state) => state.setLanguage);

  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const navGlassRef = useRef<HTMLDivElement | null>(null);
  const restRef = useRef<HTMLSpanElement | null>(null);
  const [restBox, setRestBox] = useState<{ top: number; left: number; width: number; height: number } | null>(null);
  const [restPlaced, setRestPlaced] = useState(false);
  const [authFilesCount, setAuthFilesCount] = useState<number | null>(null);
  const [pluginResources, setPluginResources] = useState<PluginResourceEntry[]>([]);
  const [openDrawers, setOpenDrawers] = useState<Set<string>>(() => new Set());

  const logout = () => {
    if (!localAuth) {
      useAuthStore.getState().logout();
      return;
    }
    void useAuthStore
      .getState()
      .localLogout()
      .catch((error: Error) => showNotification(error.message, 'error'));
  };

  useEffect(() => {
    if (canManage) void fetchConfig().catch(() => {});
  }, [fetchConfig, canManage]);

  const loadPluginResources = useCallback(async () => {
    if (!canManage || connectionStatus !== 'connected' || !supportsPlugin) {
      setPluginResources([]);
      return;
    }
    try {
      const plugins = await pluginsApi.list();
      setPluginResources(collectPluginResourceEntries(plugins.plugins));
    } catch {
      setPluginResources([]);
    }
  }, [connectionStatus, supportsPlugin, canManage]);

  const loadAuthFilesCount = useCallback(async () => {
    if (!canManage || connectionStatus !== 'connected') {
      setAuthFilesCount(null);
      return;
    }
    try {
      const response = await authFilesApi.list();
      setAuthFilesCount(Array.isArray(response?.files) ? response.files.length : null);
    } catch {
      setAuthFilesCount(null);
    }
  }, [connectionStatus, canManage]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void loadPluginResources();
      void loadAuthFilesCount();
    }, 0);
    window.addEventListener(PLUGIN_RESOURCES_REFRESH_EVENT, loadPluginResources);
    window.addEventListener(AUTH_FILES_CHANGED_EVENT, loadAuthFilesCount);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener(PLUGIN_RESOURCES_REFRESH_EVENT, loadPluginResources);
      window.removeEventListener(AUTH_FILES_CHANGED_EVENT, loadAuthFilesCount);
    };
  }, [apiBase, loadPluginResources, loadAuthFilesCount]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (isSidebarToggleShortcut(event)) setCollapsed((prev) => !prev);
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    setSidebarOpen(false);
  }, [location.pathname]);

  const pluginGroups = pluginResources.reduce<
    Array<{ pluginID: string; pluginTitle: string; entries: PluginResourceEntry[] }>
  >((groups, resource) => {
    const group = groups.find((item) => item.pluginID === resource.pluginID);
    if (group) group.entries.push(resource);
    else groups.push({ pluginID: resource.pluginID, pluginTitle: resource.pluginTitle, entries: [resource] });
    return groups;
  }, []);

  const groups: NavGroup[] = [
    {
      id: 'operate',
      label: t('nav_groups.operate'),
      items: [{ path: '/', label: t('nav.dashboard'), icon: icons.dashboard }],
    },
    {
      id: 'gateway',
      label: t('nav_groups.gateway'),
      items: [
        { path: '/ai-providers', label: t('nav.ai_providers'), icon: icons.providers },
        { path: '/model-access', label: t('modelAccess.title'), icon: icons.modelAccess },
        { path: '/auth-files', label: t('nav.auth_files'), icon: icons.authFiles, badge: authFilesCount ?? undefined },
        { path: '/oauth', label: t('nav.oauth'), icon: icons.oauth },
      ],
    },
    {
      id: 'observe',
      label: t('nav_groups.observe'),
      items: [
        { path: '/quota', label: t('nav.quota_management'), icon: icons.quota },
        { path: '/logs', label: t('nav.logs'), icon: icons.logs },
      ],
    },
    {
      id: 'control',
      label: t('nav_groups.control'),
      items: [
        { path: '/config', label: t('nav.config_management'), icon: icons.config },
        ...(supportsPlugin
          ? [
              { path: '/plugins', label: t('nav.plugins'), icon: icons.plugins },
              { path: '/plugin-store', label: t('nav.plugin_store'), icon: icons.store },
            ]
          : []),
        { path: '/system', label: t('nav.system_info'), icon: icons.system },
        ...(canManage ? [{ path: '/users', label: t('users.nav', 'Users'), icon: icons.users }] : []),
      ],
    },
    {
      id: 'account',
      label: t('nav_groups.account', 'Account'),
      items: [
        { path: '/account', label: t('account.nav', 'Account'), icon: icons.account },
        { path: '/access', label: t('access.nav', 'Access'), icon: icons.access },
      ],
    },
  ];

  const navPathMatches = (path: string) => {
    const current = location.pathname.toLowerCase();
    const target = path.toLowerCase();
    if (target === '/') return current === '/';
    if (current === target) return true;
    const endSlashPosition = target.endsWith('/') ? target.length - 1 : target.length;
    return current.startsWith(target) && current.charAt(endSlashPosition) === '/';
  };
  const navPaths = [
    ...groups.flatMap((group) => group.items.map((item) => item.path)),
    ...pluginResources.map((entry) => entry.route),
  ];
  const activePath = navPaths.filter(navPathMatches).sort((a, b) => b.length - a.length)[0] ?? null;

  useLayoutEffect(() => {
    const container = navGlassRef.current;
    if (!container) {
      setRestBox(null);
      return;
    }

    const updateRestBox = () => {
      const active = container.querySelector<HTMLElement>('[aria-current="page"]');
      if (!active) {
        setRestBox(null);
        return;
      }
      const containerRect = container.getBoundingClientRect();
      const activeRect = active.getBoundingClientRect();
      const next = {
        top: activeRect.top - containerRect.top,
        left: activeRect.left - containerRect.left,
        width: activeRect.width,
        height: activeRect.height,
      };
      setRestBox((previous) =>
        previous &&
        Math.abs(previous.top - next.top) < 0.5 &&
        Math.abs(previous.left - next.left) < 0.5 &&
        Math.abs(previous.width - next.width) < 0.5 &&
        Math.abs(previous.height - next.height) < 0.5
          ? previous
          : next,
      );
    };

    updateRestBox();
    const observer = new ResizeObserver(updateRestBox);
    observer.observe(container);
    return () => observer.disconnect();
  }, [activePath, collapsed]);

  useLayoutEffect(() => {
    if (!restBox) return;
    const frame = requestAnimationFrame(() => {
      restRef.current?.dispatchEvent(new Event('glass-measure'));
    });
    return () => cancelAnimationFrame(frame);
  }, [restBox]);

  useLayoutEffect(() => {
    if (!restBox || restPlaced) return;
    const frame = requestAnimationFrame(() => setRestPlaced(true));
    return () => cancelAnimationFrame(frame);
  }, [restBox, restPlaced]);

  useEffect(() => {
    if (!restBox || !restPlaced) return;
    const host = restRef.current;
    if (!host) return;

    let frame = 0;
    let stopped = false;
    const stop = () => {
      if (stopped) return;
      stopped = true;
      cancelAnimationFrame(frame);
      clearTimeout(timeout);
      host.removeEventListener('transitionend', stop);
    };
    const measure = () => {
      if (stopped) return;
      host.dispatchEvent(new Event('glass-measure'));
      frame = requestAnimationFrame(measure);
    };
    const timeout = window.setTimeout(stop, 600);
    host.addEventListener('transitionend', stop);
    frame = requestAnimationFrame(measure);

    return stop;
  }, [restBox, restPlaced]);

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className={`flex h-14 items-center gap-2 border-b border-border px-4 ${collapsed ? 'justify-center px-2' : ''}`}>
        <img src={INLINE_LOGO_JPEG} alt="" width={24} height={24} className="size-6 shrink-0 rounded" />
        {!collapsed && (
          <div className="min-w-0">
            <p className="truncate text-[13px] font-semibold leading-4">CLI Proxy API</p>
            <p className="truncate text-[11px] text-faint">Management Center</p>
          </div>
        )}
      </div>
      <nav className="flex-1 overflow-y-auto px-2 py-3">
        <div ref={navGlassRef} className="relative isolate flex flex-col">
          <span
            ref={restRef}
            aria-hidden
            data-glass-host=""
            className={`pointer-events-none absolute left-0 top-0 z-10 rounded-xl border border-black/10 bg-white/50 backdrop-blur-md dark:border-white/15 dark:bg-white/10 dark:[--glass-tint:#27272a] ${
              restPlaced
                ? 'transition-[transform,width,height] duration-[420ms] ease-[cubic-bezier(.2,.8,.2,1)] motion-reduce:transition-none'
                : 'transition-none'
            }`}
            style={
              restBox
                ? {
                    width: restBox.width,
                    height: restBox.height,
                    transform: `translate3d(${restBox.left}px, ${restBox.top}px, 0)`,
                  }
                : { display: 'none' }
            }
          >
            <GlassLayer material="clear" swell={false} slack={{ y: 1200 }} pulse={activePath} />
          </span>
          {groups.map((group) => (
            <div key={group.id} className="mb-4">
              {!collapsed && (
                <p className="mb-1 px-2.5 text-[11px] font-medium uppercase tracking-wider text-faint">{group.label}</p>
              )}
              <div className="flex flex-col gap-0.5">
                {group.items.map((item) => (
                  <NavLinkRow
                    key={item.path}
                    item={item}
                    collapsed={collapsed}
                    active={item.path === activePath}
                  />
                ))}
              </div>
            </div>
          ))}
          {pluginGroups.length > 0 && (
            <div className="mb-4">
              {!collapsed && (
                <p className="mb-1 px-2.5 text-[11px] font-medium uppercase tracking-wider text-faint">
                  {t('nav_groups.plugins', 'Plugins')}
                </p>
              )}
              <div className="flex flex-col gap-0.5">
                {pluginGroups.map((group) => {
                  const logo = resolvePluginAssetURL(group.entries[0]?.pluginLogo ?? '', apiBase);
                  if (group.entries.length === 1) {
                    return (
                      <NavLinkRow
                        key={group.pluginID}
                        item={{ path: group.entries[0].route, label: group.entries[0].label, icon: <PluginIcon src={logo} /> }}
                        collapsed={collapsed}
                        active={group.entries[0].route === activePath}
                      />
                    );
                  }
                  const drawerID = `plugin-${group.pluginID}`;
                  const open = openDrawers.has(drawerID);
                  return (
                    <div key={group.pluginID}>
                      <button
                        type="button"
                        aria-expanded={open}
                        onClick={() =>
                          setOpenDrawers((prev) => {
                            const next = new Set(prev);
                            if (next.has(drawerID)) next.delete(drawerID);
                            else next.add(drawerID);
                            return next;
                          })
                        }
                        className={`group flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] text-muted transition-colors hover:bg-hover/60 hover:text-foreground ${collapsed ? 'justify-center px-0' : ''}`}
                        title={collapsed ? group.pluginTitle : undefined}
                      >
                        <PluginIcon src={logo} />
                        {!collapsed && (
                          <>
                            <span className="min-w-0 flex-1 truncate text-left">{group.pluginTitle}</span>
                            {icons.chevron}
                          </>
                        )}
                      </button>
                      {open && !collapsed && (
                        <div className="ml-4 mt-0.5 flex flex-col gap-0.5 border-l border-border pl-2">
                          {group.entries.map((entry) => (
                            <NavLinkRow
                              key={entry.route}
                              item={{ path: entry.route, label: entry.label, icon: null }}
                              collapsed={false}
                              active={entry.route === activePath}
                            />
                          ))}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </nav>
      <div className="border-t border-border p-2">
        <button
          type="button"
          onClick={() => setCollapsed((prev) => !prev)}
          aria-label={t('sidebar.toggle', 'Toggle sidebar')}
          className="flex w-full items-center justify-center gap-2 rounded-lg px-2.5 py-2 text-[13px] text-muted transition-colors hover:bg-hover hover:text-foreground"
        >
          <span className={collapsed ? 'rotate-180 transition-transform' : 'transition-transform'}>{icons.collapse}</span>
          {!collapsed && <span>{t('sidebar.collapse', 'Collapse')}</span>}
        </button>
      </div>
    </div>
  );

  const themeIcon = theme === 'dark' ? icons.moon : theme === 'auto' ? icons.auto : icons.sun;

  return (
    <div className="flex h-full">
      {/* One sidebar instance for every breakpoint: static column on md+, off-canvas drawer below.
          It stays mounted so the brand row and the nav glass are never rebuilt on open. */}
      <div
        aria-hidden
        onClick={() => setSidebarOpen(false)}
        className={`fixed inset-0 z-40 bg-black/40 transition-opacity duration-200 md:hidden ${
          sidebarOpen ? 'opacity-100' : 'pointer-events-none opacity-0'
        }`}
      />
      <aside
        className={`fixed inset-y-0 left-0 z-50 shrink-0 overflow-hidden border-r border-border bg-surface transition-[transform,width,visibility] duration-200 ease-out motion-reduce:transition-none md:visible md:static md:z-auto md:translate-x-0 ${
          sidebarOpen ? 'translate-x-0' : 'invisible -translate-x-full'
        } ${collapsed ? 'w-14' : 'w-64 md:w-60'}`}
      >
        {sidebar}
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center gap-1 border-b border-border bg-background px-3 sm:px-5">
          <div className="md:hidden">
            <IconButton label={t('sidebar.open_menu', 'Menu')} onClick={() => setSidebarOpen(true)}>
              {icons.menu}
            </IconButton>
          </div>
          <div className="min-w-0 flex-1" />
          <IconButton label={t('header.refresh', 'Refresh')} onClick={() => triggerHeaderRefresh()}>
            {icons.refresh}
          </IconButton>
          <HeaderMenu
            label={t('header.language', 'Language')}
            icon={icons.language}
            items={LANGUAGE_ORDER.map((lang) => ({
              key: lang,
              label: t(LANGUAGE_LABEL_KEYS[lang]),
              active: lang === language,
              onSelect: () => {
                if (isSupportedLanguage(lang)) setLanguage(lang);
              },
            }))}
          />
          <HeaderMenu
            label={t('header.theme', 'Theme')}
            icon={themeIcon}
            items={(['auto', 'white', 'dark'] as Theme[]).map((key) => ({
              key,
              label: t(`theme.${key}`, key),
              active: theme === key,
              onSelect: () => setTheme(key),
            }))}
          />
          <IconButton label={t('header.logout', 'Log out')} onClick={logout}>
            {icons.logout}
          </IconButton>
        </header>
        <main className="min-h-0 flex-1 overflow-y-auto bg-background">
          <div className="w-full px-4 py-6 sm:px-6 lg:px-8">
            <MainRoutes />
          </div>
        </main>
      </div>
    </div>
  );
}
