import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { GlassButton } from '@/components/liquid-glass';
import { copyToClipboard } from '@/utils/clipboard';
import styles from './Access.module.scss';

export function McpPanel() {
  const { t } = useTranslation();
  const [copied, setCopied] = useState('');
  const endpoint = `${window.location.origin}/mcp`;
  const clientConfig = JSON.stringify(
    {
      mcpServers: {
        'image-studio': {
          type: 'http',
          url: endpoint,
          headers: { Authorization: 'Bearer <your-account-api-key>' },
        },
      },
    },
    null,
    2,
  );

  const copy = async (value: string, slot: string) => {
    if (await copyToClipboard(value)) {
      setCopied(slot);
      window.setTimeout(() => setCopied(''), 2000);
    }
  };

  return (
    <section className={styles.panel} aria-label={t('access.tab_mcp')}>
      <p className={styles.muted}>{t('mcp.intro')}</p>
      <div className={styles.field}>
        <span className={styles.label}>{t('mcp.endpoint')}</span>
        <div className={styles.copyRow}>
          <code className={styles.value}>{endpoint}</code>
          <GlassButton
            size="sm"
            material="tinted"
            className="bg-neutral-200 dark:bg-neutral-700"
            onClick={() => void copy(endpoint, 'endpoint')}
          >
            {copied === 'endpoint' ? t('mcp.copied') : t('common.copy')}
          </GlassButton>
        </div>
      </div>
      <div className={styles.field}>
        <span className={styles.label}>{t('mcp.claude_config')}</span>
        <pre className={styles.snippet}>{clientConfig}</pre>
        <div className={styles.actionRow}>
          <GlassButton
            size="sm"
            material="tinted"
            className="bg-neutral-200 dark:bg-neutral-700"
            onClick={() => void copy(clientConfig, 'config')}
          >
            {copied === 'config' ? t('mcp.copied') : t('common.copy')}
          </GlassButton>
          <GlassButton size="sm" asChild>
            <a href="/mcp" target="_blank" rel="noreferrer">
              {t('mcp.docs_link')}
            </a>
          </GlassButton>
        </div>
      </div>
      <p className={styles.muted}>{t('mcp.note_keys')}</p>
    </section>
  );
}
