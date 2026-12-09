import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Card } from '@/components/ui/Card';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Input';
import { ToggleSwitch } from '@/components/ui/ToggleSwitch';
import { useAuthStore } from '@/stores';
import { useThemeStore } from '@/stores/useThemeStore';
import { useModelsStore } from '@/stores/useModelsStore';
import { useConfigStore } from '@/stores/useConfigStore';
import {
  modelAccessApi,
  type ModelAccessPolicy,
  type ModelAccessState,
} from '@/services/api/modelAccess';
import { PROVIDER_LOGOS, type ProviderBrandLogo } from '../brandLogos';
import qwenLogo from '@/assets/icons/qwen.svg';
import zaiLogo from '@/assets/icons/zai.svg';
import glmLogo from '@/assets/icons/glm.svg';
import iflowLogo from '@/assets/icons/iflow.svg';
import antigravityLogo from '@/assets/icons/antigravity.svg';
import deepseekLogo from '@/assets/icons/deepseek.svg';
import opencodeLogo from '@/assets/icons/opencode.svg';
import minimaxLogo from '@/assets/icons/minimax.svg';
import styles from './ModelAccessPanel.module.scss';

const EXTRA_LOGOS: Record<string, ProviderBrandLogo> = {
  qwen: { src: qwenLogo },
  zai: { src: zaiLogo },
  glm: { src: glmLogo },
  iflow: { src: iflowLogo },
  antigravity: { src: antigravityLogo },
  deepseek: { src: deepseekLogo },
  opencode: { src: opencodeLogo, transparent: true },
  minimax: { src: minimaxLogo },
};

const BRAND_ALIASES: Array<[string, string]> = [
  ['gemini', 'gemini'],
  ['claude', 'claude'],
  ['codex', 'codex'],
  ['vertex', 'vertex'],
  ['openai', 'openaiCompatibility'],
  ['gpt', 'openaiCompatibility'],
  ['grok', 'xai'],
  ['xai', 'xai'],
  ['kimi', 'kimi'],
  ['qwen', 'qwen'],
  ['iflow', 'iflow'],
  ['antigravity', 'antigravity'],
  ['deepseek', 'deepseek'],
  ['opencode', 'opencode'],
  ['minimax', 'minimax'],
  ['glm', 'glm'],
  ['zai', 'zai'],
  ['meta', 'meta'],
  ['llama', 'meta'],
];

function providerLogo(name: string): ProviderBrandLogo | undefined {
  const key = name.toLowerCase();
  if (key in PROVIDER_LOGOS) return PROVIDER_LOGOS[key as keyof typeof PROVIDER_LOGOS];
  if (key in EXTRA_LOGOS) return EXTRA_LOGOS[key];
  for (const [needle, brand] of BRAND_ALIASES) {
    if (key.includes(needle)) {
      return (
        PROVIDER_LOGOS[brand as keyof typeof PROVIDER_LOGOS] ?? EXTRA_LOGOS[brand]
      );
    }
  }
  return undefined;
}

function normalizeSet(values: string[] | undefined): Set<string> {
  return new Set((values ?? []).map((item) => item.toLowerCase()));
}

