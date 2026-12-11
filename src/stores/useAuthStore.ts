/**
 * 认证状态管理
 * 从原项目 src/modules/login.js 和 src/core/connection.js 迁移
 */

import { create } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';
import type { AuthState, LoginCredentials, ConnectionStatus } from '@/types';
import { STORAGE_KEY_AUTH } from '@/utils/constants';
import { obfuscatedStorage } from '@/services/storage/secureStorage';
import { apiClient } from '@/services/api/client';
import { useConfigStore } from './useConfigStore';
import { useModelsStore } from './useModelsStore';
import { useQuotaStore } from './useQuotaStore';
import {
  detectApiBaseFromLocation,
  isLocalAuthBypassEnabled,
  normalizeApiBase,
} from '@/utils/connection';

import {
  getLocalUser,
  localRequest,
  resetCsrfToken,
  type LocalUser,
} from '@/services/api/localAuth';
import { mountLegacyPanel } from '@/services/legacyPanel';

interface AuthStoreState extends AuthState {
  /** True while the local-environment auth bypass is active (no credentials at all). */
  authBypass: boolean;
  localAuth: boolean;
  localUser: LocalUser | null;
  localLogin: (email: string, password: string) => Promise<void>;
  refreshLocalUser: () => Promise<void>;
  localLogout: () => Promise<void>;
  connectionStatus: ConnectionStatus;

  // 操作
  login: (credentials: LoginCredentials) => Promise<void>;
  logout: () => void;
  checkAuth: () => Promise<boolean>;
  restoreSession: () => Promise<boolean>;
  updateServerVersion: (version: string | null, buildDate?: string | null) => void;
  updateServerPluginSupport: (supportsPlugin: boolean) => void;
}

let restoreSessionPromise: Promise<boolean> | null = null;

