import { expect, test } from 'bun:test';
import { mergeQuotaFiles } from '../src/features/quota/mergeQuotaFiles';
import {
  buildTabCounts,
  classifyQuotaFiles,
  filterEntriesBySearch,
} from '../src/features/quota/logic';
import { getQuotaCacheKey, getQuotaDisplayName } from '../src/utils/quota/identity';

test('11 grouped Z.ai accounts plus 11 quota records produce 11 queryable cards', () => {
  const grouped = Array.from({ length: 11 }, (_, i) => ({
    name: `zai-account-${i}`,
    label: `Z.ai · ${i + 1}`,
    type: 'zai',
    disabled: false,
  }));
  const accounts = grouped.map((file, i) => ({
    id: `2:${i}`,
    authFileId: file.name,
    identity: `identity-${i}`,
    name: file.label,
  }));
  const merged = mergeQuotaFiles(
    [{ name: 'codex.json', type: 'codex' }, { name: 'xai.json', type: 'xai' }, ...grouped],
    accounts
  );
  expect(merged).toHaveLength(13);
  const entries = classifyQuotaFiles(merged);
  expect(buildTabCounts(entries)).toMatchObject({ all: 13, zai: 11 });
  for (const file of merged.filter((file) => file.type === 'zai')) {
    expect(file.zaiAccountId).toBe(file.name);
    expect(getQuotaDisplayName(file)).toBe(file.label);
    expect(getQuotaCacheKey(file)).not.toBe(
      getQuotaCacheKey({ ...file, zaiAccountIdentity: undefined, zaiAccountId: undefined })
    );
  }
  expect(filterEntriesBySearch(entries, 'Z.ai · 4')).toHaveLength(1);
});

test('quota discovery stays usable with a legacy backend and excludes unqueryable entries', () => {
  const merged = mergeQuotaFiles(
    [{ name: 'zai-account-unmapped', type: 'zai' }],
    [{ id: '0:0', name: 'Z.ai · 1', identity: 'one' }]
  );
  expect(merged).toHaveLength(1);
  expect(merged[0].zaiAccountId).toBe('0:0');
  expect(classifyQuotaFiles([{ name: 'zai-account-unmapped', type: 'zai' }])).toHaveLength(0);
});

test('deduplicates repeated quota identities and preserves canonical disabled state', () => {
  const source = { name: 'account-one', label: 'Z.ai · 1', type: 'zai', disabled: false };
  const first = { id: '0:0', authFileId: source.name, name: source.label, disabled: true };
  const merged = mergeQuotaFiles([source], [first, { ...first, id: '0:1' }]);
  expect(merged).toHaveLength(1);
  expect(merged[0].disabled).toBe(false);
  expect(merged[0].zaiAccountId).toBe(source.name);
  expect(
    classifyQuotaFiles(mergeQuotaFiles([{ ...source, disabled: true }], [first]))
  ).toHaveLength(0);
});
