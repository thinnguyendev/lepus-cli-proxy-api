import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, CardBody, CardHeader } from '@/ui/card';
import { Input, Field, SearchInput } from '@/ui/input';
import { Button } from '@/ui/button';
import { Select } from '@/ui/select';
import { Badge } from '@/ui/badge';
import { PageHeader } from '@/ui/misc';
import { localRequest, setUserAccess, type LocalUser } from '@/services/api/localAuth';
import { useAuthStore } from '@/stores';
import { AccessPoliciesCard } from './AccessPoliciesCard';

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
      const data = await localRequest<{ users: LocalUser[]; total: number }>(`/v0/management/users?${params}`);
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
        if (password) {
          await localRequest(`/v0/management/users/${encodeURIComponent(editing.id)}/password`, 'POST', {
            temporary_password: password,
          });
        }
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
    <div>
      <PageHeader title={t('local_auth.users')} />
      {error && (
        <p role="alert" className="mb-4 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
          {error}
        </p>
      )}

      <div className="flex flex-col gap-4">
        <Card>
          <CardHeader title={t(editing ? 'local_auth.edit_user' : 'local_auth.create_user')} />
          <CardBody>
            <form onSubmit={submit} className="grid gap-3 sm:grid-cols-2">
              <Field label={t('local_auth.email')}>
                <Input type="email" autoComplete="off" required disabled={busy} value={email} onChange={(e) => setEmail(e.target.value)} />
              </Field>
              <Field label={t('local_auth.name')}>
                <Input disabled={busy} value={name} onChange={(e) => setName(e.target.value)} maxLength={200} />
              </Field>
              <Field label={t('local_auth.password')} hint={editing ? t('local_auth.password_optional') : undefined}>
                <Input
                  type="password"
                  autoComplete="new-password"
                  required={!editing}
                  minLength={8}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </Field>
              <Field label={t('local_auth.role')}>
                <Select
                  value={role}
                  onChange={(value) => setRole(value as 'admin' | 'user')}
                  options={[
                    { value: 'user', label: t('local_auth.user') },
                    { value: 'admin', label: t('local_auth.admin') },
                  ]}
                />
              </Field>
              {editing && (
                <>
                  <Field label={t('local_auth.group')}>
                    <Input
                      disabled={busy}
                      value={group}
                      onChange={(e) => setGroup(e.target.value)}
                      maxLength={64}
                      placeholder={t('local_auth.group_placeholder')}
                    />
                  </Field>
                  <label className="flex cursor-pointer items-center gap-2 self-end pb-2 text-[13px] text-muted">
                    <input type="checkbox" checked={disabled} onChange={(e) => setDisabled(e.target.checked)} className="size-3.5 accent-current" />
                    {t('local_auth.disabled')}
                  </label>
                </>
              )}
              <div className="flex gap-2 sm:col-span-2">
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
          </CardBody>
        </Card>

        <Card>
          <CardHeader
            title={t('local_auth.users')}
            description={t('local_auth.user_range', {
              start: total ? offset + 1 : 0,
              end: Math.min(offset + users.length, total),
              total,
            })}
            actions={
              <Button variant="secondary" size="sm" disabled={busy || loading} onClick={() => void run(async () => {})}>
                {t('local_auth.refresh')}
              </Button>
            }
          />
          <CardBody className="border-b border-border">
            <form
              className="flex items-end gap-2"
              onSubmit={(event) => {
                event.preventDefault();
                setOffset(0);
                setQuery(search.trim());
              }}
            >
              <SearchInput
                aria-label={t('local_auth.search_users')}
                placeholder={t('local_auth.search_users')}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                className="max-w-xs"
                clearLabel={t('common.clear', 'Clear')}
              />
              <Button type="submit" disabled={busy || loading}>
                {t('local_auth.search')}
              </Button>
            </form>
          </CardBody>
          {users.length === 0 ? (
            <CardBody>
              <p className="py-6 text-center text-[13px] text-faint">{loading ? t('common.loading', 'Loading…') : t('local_auth.no_users', 'No users')}</p>
            </CardBody>
          ) : (
            <ul className="divide-y divide-border">
              {users.map((user) => (
                <li key={user.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <strong className="truncate text-[13px] font-medium">{user.name || user.email}</strong>
                      <Badge variant={user.role === 'admin' ? 'info' : 'default'}>{t(`local_auth.${user.role}`)}</Badge>
                      {user.status === 'pending' && <Badge variant="warning">{t('local_auth.pending')}</Badge>}
                      {Boolean(user.disabled) && <Badge variant="danger">{t('local_auth.disabled')}</Badge>}
                    </div>
                    <p className="mt-0.5 truncate text-xs text-faint">
                      {user.email}
                      {user.group ? ` · ${user.group}` : ''}
                    </p>
                  </div>
                  <div className="flex shrink-0 gap-2">
                    {user.status === 'pending' && (
                      <Button
                        size="sm"
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            await setUserAccess(user.id, { status: 'active', group: user.group || '' });
                          })
                        }
                      >
                        {t('local_auth.approve')}
                      </Button>
                    )}
                    <Button
                      variant="secondary"
                      size="sm"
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
                      size="sm"
                      disabled={busy || user.id === currentUser?.id}
                      onClick={() => {
                        if (window.confirm(t('local_auth.revoke_confirm', { email: user.email }))) {
                          void run(async () => {
                            await localRequest(`/v0/management/users/${encodeURIComponent(user.id)}/sessions`, 'DELETE');
                          });
                        }
                      }}
                    >
                      {t('local_auth.revoke')}
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
          <CardBody className="flex items-center justify-between gap-2 border-t border-border">
            <Button variant="secondary" size="sm" disabled={busy || loading || offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>
              {t('local_auth.previous')}
            </Button>
            <Button variant="secondary" size="sm" disabled={busy || loading || offset + limit >= total} onClick={() => setOffset(offset + limit)}>
              {t('local_auth.next')}
            </Button>
          </CardBody>
        </Card>

        <AccessPoliciesCard />
      </div>
    </div>
  );
}
