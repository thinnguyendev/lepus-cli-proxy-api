import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Modal } from '@/components/ui/Modal';
import { Input } from '@/components/ui/Input';
import { Button } from '@/components/ui/Button';
import { Select } from '@/components/ui/Select';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { useAuthStore, useConfigStore, useNotificationStore } from '@/stores';
import { accountRoutingApi, type AccountRoutingSettings } from '@/services/api/accountRouting';
import styles from './AccountRoutingPanel.module.scss';

export function AccountRoutingPanel({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const formId = useId();
  const apiBase = useAuthStore((s) => s.apiBase);
  const managementKey = useAuthStore((s) => s.managementKey);
  const showNotification = useNotificationStore((s) => s.showNotification);
  const [settings, setSettings] = useState<AccountRoutingSettings>();
  const [initial, setInitial] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const generation = useRef(0);

  useEffect(() => {
    const current = ++generation.current;
    if (!open) return;
    setSettings(undefined);
    setError('');
    setBusy(false);
    void accountRoutingApi.get().then(
      (value) => {
        if (current !== generation.current) return;
        setSettings(value);
        setInitial(JSON.stringify(value));
      },
      (err: unknown) => {
        if (current === generation.current) setError(String(err));
      }
    );
    return () => {
      generation.current = current + 1;
    };
  }, [open, apiBase, managementKey]);

  const save = async () => {
    if (!settings || busy) return;
    const current = generation.current;
    setBusy(true);
    setError('');
    try {
      await accountRoutingApi.save(settings);
      if (current !== generation.current) return;
      useConfigStore.getState().clearCache('account-routing');
      showNotification(t('accountRouting.saved'), 'success');
      onClose();
    } catch (err) {
      if (current === generation.current) setError(String(err));
    } finally {
      if (current === generation.current) setBusy(false);
    }
  };
  const dirty = settings && JSON.stringify(settings) !== initial;
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('accountRouting.title')}
      width={680}
      closeDisabled={busy}
      footer={
        <>
          <Button variant="secondary" disabled={busy} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} loading={busy} disabled={!settings || !dirty}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <p className={styles.intro}>{t('accountRouting.subtitle')}</p>
      {error && (
        <div className={styles.error} role="alert">
          {error}
        </div>
      )}
      {!settings && !error && <p role="status">{t('accountRouting.loading')}</p>}
      {settings && (
        <form
          id={formId}
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <div className={styles.fields}>
            <div className={styles.field}>
              <label id={`${formId}-strategy`}>{t('accountRouting.strategy')}</label>
              <Select
                value={settings.strategy}
                disabled={busy}
                ariaLabelledBy={`${formId}-strategy`}
                options={['round-robin', 'fill-first', 'weighted-round-robin'].map((value) => ({
                  value,
                  label: t(`accountRouting.${value}`),
                }))}
                onChange={(strategy) => setSettings({ ...settings, strategy })}
              />
            </div>
            <Input
              type="number"
              min={1}
              max={100}
              required
              label={t('accountRouting.batch_short')}
              hint={t('accountRouting.batch_hint')}
              value={settings.batch_size}
              disabled={busy || settings.strategy !== 'round-robin'}
              onChange={(e) => setSettings({ ...settings, batch_size: Number(e.target.value) })}
            />
          </div>
          <div className={styles.pool}>
            <ToggleSwitch
              checked={settings.max_credentials === 0}
              disabled={busy}
              label={t('accountRouting.all_accounts')}
              ariaLabel={t('accountRouting.all_accounts')}
              onChange={(all) => setSettings({ ...settings, max_credentials: all ? 0 : 1 })}
            />
            <p className={styles.hint}>{t('accountRouting.pool_hint')}</p>
            {settings.max_credentials > 0 && (
              <Input
                type="number"
                min={1}
                required
                label={t('accountRouting.limit_short')}
                value={settings.max_credentials}
                disabled={busy}
                onChange={(e) =>
                  setSettings({ ...settings, max_credentials: Number(e.target.value) })
                }
              />
            )}
          </div>
          <details className={styles.advanced}>
            <summary>{t('accountRouting.advanced')}</summary>
            <div className={styles.fields}>
              <Input
                type="number"
                min={0}
                max={10}
                required
                label={t('accountRouting.retry_short')}
                value={settings.retry_rounds}
                disabled={busy}
                onChange={(e) => setSettings({ ...settings, retry_rounds: Number(e.target.value) })}
              />
              <Input
                type="number"
                min={0}
                max={3600}
                required
                label={t('accountRouting.wait_short')}
                value={settings.cooldown_wait_seconds}
                disabled={busy}
                onChange={(e) =>
                  setSettings({ ...settings, cooldown_wait_seconds: Number(e.target.value) })
                }
              />
              <Input
                type="number"
                min={1}
                max={8}
                required
                label={t('accountRouting.concurrency_short')}
                hint={t('accountRouting.concurrency_hint')}
                value={settings.zai_concurrency}
                disabled={busy}
                onChange={(e) =>
                  setSettings({ ...settings, zai_concurrency: Number(e.target.value) })
                }
              />
            </div>
            <ToggleSwitch
              checked={settings.session_affinity}
              disabled={busy}
              label={t('accountRouting.affinity_short')}
              ariaLabel={t('accountRouting.affinity_short')}
              onChange={(session_affinity) => setSettings({ ...settings, session_affinity })}
            />
          </details>
        </form>
      )}
    </Modal>
  );
}
