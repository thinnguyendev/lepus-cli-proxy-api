import openCodeLogo from '@/assets/icons/opencode.svg';

export function getCompatibilityBranding(name: string) {
  if (!/opencode-free|opencode free/i.test(name)) return null;
  return { key: 'opencode-free', logo: openCodeLogo };
}