export const useAuthStore = create<AuthStoreState>()(
  persist(
    (set, get) => ({
      authBypass: false,
      localAuth: false,
      localUser: null,
      refreshLocalUser: async () => {
        const localUser = await getLocalUser();
        set({ localUser, isAuthenticated: true, connectionStatus: 'connected' });
      },
      localLogin: async (email, password) => {
        await localRequest('/auth/login', 'POST', { email, password });
        resetCsrfToken();
        await get().refreshLocalUser();
      },
      localLogout: async () => {
        await localRequest('/auth/logout', 'POST');
        resetCsrfToken();
        get().logout();
      },
      // 初始状态
      isAuthenticated: false,
      apiBase: '',
      managementKey: '',
      rememberPassword: false,
      serverVersion: null,
      serverBuildDate: null,
      supportsPlugin: false,
      connectionStatus: 'disconnected',

      // 恢复会话并自动登录
      restoreSession: () => {
        if (restoreSessionPromise) return restoreSessionPromise;

        restoreSessionPromise = (async () => {
          // Local environment: skip authentication entirely, no backend probe needed.
          if (isLocalAuthBypassEnabled()) {
            const apiBase = normalizeApiBase(detectApiBaseFromLocation());
            apiClient.setCookieAuth(false);
            apiClient.setConfig({ apiBase, managementKey: '' });
            set({
              authBypass: true,
              localAuth: false,
              localUser: null,
              isAuthenticated: true,
              apiBase,
              managementKey: '',
              rememberPassword: false,
              connectionStatus: 'connected',
            });
            localStorage.removeItem('isLoggedIn');
            return true;
          }

          const status = await localRequest<{ enabled: boolean; mode: string }>(
            '/auth/status'
          ).catch(() => null);
          if (status?.enabled === true && status.mode === 'local') {
            apiClient.setCookieAuth(true);
            apiClient.setConfig({ apiBase: window.location.origin, managementKey: '' });
            set({
              localAuth: true,
              managementKey: '',
              rememberPassword: false,
              apiBase: window.location.origin,
              localUser: null,
              isAuthenticated: false,
            });
            localStorage.removeItem('isLoggedIn');
            for (const key of ['managementKey', STORAGE_KEY_AUTH])
              obfuscatedStorage.removeItem(key);
            try {
              await get().refreshLocalUser();
              return true;
            } catch {
              return false;
            }
          }
          apiClient.setCookieAuth(false);
          mountLegacyPanel();
          obfuscatedStorage.migratePlaintextKeys(['apiBase', 'apiUrl', 'managementKey']);

          const wasLoggedIn = localStorage.getItem('isLoggedIn') === 'true';
          const legacyBase =
            obfuscatedStorage.getItem<string>('apiBase') ||
            obfuscatedStorage.getItem<string>('apiUrl', { encrypt: true });
          const legacyKey = obfuscatedStorage.getItem<string>('managementKey');

          const { apiBase, managementKey, rememberPassword } = get();
          const resolvedBase = normalizeApiBase(
            apiBase || legacyBase || detectApiBaseFromLocation()
          );
          const resolvedKey = managementKey || legacyKey || '';
          const resolvedRememberPassword =
            rememberPassword || Boolean(managementKey) || Boolean(legacyKey);

          set({
            apiBase: resolvedBase,
            managementKey: resolvedKey,
            rememberPassword: resolvedRememberPassword,
          });
          apiClient.setConfig({ apiBase: resolvedBase, managementKey: resolvedKey });

          if (wasLoggedIn && resolvedBase && resolvedKey) {
            try {
              await get().login({
                apiBase: resolvedBase,
                managementKey: resolvedKey,
                rememberPassword: resolvedRememberPassword,
              });
              return true;
            } catch (error) {
              console.warn('Auto login failed:', error);
              return false;
            }
          }

          return false;
        })();

        return restoreSessionPromise;
      },

      // 登录
      login: async (credentials) => {
        const apiBase = normalizeApiBase(credentials.apiBase);
        const managementKey = credentials.managementKey.trim();
        const rememberPassword = credentials.rememberPassword ?? get().rememberPassword ?? false;

        try {
          set({
            connectionStatus: 'connecting',
            serverVersion: null,
            serverBuildDate: null,
            supportsPlugin: false,
          });
          useModelsStore.getState().clearCache();
          useQuotaStore.getState().clearQuotaCache();

          // 配置 API 客户端
          apiClient.setConfig({
            apiBase,
            managementKey,
          });

          // 测试连接 - 获取配置
          await useConfigStore.getState().fetchConfig(true);

          // 登录成功
          set({
            isAuthenticated: true,
            apiBase,
            managementKey,
            rememberPassword,
            connectionStatus: 'connected',
          });
          if (rememberPassword) {
            localStorage.setItem('isLoggedIn', 'true');
          } else {
            localStorage.removeItem('isLoggedIn');
          }
        } catch (error: unknown) {
          set({ connectionStatus: 'error' });
          throw error;
        }
      },

      // 登出
      logout: () => {
        restoreSessionPromise = null;
        useConfigStore.getState().clearCache();
        useModelsStore.getState().clearCache();
        useQuotaStore.getState().clearQuotaCache();
        resetCsrfToken();
        set({
          authBypass: false,
          localUser: null,
          isAuthenticated: false,
          apiBase: '',
          managementKey: '',
          serverVersion: null,
          serverBuildDate: null,
          supportsPlugin: false,
          connectionStatus: 'disconnected',
        });
        localStorage.removeItem('isLoggedIn');
      },

      // 检查认证状态
      checkAuth: async () => {
        if (get().localAuth) {
          try {
            await get().refreshLocalUser();
            return true;
          } catch {
            return false;
          }
        }
        const { managementKey, apiBase } = get();

        if (!managementKey || !apiBase) {
          return false;
        }

        try {
          // 重新配置客户端
          apiClient.setConfig({ apiBase, managementKey });
          set({ supportsPlugin: false });

          // 验证连接
          await useConfigStore.getState().fetchConfig();

          set({
            isAuthenticated: true,
            connectionStatus: 'connected',
          });

          return true;
        } catch {
          set({
            isAuthenticated: false,
            connectionStatus: 'error',
            supportsPlugin: false,
          });
          return false;
        }
      },

      // 更新服务器版本
      updateServerVersion: (version, buildDate) => {
        set({
          serverVersion: version || null,
          serverBuildDate: buildDate || null,
        });
      },

      updateServerPluginSupport: (supportsPlugin) => {
        set({ supportsPlugin });
      },
    }),
    {
      name: STORAGE_KEY_AUTH,
      storage: createJSONStorage(() => ({
        getItem: (name) => {
          const data = obfuscatedStorage.getItem<AuthStoreState>(name);
          return data ? JSON.stringify(data) : null;
        },
        setItem: (name, value) => {
          obfuscatedStorage.setItem(name, JSON.parse(value));
        },
        removeItem: (name) => {
          obfuscatedStorage.removeItem(name);
        },
      })),
      partialize: (state) => ({
        apiBase: state.apiBase,
        ...(state.rememberPassword ? { managementKey: state.managementKey } : {}),
        rememberPassword: state.rememberPassword,
        serverVersion: state.serverVersion,
        serverBuildDate: state.serverBuildDate,
      }),
    }
  )
);

// 监听全局未授权事件
if (typeof window !== 'undefined') {
  let sessionCheck: Promise<void> | null = null;
  window.addEventListener('unauthorized', () => {
    const state = useAuthStore.getState();
    // The local bypass has no credentials to invalidate; a 401 must not tear down the session.
    if (state.authBypass) {
      return;
    }
    if (!state.localAuth) {
      state.logout();
      return;
    }
    // An upstream provider's 401 or a temporary outage must not destroy a valid session.
    if (!sessionCheck) {
      sessionCheck = fetch('/auth/me', { credentials: 'include', cache: 'no-store' })
        .then((response) => {
          if (response.status === 401 && useAuthStore.getState().localUser === state.localUser) {
            useAuthStore.getState().logout();
          }
        })
        .catch(() => {})
        .finally(() => {
          sessionCheck = null;
        });
    }
  });

  window.addEventListener('server-version-update', ((e: CustomEvent) => {
    const detail = e.detail || {};
    useAuthStore.getState().updateServerVersion(detail.version || null, detail.buildDate || null);
  }) as EventListener);

  window.addEventListener('server-plugin-support-update', ((e: CustomEvent) => {
    useAuthStore.getState().updateServerPluginSupport(e.detail?.supportsPlugin === true);
  }) as EventListener);
}
