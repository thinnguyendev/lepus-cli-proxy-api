import { describe, expect, test } from 'bun:test';
import { getCompatibilityBranding } from '../src/features/providers/compatibilityBranding';

describe('deployed compatibility branding', () => {
  test('recognizes deployed names and aliases', () => {
    for (const name of ['CommandCode', 'command-code', 'Command Code']) {
      expect(getCompatibilityBranding(name)?.key).toBe('commandcode');
    }
    for (const name of ['opencode-free', 'OpenCode Free']) {
      expect(getCompatibilityBranding(name)?.key).toBe('opencode-free');
    }
  });
  test('does not brand unrelated or ambiguous resources', () => {
    expect(getCompatibilityBranding('another-provider')).toBeNull();
    expect(getCompatibilityBranding('commandcode opencode-free')).toBeNull();
  });
});
