import React, { useEffect, useMemo, useState, useCallback, type ReactNode } from 'react';
import { Navigate, useNavigate, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Button } from '@/ui/button';
import { Input, Field } from '@/ui/input';
import { Select } from '@/ui/select';
import { useAuthStore, useLanguageStore, useNotificationStore } from '@/stores';
import { detectApiBaseFromLocation, normalizeApiBase } from '@/utils/connection';
import { LANGUAGE_LABEL_KEYS, LANGUAGE_ORDER } from '@/utils/constants';
import { isSupportedLanguage } from '@/utils/language';
import { INLINE_LOGO_JPEG } from '@/assets/logoInline';
import type { ApiError } from '@/types';
import { LocalLoginPage } from './LocalLoginPage';

type RedirectState = { from?: { pathname?: string } };

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-h-full place-items-center bg-background px-4 py-10">
      <div className="w-full max-w-sm">{children}</div>
    </div>
  );
}

export function AuthLogo() {
  return (
    <div className="mb-6 flex flex-col items-center gap-3">
      <img src={INLINE_LOGO_JPEG} alt="CLI Proxy API" className="size-12 rounded-xl" />
      <div className="text-center">
        <p className="text-[15px] font-semibold">CLI Proxy API</p>
        <p className="text-xs text-faint">Management Center</p>
      </div>
    </div>
  );
}

function getLocalizedErrorMessage(error: unknown, t: (key: string) => string): string {
  const apiError = error as Partial<ApiError>;
  const status = typeof apiError.status === 'number' ? apiError.status : undefined;
  const code = typeof apiError.code === 'string' ? apiError.code : undefined;
  const message =
    error instanceof Error
      ? error.message
      : typeof apiError.message === 'string'
        ? apiError.message
        : typeof error === 'string'
          ? error
          : '';

  const withHttpStatus = (summary: string) => {
    if (!status) return summary;
    const genericAxiosMessage = `Request failed with status code ${status}`;
    const detail = message.trim();
    const backendDetail =
      detail && detail !== genericAxiosMessage ? ` (${t('login.error_backend_detail')}: ${detail})` : '';
    return `HTTP ${status}: ${summary}${backendDetail}`;
  };

  if (status === 401) return withHttpStatus(t('login.error_unauthorized'));
  if (status === 403) return withHttpStatus(t('login.error_forbidden'));
  if (status === 404) return withHttpStatus(t('login.error_not_found'));
  if (status && status >= 500) return withHttpStatus(t('login.error_server'));
  if (code === 'ECONNABORTED' || message.toLowerCase().includes('timeout')) return t('login.error_timeout');
  if (code === 'ERR_NETWORK' || message.toLowerCase().includes('network error')) return t('login.error_network');
  if (code === 'ERR_CERT_AUTHORITY_INVALID' || message.toLowerCase().includes('certificate')) return t('login.error_ssl');
  if (message.toLowerCase().includes('cors') || message.toLowerCase().includes('cross-origin')) return t('login.error_cors');
  return withHttpStatus(t('login.error_invalid'));
}

