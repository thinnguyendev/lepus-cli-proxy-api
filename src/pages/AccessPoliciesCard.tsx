import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Input';
import { Button } from '@/components/ui/Button';
import {
  deleteAccessPolicy,
  listAccessPolicies,
  upsertAccessPolicy,
  type AccessPolicy,
} from '@/services/api/localAuth';
import styles from './LocalAccount.module.scss';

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
    <Card title={t('local_auth.policies')}>
      {error && (
        <p className="error-box" role="alert">
          {error}
        </p>
      )}
      <form onSubmit={submit}>
        <div className={styles.row}>
          <label className="form-group" style={{ flex: 1 }}>
            {t('local_auth.policy_subject_type')}
            <select
              className="input"
              value={subjectType}
              onChange={(e) => setSubjectType(e.target.value as 'account' | 'group')}
            >
              <option value="group">{t('local_auth.policy_subject_group')}</option>
              <option value="account">{t('local_auth.policy_subject_account')}</option>
            </select>
          </label>
          <div style={{ flex: 2 }}>
            <Input
              label={
                subjectType === 'group'
                  ? t('local_auth.policy_subject_group_id')
                  : t('local_auth.policy_subject_account_id')
              }
              required
              disabled={busy}
              value={subjectId}
              onChange={(e) => setSubjectId(e.target.value)}
              placeholder={
                subjectType === 'group' ? t('local_auth.group_placeholder') : t('local_auth.user_id_placeholder')
              }
            />
          </div>
        </div>
        <Input
          label={t('local_auth.policy_providers')}
          disabled={busy}
          value={providers}
          onChange={(e) => setProviders(e.target.value)}
          placeholder={t('local_auth.policy_list_placeholder')}
        />
        <Input
          label={t('local_auth.policy_models')}
          disabled={busy}
          value={models}
          onChange={(e) => setModels(e.target.value)}
          placeholder={t('local_auth.policy_list_placeholder')}
        />
        <p>
          <small>{t('local_auth.policy_hint')}</small>
        </p>
        <div className={styles.actions}>
          <Button type="submit" loading={busy}>
            {t('local_auth.save_policy')}
          </Button>
        </div>
      </form>
      {policies.map((policy) => (
        <div className={styles.row} key={policy.id}>
          <div>
            <strong>
              {policy.subject_type === 'group'
                ? `${t('local_auth.policy_subject_group')}: ${policy.subject_id}`
                : `${t('local_auth.policy_subject_account')}: ${policy.subject_id.slice(0, 8)}…`}
            </strong>
            <p>
              {t('local_auth.policy_providers')}: {policy.allowed_providers.length ? policy.allowed_providers.join(', ') : '—'}
              {' · '}
              {t('local_auth.policy_models')}:{' '}
              {policy.allowed_models.length ? policy.allowed_models.slice(0, 6).join(', ') + (policy.allowed_models.length > 6 ? '…' : '') : '—'}
            </p>
          </div>
          <Button
            variant="danger"
            disabled={busy}
            onClick={() =>
              void run(async () => {
                await deleteAccessPolicy(policy.subject_type, policy.subject_id);
              })
            }
          >
            {t('local_auth.delete')}
          </Button>
        </div>
      ))}
      {policies.length === 0 && <p>{t('local_auth.no_policies')}</p>}
    </Card>
  );
}
