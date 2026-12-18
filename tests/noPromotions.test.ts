import { describe, expect, test } from 'bun:test';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const SRC = new URL('../src/', import.meta.url).pathname;

const walk = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return walk(path);
    return /\.(ts|tsx|json|scss)$/.test(name) ? [path] : [];
  });

const sources = walk(SRC).filter((path) => !path.includes('/components/liquid-glass/'));

describe('upstream promotions stay removed', () => {
  test('no affiliate, referral or tracking links ship in the panel', () => {
    const pattern =
      /https?:\/\/[^\s'"`]*[?&](aff|invitecode|invite|keyword|ref|utm_[a-z]+)=|rel="[^"]*sponsored/i;
    const offenders = sources.filter((path) => pattern.test(readFileSync(path, 'utf8')));
    expect(offenders).toEqual([]);
  });

  test('no sponsored brands remain', () => {
    const pattern = /apikey\.fan|fenno\.ai|qiniu|bestproxy|packyapi|aicodemirror|cubence/i;
    const offenders = sources.filter((path) => pattern.test(readFileSync(path, 'utf8')));
    expect(offenders).toEqual([]);
  });

  test('English is the only bundled locale', () => {
    expect(readdirSync(join(SRC, 'i18n/locales'))).toEqual(['en.json']);
  });

  test('the HTML shell declares English', () => {
    const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8');
    expect(html).toContain('<html lang="en"');
  });

  test('the entry point initialises i18n itself', () => {
    // Nothing else imports '@/i18n' for its side effect any more; without this the
    // whole UI renders raw translation keys.
    expect(readFileSync(join(SRC, 'main.tsx'), 'utf8')).toContain("import '@/i18n';");
  });
});
