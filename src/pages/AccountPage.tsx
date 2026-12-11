import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Input';
import { Button } from '@/components/ui/Button';
import { useAuthStore } from '@/stores';
import { localRequest, type LocalSession } from '@/services/api/localAuth';
import styles from './LocalAccount.module.scss';

export function AccountPage() {
  const { t } = useTranslation();
  const user = useAuthStore((state) => state.localUser);
  const pending = user?.status === 'pending';
  const [name, setName] = useState(user?.name || '');
  const [sessions, setSessions] = useState<LocalSession[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const loadSessions = useCallback(async () => {
    const data = await localRequest<{ sessions: LocalSession[] }>('/auth/sessions');
    setSessions(data.sessions);
  }, []);
  useEffect(() => {
    void loadSessions().catch((err: Error) => setError(err.message));
  }, [loadSessions]);

  const run = async (work: () => Promise<void>) => {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      await work();
      setMessage(t('local_auth.saved'));
    } catch (err) {
      setError(err instanceof Error ? err.message : t('local_auth.failed'));
    } finally {
      setBusy(false);
    }
  };
  const profile = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      await localRequest('/auth/profile', 'PATCH', { display_name: name, email: user?.email });
      await useAuthStore.getState().refreshLocalUser();
    });
  };

  if (pending) {
    return (
      <div className={styles.page}>
        <h1 className={styles.pageTitle}>{t('local_auth.account')}</h1>
        <Card title={t('local_auth.pending_title')}>
          <p>{t('local_auth.pending_body')}</p>
          <div className={styles.actions}>
            <Button
              variant="secondary"
              onClick={() => void useAuthStore.getState().localLogout().catch(() => {})}
            >
              {t('local_auth.sign_out')}
            </Button>
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className={styles.page}>
      <h1 className={styles.pageTitle}>{t('local_auth.account')}</h1>
      {error && (
        <p className="error-box" role="alert">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      <Card title={t('local_auth.profile')}>
        <p>
          {user?.email} · {t(`local_auth.${user?.role || 'user'}`)}
          {user?.group ? ` · ${user.group}` : ''}
        </p>
        <form onSubmit={profile}>
          <Input
            label={t('local_auth.name')}
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={200}
          />
          <Button type="submit" loading={busy}>
            {t('local_auth.save')}
          </Button>
        </form>
      </Card>
      <Card title={t('access.title')}>
        <p>{t('access.account_hint')}</p>
        <div className={styles.actions}>
          <Link to="/access">
            <Button variant="secondary">{t('access.open_access')}</Button>
          </Link>
        </div>
      </Card>
      <Card title={t('local_auth.sessions')}>
        <div className={styles.actions}>
          <Button variant="secondary" disabled={busy} onClick={() => void run(loadSessions)}>
            {t('local_auth.refresh')}
          </Button>
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => {
              if (!window.confirm(t('local_auth.revoke_others_confirm'))) return;
              void run(async () => {
                await localRequest('/auth/sessions/revoke-others', 'POST');
                await loadSessions();
              });
            }}
          >
            {t('local_auth.revoke_others')}
          </Button>
        </div>
        {sessions.map((session) => (
          <div className={styles.row} key={session.id}>
            <div>
              <strong>
                {session.current ? t('local_auth.current_session') : t('local_auth.session')}
              </strong>
              <p>{session.user_agent}</p>
              <small>
                {session.last_seen_at || session.created_at} ·{' '}
                {session.persistent ? t('local_auth.until_signed_out') : session.expires_at}
              </small>
            </div>
            <Button
              variant="danger"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await localRequest(`/auth/sessions/${encodeURIComponent(session.id)}`, 'DELETE');
                  if (session.current) useAuthStore.getState().logout();
                  else await loadSessions();
                })
              }
            >
              {t('local_auth.revoke')}
            </Button>
          </div>
        ))}
      </Card>
    </div>
  );
}
