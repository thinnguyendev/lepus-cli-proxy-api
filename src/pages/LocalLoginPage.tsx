import { useEffect, useState, type FormEvent } from 'react';
import { Navigate, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '@/stores';
import { Button } from '@/ui/button';
import { Input, Field } from '@/ui/input';
import { localRequest, loginWithGoogle } from '@/services/api/localAuth';
import { AuthShell, AuthLogo } from './LoginPage';

export function LocalLoginPage() {
  const { t } = useTranslation();
  const { isAuthenticated, localUser, localLogin } = useAuthStore();
  const [searchParams] = useSearchParams();
  const [googleEnabled, setGoogleEnabled] = useState(false);
  const [googleError, setGoogleError] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const oauthError = searchParams.get('google_error');
    if (oauthError) setGoogleError(t(`local_auth.google_error_${oauthError}`, oauthError));
    void localRequest<{ enabled: boolean }>('/auth/google/status')
      .then((status) => setGoogleEnabled(status?.enabled === true))
      .catch(() => setGoogleEnabled(false));
  }, [searchParams, t]);

  if (isAuthenticated) return <Navigate to={localUser?.role === 'admin' ? '/' : '/account'} replace />;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await localLogin(email.trim(), password);
      setPassword('');
    } catch (err) {
      setError(err instanceof Error ? err.message : t('local_auth.failed'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell>
      <AuthLogo />
      <div className="rounded-xl border border-border bg-surface p-5">
        <h1 className="mb-4 text-[15px] font-semibold">{t('local_auth.sign_in')}</h1>
        {googleEnabled ? (
          <>
            {googleError && (
              <p role="alert" className="mb-3 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
                {googleError}
              </p>
            )}
            <Button fullWidth onClick={() => loginWithGoogle()}>
              {t('local_auth.sign_in_google')}
            </Button>
          </>
        ) : (
          <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
            <Field label={t('local_auth.email')}>
              <Input
                type="email"
                autoComplete="username"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={busy}
              />
            </Field>
            <Field label={t('local_auth.password')}>
              <Input
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={busy}
                end={
                  <button
                    type="button"
                    disabled={busy}
                    aria-label={t(showPassword ? 'local_auth.hide_password' : 'local_auth.show_password')}
                    aria-pressed={showPassword}
                    onClick={() => setShowPassword((value) => !value)}
                    className="text-faint transition-colors hover:text-foreground"
                  >
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className="size-4" aria-hidden>
                      <path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7z" />
                      <circle cx="12" cy="12" r="3" />
                    </svg>
                  </button>
                }
              />
            </Field>
            {error && (
              <p role="alert" className="rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
                {error}
              </p>
            )}
            <Button type="submit" fullWidth loading={busy}>
              {t('local_auth.sign_in')}
            </Button>
          </form>
        )}
      </div>
    </AuthShell>
  );
}
