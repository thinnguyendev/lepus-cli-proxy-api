import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Tabs } from '@/ui/tabs';
import { PageHeader } from '@/ui/misc';
import { ApiKeysPanel } from './ApiKeysPanel';
import { McpPanel } from './McpPanel';

export function AccessPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'keys' | 'mcp'>('keys');

  return (
    <div>
      <PageHeader title={t('access.title')} />
      <Tabs
        aria-label={t('access.title')}
        size="lg"
        value={tab}
        onChange={setTab}
        options={[
          { value: 'keys', label: t('access.tab_keys') },
          { value: 'mcp', label: t('access.tab_mcp') },
        ]}
        className="mb-6"
      />
      {tab === 'keys' ? <ApiKeysPanel /> : <McpPanel />}
    </div>
  );
}
