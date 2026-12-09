import type { AuthFileItem } from '@/types';
import type { ZaiAccount } from '@/services/api/zaiQuota';

// Quota discovery supplies the query ID; Auth Files supplies the canonical account identity.
export function mergeQuotaFiles(files: AuthFileItem[], accounts: ZaiAccount[]): AuthFileItem[] {
  const zaiFiles = files.filter((file) => file.type === 'zai');
  const result = files.filter((file) => file.type !== 'zai');
  const merged = new Map<string, AuthFileItem>();
  for (const account of accounts) {
    const source = zaiFiles.find(
      (file) =>
        file.name === account.authFileId ||
        (file.zaiAccountIdentity && file.zaiAccountIdentity === account.identity) ||
        (file.zaiAccountId && file.zaiAccountId === account.id)
    );
    const identity = account.authFileId || account.identity || account.id;
    merged.set(identity, {
      ...source,
      name: source?.name ?? account.authFileId ?? account.name,
      label: source?.label ?? account.name,
      type: 'zai',
      disabled: source?.disabled ?? account.disabled ?? false,
      zaiAccountId: account.authFileId ?? account.id,
      zaiAccountIdentity: account.identity ?? identity,
    });
  }
  return [...result, ...merged.values()];
}
