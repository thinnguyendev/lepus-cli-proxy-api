import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/ui/button';
import { Card, CardBody, CardHeader } from '@/ui/card';
import { copyToClipboard } from '@/utils/clipboard';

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
    <section aria-label={t('access.tab_mcp')}>
      <p className="mb-4 max-w-2xl text-[13px] text-muted">{t('mcp.intro')}</p>

      <Card className="mb-4">
        <CardHeader title={t('mcp.endpoint')} />
        <CardBody>
          <div className="flex items-center gap-2">
            <code className="min-w-0 flex-1 break-all rounded-lg border border-border bg-background px-3 py-2 font-mono text-xs">
              {endpoint}
            </code>
            <Button size="sm" variant="secondary" onClick={() => void copy(endpoint, 'endpoint')}>
              {copied === 'endpoint' ? t('mcp.copied') : t('common.copy')}
            </Button>
          </div>
        </CardBody>
      </Card>

      <Card className="mb-4">
        <CardHeader title={t('mcp.claude_config')} />
        <CardBody>
          <pre className="overflow-x-auto rounded-lg border border-border bg-background p-3 font-mono text-xs leading-5">
            {clientConfig}
          </pre>
          <div className="mt-3 flex gap-2">
            <Button size="sm" variant="secondary" onClick={() => void copy(clientConfig, 'config')}>
              {copied === 'config' ? t('mcp.copied') : t('common.copy')}
            </Button>
            <Button size="sm" variant="outline" onClick={() => window.open('/mcp', '_blank', 'noreferrer')}>
              {t('mcp.docs_link')}
            </Button>
          </div>
        </CardBody>
      </Card>

      <p className="text-[13px] text-faint">{t('mcp.note_keys')}</p>
    </section>
  );
}
