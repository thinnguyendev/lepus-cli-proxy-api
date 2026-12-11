import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, CardBody, CardHeader } from '@/ui/card';
import { Input, Field } from '@/ui/input';
import { Button } from '@/ui/button';
import { Select } from '@/ui/select';
import {
  deleteAccessPolicy,
  listAccessPolicies,
  upsertAccessPolicy,
  type AccessPolicy,
} from '@/services/api/localAuth';

function parseList(value: string): string[] {
  return value
    .split(/[\n,]/)
    .map((item) => item.trim())
    .filter(Boolean);
}

export function AccessPoliciesCard() {
  const { t } = useTranslation();
  const [policies, setPolicies] = useState<AccessPolicy[]>([]);
  const [subjectType, setSubjectType] = useState<'account' | 'group'>('group');
  const [subjectId, setSubjectId] = useState('');
  const [providers, setProviders] = useState('');
  const [models, setModels] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setPolicies(await listAccessPolicies());
  }, []);
  useEffect(() => {
    void load().catch((err: Error) => setError(err.message));
  }, [load]);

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
      await upsertAccessPolicy({
        subject_type: subjectType,
        subject_id: subjectId.trim(),
        allowed_providers: parseList(providers),
        allowed_models: parseList(models),
      });
      setSubjectId('');
      setProviders('');
      setModels('');
    });
  };

  return (
    <Card>
      <CardHeader title={t('local_auth.policies')} />
      <CardBody className="border-b border-border">
        {error && (
          <p role="alert" className="mb-3 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
            {error}
          </p>
        )}
        <form onSubmit={submit} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-[1fr_2fr]">
            <Field label={t('local_auth.policy_subject_type')}>
              <Select
                value={subjectType}
                onChange={(value) => setSubjectType(value as 'account' | 'group')}
                options={[
                  { value: 'group', label: t('local_auth.policy_subject_group') },
                  { value: 'account', label: t('local_auth.policy_subject_account') },
                ]}
              />
            </Field>
            <Field label={subjectType === 'group' ? t('local_auth.policy_subject_group_id') : t('local_auth.policy_subject_account_id')}>
              <Input
                required
                disabled={busy}
                value={subjectId}
                onChange={(e) => setSubjectId(e.target.value)}
                placeholder={subjectType === 'group' ? t('local_auth.group_placeholder') : t('local_auth.user_id_placeholder')}
              />
            </Field>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label={t('local_auth.policy_providers')}>
              <Input disabled={busy} value={providers} onChange={(e) => setProviders(e.target.value)} placeholder={t('local_auth.policy_list_placeholder')} />
            </Field>
            <Field label={t('local_auth.policy_models')}>
              <Input disabled={busy} value={models} onChange={(e) => setModels(e.target.value)} placeholder={t('local_auth.policy_list_placeholder')} />
            </Field>
          </div>
          <p className="text-xs text-faint">{t('local_auth.policy_hint')}</p>
          <div>
            <Button type="submit" loading={busy}>
              {t('local_auth.save_policy')}
            </Button>
          </div>
        </form>
      </CardBody>
      {policies.length === 0 ? (
        <CardBody>
          <p className="py-4 text-center text-[13px] text-faint">{t('local_auth.no_policies')}</p>
        </CardBody>
      ) : (
        <ul className="divide-y divide-border">
          {policies.map((policy) => (
            <li key={policy.id} className="flex items-center gap-3 px-5 py-3">
              <div className="min-w-0 flex-1">
                <strong className="block truncate text-[13px] font-medium">
                  {policy.subject_type === 'group'
                    ? `${t('local_auth.policy_subject_group')}: ${policy.subject_id}`
                    : `${t('local_auth.policy_subject_account')}: ${policy.subject_id.slice(0, 8)}…`}
                </strong>
                <p className="mt-0.5 truncate text-xs text-faint">
                  {t('local_auth.policy_providers')}: {policy.allowed_providers.length ? policy.allowed_providers.join(', ') : '—'}
                  {' · '}
                  {t('local_auth.policy_models')}:{' '}
                  {policy.allowed_models.length
                    ? policy.allowed_models.slice(0, 6).join(', ') + (policy.allowed_models.length > 6 ? '…' : '')
                    : '—'}
                </p>
              </div>
              <Button
                variant="danger"
                size="sm"
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    await deleteAccessPolicy(policy.subject_type, policy.subject_id);
                  })
                }
              >
                {t('local_auth.delete')}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
