import commandCodeLogo from '@/assets/icons/commandcode.svg';
import openCodeLogo from '@/assets/icons/opencode.svg';

export function getCompatibilityBranding(name: string) {
  const commandCode = /commandcode|command-code|command code/i.test(name);
  const openCode = /opencode-free|opencode free/i.test(name);
  if (commandCode === openCode) return null;
  return commandCode
    ? { key: 'commandcode', logo: commandCodeLogo }
    : { key: 'opencode-free', logo: openCodeLogo };
}