export function ModelAccessPanel() {
  const { t } = useTranslation();
  const apiBase = useAuthStore((s) => s.apiBase);
  const managementKey = useAuthStore((s) => s.managementKey);
  const resolvedTheme = useThemeStore((s) => s.resolvedTheme);
  const [state, setState] = useState<ModelAccessState>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState('');
  const [customModel, setCustomModel] = useState('');
  const [activeProvider, setActiveProvider] = useState('');
  const generation = useRef(0);

  useEffect(() => {
    const current = ++generation.current;
    setState(undefined);
    setError('');
    setBusy(false);
    void modelAccessApi.get().then(
      (value) => {
        if (generation.current === current) setState(value);
      },
      (err: unknown) => {
        if (generation.current === current) setError(String(err));
      }
    );
    return () => {
      generation.current = current + 1;
    };
  }, [apiBase, managementKey]);

  const disabledProviders = useMemo(
    () => normalizeSet(state?.policy['disabled-providers']),
    [state]
  );
  const disabledModels = useMemo(() => normalizeSet(state?.policy['disabled-models']), [state]);

  const providers = useMemo(
    () =>
      Array.from(
        new Set([...Object.keys(state?.catalog ?? {}), ...(state?.policy['disabled-providers'] ?? [])])
      ).sort((a, b) => a.localeCompare(b)),
    [state]
  );

  useEffect(() => {
    if (!providers.length) return;
    if (!activeProvider || !providers.includes(activeProvider)) {
      setActiveProvider(providers[0]);
    }
  }, [providers, activeProvider]);

  const allModels = useMemo(
    () => new Set(Object.values(state?.catalog ?? {}).flat().map((id) => id.toLowerCase())),
    [state]
  );
  const orphanModels = useMemo(
    () =>
      (state?.policy['disabled-models'] ?? []).filter((id) => !allModels.has(id.toLowerCase())),
    [state, allModels]
  );

  const totalModels = useMemo(
    () =>
      new Set(
        [...Object.values(state?.catalog ?? {}).flat(), ...(state?.policy['disabled-models'] ?? [])].map(
          (id) => id.toLowerCase()
        )
      ).size,
    [state]
  );
  const enabledProviders = providers.filter((id) => !disabledProviders.has(id.toLowerCase())).length;
  const enabledModels = totalModels - disabledModels.size;

  const savePolicy = async (policy: ModelAccessPolicy) => {
    if (!state || busy) return;
    const current = generation.current;
    setBusy(true);
    setError('');
    try {
      await modelAccessApi.save(policy);
      if (generation.current !== current) return;
      useModelsStore.getState().clearCache();
      useConfigStore.getState().clearCache('model-access');
      const value = await modelAccessApi.get();
      if (generation.current === current) {
        setState(value);
        setCustomModel('');
      }
    } catch (err) {
      if (generation.current === current) setError(String(err));
    } finally {
      if (generation.current === current) setBusy(false);
    }
  };

  const toggleIn = (key: 'disabled-providers' | 'disabled-models', id: string, enabled: boolean) => {
    if (!state) return;
    const values = state.policy[key] ?? [];
    const next = enabled
      ? values.filter((item) => item.toLowerCase() !== id.toLowerCase())
      : [...values.filter((item) => item.toLowerCase() !== id.toLowerCase()), id];
    void savePolicy({
      'disabled-providers': state.policy['disabled-providers'] ?? [],
      'disabled-models': state.policy['disabled-models'] ?? [],
      [key]: next,
    });
  };

  const setAllModels = (providerModels: string[], enable: boolean) => {
    if (!state) return;
    const scope = new Set(providerModels.map((id) => id.toLowerCase()));
    const current = state.policy['disabled-models'] ?? [];
    const next = enable
      ? current.filter((item) => !scope.has(item.toLowerCase()))
      : [
          ...current.filter((item) => !scope.has(item.toLowerCase())),
          ...providerModels.filter((id) => !disabledModels.has(id.toLowerCase())),
        ];
    void savePolicy({
      'disabled-providers': state.policy['disabled-providers'] ?? [],
      'disabled-models': next,
    });
  };

  const renderProviderIcon = (id: string, size: number) => {
    const logo = providerLogo(id);
    if (!logo) {
      return (
        <span className={styles.providerLetter} style={{ width: size, height: size }} aria-hidden="true">
          {id.slice(0, 1).toUpperCase()}
        </span>
      );
    }
    const src = resolvedTheme === 'dark' && logo.darkSrc ? logo.darkSrc : logo.src;
    return (
      <img src={src} alt="" width={size} height={size} className={styles.providerIcon} aria-hidden="true" />
    );
  };

  const active = activeProvider;
  const activeModels = (state?.catalog?.[active] ?? []).slice().sort((a, b) => a.localeCompare(b));
  const loweredQuery = query.trim().toLowerCase();
  const visibleModels = loweredQuery
    ? activeModels.filter((id) => id.toLowerCase().includes(loweredQuery))
    : activeModels;
  const activeDisabled = disabledProviders.has(active.toLowerCase());
  const activeEnabledCount = activeModels.filter((id) => !disabledModels.has(id.toLowerCase())).length;

  const matchCount = (provider: string) => {
    if (!loweredQuery) return 0;
    if (provider.toLowerCase().includes(loweredQuery)) return 1;
    return (state?.catalog?.[provider] ?? []).filter((id) =>
      id.toLowerCase().includes(loweredQuery)
    ).length;
  };

  return (
    <Card title={t('modelAccess.title')}>
      <p>{t('modelAccess.description')}</p>
      {error && <div role="alert">{error}</div>}
      <section aria-label={t('modelAccess.manage')}>
        {!state && !error && <p role="status">{t('modelAccess.loading')}</p>}
        {state && (
          <div className={styles.content}>
            <div className={styles.toolbar}>
              <div className={styles.stats}>
                <span className={styles.statChip}>
                  {t('modelAccess.stats_providers_enabled', {
                    enabled: enabledProviders,
                    total: providers.length,
                  })}
                </span>
                <span className={styles.statChip}>
                  {t('modelAccess.stats_models_enabled', {
                    enabled: Math.max(enabledModels, 0),
                    total: totalModels,
                  })}
                </span>
              </div>
              <Input
                label={t('modelAccess.filter')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>

            <div className={styles.tabs} role="tablist" aria-label={t('modelAccess.providers')}>
              {providers.map((id) => {
                const off = disabledProviders.has(id.toLowerCase());
                const matches = matchCount(id);
                return (
                  <button
                    key={id}
                    type="button"
                    role="tab"
                    aria-selected={active === id}
                    className={`${styles.tab} ${active === id ? styles.tabActive : ''} ${
                      off ? styles.tabDisabled : ''
                    }`}
                    onClick={() => setActiveProvider(id)}
                  >
                    {renderProviderIcon(id, 18)}
                    <span className={styles.tabName}>{id}</span>
                    <span className={styles.tabCount}>
                      {loweredQuery && matches > 0
                        ? `${matches}/${(state.catalog[id] ?? []).length}`
                        : (state.catalog[id] ?? []).length}
                    </span>
                  </button>
                );
              })}
            </div>

            {active && (
              <div
                className={styles.providerPanel}
                role="tabpanel"
                aria-label={active}
              >
                <div className={styles.providerHeader}>
                  <div className={styles.providerIdentity}>
                    {renderProviderIcon(active, 28)}
                    <div>
                      <h3 className={styles.providerName}>{active}</h3>
                      <span className={styles.providerMeta}>
                        {t('modelAccess.provider_model_stats', {
                          enabled: activeEnabledCount,
                          total: activeModels.length,
                        })}
                      </span>
                    </div>
                  </div>
                  <div className={styles.providerActions}>
                    <Button
                      variant="ghost"
                      disabled={busy || activeDisabled}
                      onClick={() => setAllModels(activeModels, true)}
                    >
                      {t('modelAccess.enable_all')}
                    </Button>
                    <Button
                      variant="ghost"
                      disabled={busy || activeDisabled}
                      onClick={() => setAllModels(activeModels, false)}
                    >
                      {t('modelAccess.disable_all')}
                    </Button>
                    <ToggleSwitch
                      label={t('modelAccess.provider_enabled')}
                      ariaLabel={t('modelAccess.providerToggle', { id: active })}
                      checked={!activeDisabled}
                      disabled={busy}
                      onChange={(enabled) => void toggleIn('disabled-providers', active, enabled)}
                    />
                  </div>
                </div>

                {activeDisabled && (
                  <p className={styles.notice} role="note">
                    {t('modelAccess.provider_disabled_note')}
                  </p>
                )}

                <div className={`${styles.modelGrid} ${activeDisabled ? styles.modelsDimmed : ''}`}>
                  {visibleModels.map((id) => (
                    <div className={styles.modelRow} key={id}>
                      <code className={styles.modelName}>{id}</code>
                      <ToggleSwitch
                        ariaLabel={t('modelAccess.modelToggle', { id })}
                        checked={!disabledModels.has(id.toLowerCase())}
                        disabled={busy}
                        onChange={(enabled) => void toggleIn('disabled-models', id, enabled)}
                      />
                    </div>
                  ))}
                  {visibleModels.length === 0 && (
                    <p className={styles.empty}>{t('modelAccess.no_models_match')}</p>
                  )}
                </div>
              </div>
            )}

            <section className={styles.customSection} aria-label={t('modelAccess.custom_blocked')}>
              <h3>{t('modelAccess.custom_blocked')}</h3>
              {orphanModels.length === 0 && (
                <p className={styles.empty}>{t('modelAccess.no_custom_blocked')}</p>
              )}
              {orphanModels.map((id) => (
                <div className={styles.modelRow} key={id}>
                  <code className={styles.modelName}>{id}</code>
                  <ToggleSwitch
                    ariaLabel={t('modelAccess.modelToggle', { id })}
                    checked={false}
                    disabled={busy}
                    onChange={(enabled) => void toggleIn('disabled-models', id, enabled)}
                  />
                </div>
              ))}
              <form
                className={styles.custom}
                onSubmit={(e) => {
                  e.preventDefault();
                  if (customModel.trim()) void toggleIn('disabled-models', customModel.trim(), false);
                }}
              >
                <Input
                  label={t('modelAccess.custom')}
                  value={customModel}
                  disabled={busy}
                  onChange={(e) => setCustomModel(e.target.value)}
                />
                <Button type="submit" variant="secondary" disabled={busy || !customModel.trim()}>
                  {t('modelAccess.block')}
                </Button>
              </form>
            </section>
          </div>
        )}
      </section>
    </Card>
  );
}
