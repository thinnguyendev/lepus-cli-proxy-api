import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { IconRefreshCw } from '@/components/ui/icons';
import { useAuthStore, useConfigStore } from '@/stores';
import { accountRoutingApi } from '@/services/api/accountRouting';
import { notifyAuthFilesChanged } from '../authFilesEvents';
import styles from './AccountRoutingPanel.module.scss';

export function ZaiAccountSync({
  onSynced,
  disabled,
}: {
  onSynced: () => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const apiBase = useAuthStore((s) => s.apiBase);
  const managementKey = useAuthStore((s) => s.managementKey);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const generation = useRef(0);
  useEffect(() => {
    const current = ++generation.current;
    setBusy(false);
    setMessage('');
    setError('');
    return () => {
      generation.current = current + 1;
    };
  }, [apiBase, managementKey]);
  const sync = async () => {
    if (busy) return;
    const current = generation.current;
    setBusy(true);
    setMessage('');
    setError('');
    try {
      const result = await accountRoutingApi.syncZai();
      if (current !== generation.current) return;
      useConfigStore.getState().clearCache('account-routing');
      setMessage(t('accountRouting.synced', result));
      notifyAuthFilesChanged();
      onSynced();
    } catch (err) {
      if (current === generation.current) setError(String(err));
    } finally {
      if (current === generation.current) setBusy(false);
    }
  };
  return (
    <div className={styles.syncRow}>
      {message && (
        <span role="status" className={styles.hint}>
          {message}
        </span>
      )}
      {error && (
        <span role="alert" className={styles.error}>
          {error}
        </span>
      )}
      <Button
        size="sm"
        variant="secondary"
        loading={busy}
        disabled={disabled}
        onClick={() => void sync()}
      >
        <IconRefreshCw size={14} />
        {t('accountRouting.sync_short')}
      </Button>
    </div>
  );
}
