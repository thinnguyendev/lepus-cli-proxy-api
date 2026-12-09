import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { apiClient } from '@/services/api/client';
import { useConfigStore } from '@/stores';
import { getCompatibilityBranding } from '../compatibilityBranding';

export function CompatibilityBrandActions({
  name,
  disabled,
}: {
  name: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const branding = getCompatibilityBranding(name);
  const [state, setState] = useState<'idle' | 'loading' | 'success' | 'error'>('idle');
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    []
  );
  if (!branding) return null;

  const refresh = async () => {
    if (timer.current) clearTimeout(timer.current);
    setState('loading');
    try {
      await apiClient.post('/openai-compatibility/refresh-models', { name: branding.key });
      setState('success');
      void useConfigStore
        .getState()
        .fetchConfig(true)
        .catch(() => {});
      timer.current = setTimeout(() => setState('idle'), 1600);
    } catch {
      setState('error');
    }
  };
  return (
    <Button
      size="sm"
      variant="secondary"
      disabled={disabled}
      loading={state === 'loading'}
      onClick={(event) => {
        event.stopPropagation();
        void refresh();
      }}
    >
      {t(
        `local_auth.${state === 'loading' ? 'refreshing_models' : state === 'success' ? 'models_refreshed' : state === 'error' ? 'retry_refresh' : 'refresh_models'}`
      )}
    </Button>
  );
}
