import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { Button } from '@/components/ui/Button';
import { copyToClipboard } from '@/utils/clipboard';
import styles from './McpCard.module.scss';

export function McpCard() {
  const { t } = useTranslation();
  const [copied, setCopied] = useState('');
  const endpoint = `${window.location.origin}/mcp`;
  const claudeConfig = JSON.stringify(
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
    const ok = await copyToClipboard(value);
    if (ok) {
      setCopied(slot);
      window.setTimeout(() => setCopied(''), 2000);
    }
  };

  return (
    <Card title={t('mcp.title')}>
      <p>{t('mcp.intro')}</p>
      <div className={styles.field}>
        <span className={styles.label}>{t('mcp.endpoint')}</span>
        <div className={styles.copyRow}>
          <code className={styles.value}>{endpoint}</code>
          <Button variant="secondary" onClick={() => void copy(endpoint, 'endpoint')}>
            {copied === 'endpoint' ? t('mcp.copied') : t('common.copy')}
          </Button>
        </div>
      </div>
      <div className={styles.field}>
        <span className={styles.label}>{t('mcp.claude_config')}</span>
        <pre className={styles.snippet}>{claudeConfig}</pre>
        <div className={styles.actions}>
          <Button variant="secondary" onClick={() => void copy(claudeConfig, 'config')}>
            {copied === 'config' ? t('mcp.copied') : t('common.copy')}
          </Button>
          <a className={styles.docsLink} href="/mcp" target="_blank" rel="noreferrer">
            {t('mcp.docs_link')}
          </a>
        </div>
      </div>
      <p className={styles.note}>{t('mcp.note_keys')}</p>
    </Card>
  );
}
