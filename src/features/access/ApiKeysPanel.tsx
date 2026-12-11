import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { GlassActionButton, GlassButton } from '@/components/liquid-glass';
import { GlassInput } from '@/components/liquid-glass/glass-input';
import { copyToClipboard } from '@/utils/clipboard';
import {
  createMyKey,
  deleteMyKey,
  listMyKeys,
  type UserApiKey,
} from '@/services/api/localAuth';
import styles from './Access.module.scss';

export function ApiKeysPanel() {
  const { t } = useTranslation();
  const [keys, setKeys] = useState<UserApiKey[]>([]);
  const [keyName, setKeyName] = useState('');
  const [newToken, setNewToken] = useState('');
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  const loadKeys = useCallback(async () => {
    setKeys(await listMyKeys());
  }, []);
  useEffect(() => {
    void loadKeys().catch((err: Error) => setError(err.message));
  }, [loadKeys]);

  const createKey = async () => {
    setError('');
    const created = await createMyKey(keyName.trim() || 'default');
    setNewToken(created.token);
    setKeyName('');
    await loadKeys();
  };

  const revokeKey = async (id: string) => {
    setError('');
    try {
      await deleteMyKey(id);
      await loadKeys();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('local_auth.failed'));
    }
  };

  const copyToken = async () => {
    if (await copyToClipboard(newToken)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    }
  };

  return (
    <section className={styles.panel} aria-label={t('access.tab_keys')}>
      {error && (
        <p className="error-box" role="alert">
          {error}
        </p>
      )}
      {newToken && (
        <div className={styles.tokenBox}>
          <p className={styles.tokenHint}>{t('local_auth.key_created_once')}</p>
          <div className={styles.copyRow}>
            <code className={styles.tokenValue}>{newToken}</code>
            <GlassButton size="sm" material="tinted" className="bg-neutral-200 dark:bg-neutral-700" onClick={() => void copyToken()}>
              {copied ? t('mcp.copied') : t('common.copy')}
            </GlassButton>
          </div>
        </div>
      )}
      <form
        className={styles.createRow}
        onSubmit={(event) => {
          event.preventDefault();
        }}
      >
        <GlassInput
          aria-label={t('local_auth.key_name')}
          placeholder={t('local_auth.key_name_placeholder')}
          value={keyName}
          onValueChange={setKeyName}
          maxLength={120}
          className={styles.keyNameInput}
        />
        <GlassActionButton
          size="md"
          material="tinted"
          className="bg-[#007AFF] text-white dark:bg-[#0A84FF]"
          pendingLabel={t('local_auth.creating_key')}
          successLabel={t('local_auth.key_created')}
          errorLabel={t('local_auth.failed')}
          resetAfter={2500}
          onAction={createKey}
          onActionError={(err) =>
            setError(err instanceof Error ? err.message : t('local_auth.failed'))
          }
        >
          {t('local_auth.create_key')}
        </GlassActionButton>
      </form>
      <ul className={styles.keyList}>
        {keys.map((key) => (
          <li className={styles.keyRow} key={key.id}>
            <div className={styles.keyMeta}>
              <strong>{key.name || key.key_prefix}</strong>
              <p>
                <code>{key.key_prefix}…</code>
                {key.last_used_at ? ` · ${key.last_used_at}` : ''}
              </p>
            </div>
            <GlassButton
              size="sm"
              material="tinted"
              className="bg-red-600 text-white dark:bg-red-500"
              onClick={() => void revokeKey(key.id)}
            >
              {t('local_auth.revoke')}
            </GlassButton>
          </li>
        ))}
      </ul>
      {keys.length === 0 && <p className={styles.muted}>{t('local_auth.no_keys')}</p>}
    </section>
  );
}
