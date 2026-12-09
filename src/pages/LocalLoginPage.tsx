import { useEffect, useState, type FormEvent } from 'react';
import { Navigate, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '@/stores';
import { Input } from '@/components/ui/Input';
import { Button } from '@/components/ui/Button';
import { IconEye, IconEyeOff } from '@/components/ui/icons';
import { INLINE_LOGO_JPEG } from '@/assets/logoInline';
import { localRequest, loginWithGoogle } from '@/services/api/localAuth';
import styles from './LoginPage.module.scss';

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

  if (isAuthenticated)
    return <Navigate to={localUser?.role === 'admin' ? '/' : '/account'} replace />;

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
    <div className={styles.container}>
      <div className={styles.brandPanel}>
        <div className={styles.brandContent}>
          <span className={styles.brandWord}>CLI</span>
          <span className={styles.brandWord}>PROXY</span>
          <span className={styles.brandWord}>API</span>
        </div>
      </div>
      <div className={styles.formPanel}>
        <div className={styles.formContent}>
          <img src={INLINE_LOGO_JPEG} alt="CLI Proxy API" className={styles.logo} />
          {googleEnabled ? (
            <div className={styles.loginCard}>
              <div className={styles.loginHeader}>
                <div className={styles.titleRow}>
                  <div className={styles.title}>{t('local_auth.sign_in')}</div>
                </div>
              </div>
              {googleError && (
                <p className="error-box" role="alert">
                  {googleError}
                </p>
              )}
              <Button type="button" fullWidth onClick={loginWithGoogle}>
                {t('local_auth.sign_in_google')}
              </Button>
            </div>
          ) : (
            <form className={styles.loginCard} onSubmit={submit}>
              <div className={styles.loginHeader}>
                <div className={styles.titleRow}>
                  <div className={styles.title}>{t('local_auth.sign_in')}</div>
                </div>
              </div>
              <Input
                label={t('local_auth.email')}
                type="email"
                autoComplete="username"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={busy}
              />
              <Input
                label={t('local_auth.password')}
                type={showPassword ? 'text' : 'password'}
                style={{ paddingRight: 44 }}
                rightElement={
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    aria-label={t(
                      showPassword ? 'local_auth.hide_password' : 'local_auth.show_password'
                    )}
                    aria-pressed={showPassword}
                    onClick={() => setShowPassword((value) => !value)}
                  >
                    {showPassword ? <IconEyeOff size={16} /> : <IconEye size={16} />}
                  </Button>
                }
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={busy}
              />
              {error && (
                <p className="error-box" role="alert">
                  {error}
                </p>
              )}
              <Button type="submit" fullWidth loading={busy}>
                {t('local_auth.sign_in')}
              </Button>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
