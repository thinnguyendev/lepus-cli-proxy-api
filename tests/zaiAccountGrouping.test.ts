import { expect, test } from 'bun:test';
import { normalizeAuthFilesResponse } from '../src/services/api/authFiles';
import { deriveAuthFileIdentity } from '../src/features/authFiles/identity';
import { matchesAuthFileSearch } from '../src/features/authFiles/logic';

test('grouped Z.ai account has one readable identity and both plans', () => {
  const { files } = normalizeAuthFilesResponse({
    files: [
      {
        name: 'zai-account-opaque',
        label: 'Z.ai · 1',
        type: 'zai',
        config_backed: true,
        account_group: true,
        account: 'untrusted-key-must-not-be-displayed',
        runtime_only: true,
        plans: [
          { type: 'start', enabled: true },
          { type: 'coding', enabled: false },
        ],
      },
    ],
  });
  expect(files).toHaveLength(1);
  expect(files[0].configBacked).toBe(true);
  expect(files[0].accountGroup).toBe(true);
  expect(files[0].plans).toEqual([
    { type: 'start', enabled: true },
    { type: 'coding', enabled: false },
  ]);
  expect(matchesAuthFileSearch(files[0], 'Z.ai · 1', null)).toBe(true);
  expect(matchesAuthFileSearch(files[0], 'start', null)).toBe(true);
  expect(matchesAuthFileSearch(files[0], 'untrusted-key-must-not-be-displayed', null)).toBe(false);
  expect(deriveAuthFileIdentity(files[0])).toEqual({
    primary: 'Z.ai · 1',
    kind: 'account',
    secondary: null,
    fullName: 'zai-account-opaque',
  });
});
