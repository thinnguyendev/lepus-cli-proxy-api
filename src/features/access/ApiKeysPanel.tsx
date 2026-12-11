import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { GlassActionButton } from '@/components/liquid-glass';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Card, CardBody } from '@/ui/card';
import { copyToClipboard } from '@/utils/clipboard';
import { createMyKey, deleteMyKey, listMyKeys, type UserApiKey } from '@/services/api/localAuth';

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
    <section aria-label={t('access.tab_keys')}>
      {error && (
        <p role="alert" className="mb-4 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-[13px] text-danger">
          {error}
        </p>
      )}

      {newToken && (
        <Card className="mb-4 border-success/40">
          <CardBody>
            <p className="mb-2 text-[13px] text-muted">{t('local_auth.key_created_once')}</p>
            <div className="flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded-lg border border-border bg-background px-3 py-2 font-mono text-xs">
                {newToken}
              </code>
              <Button size="sm" variant="secondary" onClick={() => void copyToken()}>
                {copied ? t('mcp.copied') : t('common.copy')}
              </Button>
            </div>
          </CardBody>
        </Card>
      )}

      <form
        className="mb-5 flex flex-wrap items-end gap-2"
        onSubmit={(event) => event.preventDefault()}
      >
        <Input
          aria-label={t('local_auth.key_name')}
          placeholder={t('local_auth.key_name_placeholder')}
          value={keyName}
          onValueChange={setKeyName}
          maxLength={120}
          className="w-64"
        />
        <GlassActionButton
          size="md"
          material="tinted"
          className="bg-primary text-primary-foreground"
          pendingLabel={t('local_auth.creating_key')}
          successLabel={t('local_auth.key_created')}
          errorLabel={t('local_auth.failed')}
          resetAfter={2500}
          onAction={createKey}
          onActionError={(err) => setError(err instanceof Error ? err.message : t('local_auth.failed'))}
        >
          {t('local_auth.create_key')}
        </GlassActionButton>
      </form>

      <Card>
        {keys.length === 0 ? (
          <CardBody>
            <p className="py-6 text-center text-[13px] text-faint">{t('local_auth.no_keys')}</p>
          </CardBody>
        ) : (
          <ul className="divide-y divide-border">
            {keys.map((key) => (
              <li key={key.id} className="flex items-center gap-3 px-5 py-3">
                <div className="min-w-0 flex-1">
                  <strong className="block truncate text-[13px] font-medium">{key.name || key.key_prefix}</strong>
                  <p className="text-xs text-faint">
                    <code className="font-mono">{key.key_prefix}…</code>
                    {key.last_used_at ? ` · ${key.last_used_at}` : ''}
                  </p>
                </div>
                <Button size="sm" variant="danger" onClick={() => void revokeKey(key.id)}>
                  {t('local_auth.revoke')}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </section>
  );
}
