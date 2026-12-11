import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { Card, CardBody, CardHeader } from '@/ui/card';
import { Input, Field } from '@/ui/input';
import { Button } from '@/ui/button';
import { PageHeader } from '@/ui/misc';
import { useAuthStore } from '@/stores';
import { localRequest, type LocalSession } from '@/services/api/localAuth';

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
      <div>
        <PageHeader title={t('local_auth.account')} />
        <Card>
          <CardHeader title={t('local_auth.pending_title')} />
          <CardBody>
            <p className="mb-4 text-[13px] text-muted">{t('local_auth.pending_body')}</p>
            <Button variant="secondary" onClick={() => void useAuthStore.getState().localLogout().catch(() => {})}>
              {t('local_auth.sign_out')}
            </Button>
          </CardBody>
        </Card>
      </div>
    );
  }

  return (
    <div>
      <PageHeader title={t('local_auth.account')} />
      {error && (
        <p role="alert" className="mb-4 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
          {error}
        </p>
      )}
      {message && (
        <p role="status" className="mb-4 rounded-lg border border-success/30 bg-success/10 px-3 py-2 text-[13px] text-success">
          {message}
        </p>
      )}

      <div className="flex flex-col gap-4">
        <Card>
          <CardHeader title={t('local_auth.profile')} description={`${user?.email} · ${t(`local_auth.${user?.role || 'user'}`)}${user?.group ? ` · ${user.group}` : ''}`} />
          <CardBody>
            <form onSubmit={profile} className="flex flex-wrap items-end gap-2">
              <Field label={t('local_auth.name')} className="w-64">
                <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={200} />
              </Field>
              <Button type="submit" loading={busy}>
                {t('local_auth.save')}
              </Button>
            </form>
          </CardBody>
        </Card>

        <Card>
          <CardHeader title={t('access.title')} description={t('access.account_hint')} />
          <CardBody>
            <Link to="/access" className="text-[13px] text-muted underline-offset-4 hover:text-foreground hover:underline">
              {t('access.open_access')} →
            </Link>
          </CardBody>
        </Card>

        <Card>
          <CardHeader
            title={t('local_auth.sessions')}
            actions={
              <>
                <Button variant="secondary" size="sm" disabled={busy} onClick={() => void run(loadSessions)}>
                  {t('local_auth.refresh')}
                </Button>
                <Button
                  variant="danger"
                  size="sm"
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
              </>
            }
          />
          {sessions.length === 0 ? (
            <CardBody>
              <p className="py-4 text-center text-[13px] text-faint">{t('local_auth.no_sessions', 'No sessions')}</p>
            </CardBody>
          ) : (
            <ul className="divide-y divide-border">
              {sessions.map((session) => (
                <li key={session.id} className="flex items-center gap-3 px-5 py-3">
                  <div className="min-w-0 flex-1">
                    <strong className="block text-[13px] font-medium">
                      {session.current ? t('local_auth.current_session') : t('local_auth.session')}
                    </strong>
                    <p className="truncate text-xs text-muted">{session.user_agent}</p>
                    <small className="text-[11px] text-faint">
                      {session.last_seen_at || session.created_at} ·{' '}
                      {session.persistent ? t('local_auth.until_signed_out') : session.expires_at}
                    </small>
                  </div>
                  <Button
                    variant="danger"
                    size="sm"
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
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}
