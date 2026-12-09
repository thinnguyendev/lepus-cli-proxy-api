const OAUTH_PROVIDER_ALIASES: Record<string, string> = {
  'openai-compatible-zai': 'zai',
  'anti-gravity': 'antigravity',
  grok: 'xai',
  muse: 'meta',
  'x-ai': 'xai',
  'x.ai': 'xai',
  'command-code': 'commandcode',
  'openai-compatible-commandcode': 'commandcode',
  opencode: 'opencode-free',
  'openai-compatible-opencode-free': 'opencode-free',
};

const MANAGEMENT_OAUTH_PROVIDER_PATTERN = /^[a-z0-9-]+$/;

export const normalizeOAuthProviderKey = (value: string): string => {
  const key = value.trim().toLowerCase().replace(/_/g, '-');
  return OAUTH_PROVIDER_ALIASES[key] ?? key;
};

export const normalizeManagementOAuthProviderKey = (value: string): string => {
  const key = value.trim().toLowerCase();
  return key === 'muse' ? 'meta' : key;
};

export const isManagementOAuthProviderKey = (value: string): boolean =>
  MANAGEMENT_OAUTH_PROVIDER_PATTERN.test(value);
