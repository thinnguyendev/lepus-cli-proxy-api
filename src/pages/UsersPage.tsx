import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Input';
import { Button } from '@/components/ui/Button';
import { localRequest, setUserAccess, type LocalUser } from '@/services/api/localAuth';
import { useAuthStore } from '@/stores';
import { AccessPoliciesCard } from './AccessPoliciesCard';
import styles from './LocalAccount.module.scss';

export function UsersPage() {
  const { t } = useTranslation();
  const currentUser = useAuthStore((state) => state.localUser);
  const [users, setUsers] = useState<LocalUser[]>([]);
  const [editing, setEditing] = useState<LocalUser | null>(null);
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<'admin' | 'user'>('user');
  const [disabled, setDisabled] = useState(false);
  const [group, setGroup] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [query, setQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const requestId = useRef(0);
  const limit = 20;
  const load = useCallback(async () => {
    const id = ++requestId.current;
    setLoading(true);
    try {
      const params = new URLSearchParams({ query, offset: String(offset), limit: String(limit) });
      const data = await localRequest<{ users: LocalUser[]; total: number }>(
        `/v0/management/users?${params}`
      );
      if (id !== requestId.current) return;
      if (offset > 0 && offset >= data.total) {
        setOffset(Math.max(0, Math.floor((data.total - 1) / limit) * limit));
        return;
      }
      setUsers(data.users.map((user) => ({ ...user, name: user.name || user.display_name })));
      setTotal(data.total);
    } finally {
      if (id === requestId.current) setLoading(false);
    }
  }, [query, offset]);
  useEffect(() => {
    setError('');
    void load().catch((err: Error) => setError(err.message));
    return () => {
      requestId.current += 1;
    };
  }, [load]);
  const reset = () => {
    setEditing(null);
    setEmail('');
    setName('');
    setPassword('');
    setRole('user');
    setDisabled(false);
    setGroup('');
  };
  const run = async (work: () => Promise<void>) => {
    setBusy(true);
    setError('');
    try {
      await work();
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('local_auth.failed'));
    } finally {
      setBusy(false);
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      if (editing) {
        await localRequest(`/v0/management/users/${encodeURIComponent(editing.id)}`, 'PATCH', {
          role,
          disabled,
          email: email.trim().toLowerCase(),
          name,
        });
        if (password)
          await localRequest(
            `/v0/management/users/${encodeURIComponent(editing.id)}/password`,
            'POST',
            { temporary_password: password }
          );
        await setUserAccess(editing.id, {
          status: editing.status === 'pending' ? 'pending' : 'active',
          group: group.trim(),
        });
      } else {
        await localRequest('/v0/management/users', 'POST', {
          email: email.trim().toLowerCase(),
          display_name: name,
          role,
          password,
        });
      }
      reset();
      await useAuthStore.getState().refreshLocalUser();
    });
  };
  return (
    <div className={styles.page}>
      <h1 className={styles.pageTitle}>{t('local_auth.users')}</h1>
      {error && (
        <p className="error-box" role="alert">
          {error}
        </p>
      )}
      <Card title={t(editing ? 'local_auth.edit_user' : 'local_auth.create_user')}>
        <form onSubmit={submit}>
          <Input
            label={t('local_auth.email')}
            type="email"
            autoComplete="off"
            required
            disabled={busy}
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
          <Input
            label={t('local_auth.name')}
            disabled={busy}
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={200}
          />
          <Input
            label={t('local_auth.password')}
            type="password"
            autoComplete="new-password"
            required={!editing}
            minLength={8}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint={editing ? t('local_auth.password_optional') : undefined}
          />
          <label className="form-group">
            {t('local_auth.role')}
            <select
              className="input"
              value={role}
              onChange={(e) => setRole(e.target.value as 'admin' | 'user')}
            >
              <option value="user">{t('local_auth.user')}</option>
              <option value="admin">{t('local_auth.admin')}</option>
            </select>
          </label>
          {editing && (
            <>
              <Input
                label={t('local_auth.group')}
                disabled={busy}
                value={group}
                onChange={(e) => setGroup(e.target.value)}
                maxLength={64}
                placeholder={t('local_auth.group_placeholder')}
              />
              <label className={styles.row}>
                <span>{t('local_auth.disabled')}</span>
                <input
                  type="checkbox"
                  checked={disabled}
                  onChange={(e) => setDisabled(e.target.checked)}
                />
              </label>
            </>
          )}
          <div className={styles.actions}>
            <Button type="submit" loading={busy}>
              {t('local_auth.save')}
            </Button>
            {editing && (
              <Button variant="secondary" disabled={busy} onClick={reset}>
                {t('local_auth.cancel')}
              </Button>
            )}
          </div>
        </form>
      </Card>
      <Card title={t('local_auth.users')}>
        <form
          className={styles.searchControls}
          onSubmit={(event) => {
            event.preventDefault();
            setOffset(0);
            setQuery(search.trim());
          }}
        >
          <Input
            label={t('local_auth.search_users')}
            type="search"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <Button type="submit" disabled={busy || loading}>
            {t('local_auth.search')}
          </Button>
        </form>
        <Button
          variant="secondary"
          disabled={busy || loading}
          onClick={() => void run(async () => {})}
        >
          {t('local_auth.refresh')}
        </Button>
        <p role="status">
          {t('local_auth.user_range', {
            start: total ? offset + 1 : 0,
            end: Math.min(offset + users.length, total),
            total,
          })}
        </p>
        {users.map((user) => (
          <div className={styles.row} key={user.id}>
            <div>
              <strong>{user.name || user.email}</strong>
              <p>
                {user.email} · {t(`local_auth.${user.role}`)}{' '}
                {user.status === 'pending' ? `· ${t('local_auth.pending')}` : ''}
                {user.group ? `· ${user.group}` : ''}{' '}
                {user.disabled ? `· ${t('local_auth.disabled')}` : ''}
              </p>
            </div>
            <div className={styles.actions}>
              {user.status === 'pending' && (
                <Button
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await setUserAccess(user.id, {
                        status: 'active',
                        group: user.group || '',
                      });
                    })
                  }
                >
                  {t('local_auth.approve')}
                </Button>
              )}
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => {
                  setEditing(user);
                  setEmail(user.email);
                  setName(user.name || '');
                  setRole(user.role);
                  setDisabled(Boolean(user.disabled));
                  setGroup(user.group || '');
                  setPassword('');
                }}
              >
                {t('local_auth.edit_user')}
              </Button>
              <Button
                variant="danger"
                disabled={busy || user.id === currentUser?.id}
                onClick={() => {
                  if (window.confirm(t('local_auth.revoke_confirm', { email: user.email })))
                    void run(async () => {
                      await localRequest(
                        `/v0/management/users/${encodeURIComponent(user.id)}/sessions`,
                        'DELETE'
                      );
                    });
                }}
              >
                {t('local_auth.revoke')}
              </Button>
            </div>
          </div>
        ))}
        <div className={styles.actions}>
          <Button
            variant="secondary"
            disabled={busy || loading || offset === 0}
            onClick={() => setOffset(Math.max(0, offset - limit))}
          >
            {t('local_auth.previous')}
          </Button>
          <Button
            variant="secondary"
            disabled={busy || loading || offset + limit >= total}
            onClick={() => setOffset(offset + limit)}
          >
            {t('local_auth.next')}
          </Button>
        </div>
      </Card>
      <AccessPoliciesCard />
    </div>
  );
}
