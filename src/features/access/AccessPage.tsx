import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { GlassTabs } from '@/components/liquid-glass';
import { ApiKeysPanel } from './ApiKeysPanel';
import { McpPanel } from './McpPanel';
import styles from './Access.module.scss';

export function AccessPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'keys' | 'mcp'>('keys');

  return (
    <div className={styles.page}>
      <div className={styles.topbar}>
        <h1 className={styles.title}>{t('access.title')}</h1>
        <GlassTabs
          aria-label={t('access.title')}
          size="md"
          value={tab}
          onValueChange={setTab}
          options={[
            { value: 'keys', label: t('access.tab_keys') },
            { value: 'mcp', label: t('access.tab_mcp') },
          ]}
        />
      </div>
      {tab === 'keys' ? <ApiKeysPanel /> : <McpPanel />}
    </div>
  );
}