function EyeButton({ shown, onToggle, label }: { shown: boolean; onToggle: () => void; label: string }) {
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-label={label}
      title={label}
      aria-pressed={shown}
      className="text-faint transition-colors hover:text-foreground"
    >
      {shown ? (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className="size-4" aria-hidden>
          <path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 10 8 10 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24M1 1l22 22" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      ) : (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className="size-4" aria-hidden>
          <path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7z" />
          <circle cx="12" cy="12" r="3" />
        </svg>
      )}
    </button>
  );
}

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const { showNotification } = useNotificationStore();
  const language = useLanguageStore((state) => state.language);
  const setLanguage = useLanguageStore((state) => state.setLanguage);
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated);
  const login = useAuthStore((state) => state.login);
  const restoreSession = useAuthStore((state) => state.restoreSession);
  const storedBase = useAuthStore((state) => state.apiBase);
  const storedKey = useAuthStore((state) => state.managementKey);
  const storedRememberPassword = useAuthStore((state) => state.rememberPassword);

  const [apiBase, setApiBase] = useState('');
  const [managementKey, setManagementKey] = useState('');
  const [showCustomBase, setShowCustomBase] = useState(false);
  const [showKey, setShowKey] = useState(false);
  const [rememberPassword, setRememberPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [autoLoading, setAutoLoading] = useState(true);
  const [autoLoginSuccess, setAutoLoginSuccess] = useState(false);
  const [error, setError] = useState('');

  const detectedBase = useMemo(() => detectApiBaseFromLocation(), []);
  const languageOptions = useMemo(
    () => LANGUAGE_ORDER.map((lang) => ({ value: lang, label: t(LANGUAGE_LABEL_KEYS[lang]) })),
    [t],
  );
  const handleLanguageChange = useCallback(
    (selectedLanguage: string) => {
      if (isSupportedLanguage(selectedLanguage)) setLanguage(selectedLanguage);
    },
    [setLanguage],
  );

  useEffect(() => {
    const init = async () => {
      try {
        const autoLoggedIn = await restoreSession();
        if (autoLoggedIn && !useAuthStore.getState().localAuth) {
          setAutoLoginSuccess(true);
          setTimeout(() => {
            const redirect = (location.state as RedirectState | null)?.from?.pathname || '/';
            navigate(redirect, { replace: true });
          }, 1500);
        } else {
          setApiBase(storedBase || detectedBase);
          setManagementKey(storedKey || '');
          setRememberPassword(storedRememberPassword || Boolean(storedKey));
        }
      } finally {
        setAutoLoading(false);
      }
    };
    void init();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleSubmit = useCallback(async () => {
    if (!managementKey.trim()) {
      setError(t('login.error_required'));
      return;
    }
    const baseToUse = apiBase ? normalizeApiBase(apiBase) : detectedBase;
    setLoading(true);
    setError('');
    try {
      await login({ apiBase: baseToUse, managementKey: managementKey.trim(), rememberPassword });
      showNotification(t('common.connected_status'), 'success');
      navigate('/', { replace: true });
    } catch (err: unknown) {
      const message = getLocalizedErrorMessage(err, t);
      setError(message);
      showNotification(`${t('notification.login_failed')}: ${message}`, 'error');
    } finally {
      setLoading(false);
    }
  }, [apiBase, detectedBase, login, managementKey, navigate, rememberPassword, showNotification, t]);

  const handleSubmitKeyDown = useCallback(
    (event: React.KeyboardEvent) => {
      if (event.key === 'Enter' && !loading) {
        event.preventDefault();
        void handleSubmit();
      }
    },
    [loading, handleSubmit],
  );

  if (useAuthStore.getState().localAuth && !autoLoading) return <LocalLoginPage />;

  if (isAuthenticated && !autoLoading && !autoLoginSuccess) {
    const redirect = (location.state as RedirectState | null)?.from?.pathname || '/';
    return <Navigate to={redirect} replace />;
  }

  if (autoLoading || autoLoginSuccess) {
    return (
      <AuthShell>
        <AuthLogo />
        <div className="flex flex-col items-center gap-3 py-8">
          <span className="inline-block size-6 animate-spin rounded-full border-2 border-muted border-t-transparent" />
          <p className="text-[13px] text-muted">{t('splash.subtitle')}</p>
        </div>
      </AuthShell>
    );
  }

  return (
    <AuthShell>
      <AuthLogo />
      <div className="rounded-xl border border-border bg-surface p-5">
        <div className="mb-4 flex items-center justify-between gap-3">
          <h1 className="text-[15px] font-semibold">{t('title.login')}</h1>
          <Select
            value={language}
            onChange={handleLanguageChange}
            fullWidth={false}
            ariaLabel={t('language.switch')}
            className="w-auto"
            options={languageOptions.map((option) => ({ value: option.value, label: option.label }))}
          />
        </div>

        <div className="mb-4 rounded-lg border border-border bg-background px-3 py-2.5">
          <p className="text-[11px] font-medium uppercase tracking-wide text-faint">{t('login.connection_current')}</p>
          <p className="mt-0.5 break-all font-mono text-[13px]">{apiBase || detectedBase}</p>
        </div>

        <label className="mb-3 flex cursor-pointer items-center gap-2 text-[13px] text-muted">
          <input
            type="checkbox"
            checked={showCustomBase}
            onChange={(e) => setShowCustomBase(e.target.checked)}
            className="size-3.5 accent-current"
          />
          {t('login.custom_connection_label')}
        </label>

        {showCustomBase && (
          <Field label={t('login.custom_connection_label')} hint={t('login.custom_connection_hint')} className="mb-3">
            <Input
              placeholder={t('login.custom_connection_placeholder')}
              value={apiBase}
              onChange={(e) => setApiBase(e.target.value)}
            />
          </Field>
        )}

        <Field label={t('login.management_key_label')} className="mb-3">
          <Input
            autoFocus
            placeholder={t('login.management_key_placeholder')}
            type={showKey ? 'text' : 'password'}
            name="cpa-management-key"
            autoComplete="current-password"
            value={managementKey}
            onChange={(e) => setManagementKey(e.target.value)}
            onKeyDown={handleSubmitKeyDown}
            end={
              <EyeButton
                shown={showKey}
                onToggle={() => setShowKey((prev) => !prev)}
                label={showKey ? t('login.hide_key') : t('login.show_key')}
              />
            }
          />
        </Field>

        <label className="mb-4 flex cursor-pointer items-center gap-2 text-[13px] text-muted">
          <input
            type="checkbox"
            checked={rememberPassword}
            onChange={(e) => setRememberPassword(e.target.checked)}
            className="size-3.5 accent-current"
          />
          {t('login.remember_password_label')}
        </label>

        <Button fullWidth onClick={() => void handleSubmit()} loading={loading}>
          {loading ? t('login.submitting') : t('login.submit_button')}
        </Button>

        {error && (
          <p role="alert" className="mt-3 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
            {error}
          </p>
        )}
      </div>
    </AuthShell>
  );
}
