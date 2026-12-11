import { DEFAULT_API_PORT, MANAGEMENT_API_PREFIX } from './constants';

export const normalizeApiBase = (input: string): string => {
  let base = (input || '').trim();
  if (!base) return '';
  base = base.replace(/\/?v0\/management\/?$/i, '');
  base = base.replace(/\/+$/i, '');
  if (!/^https?:\/\//i.test(base)) {
    base = `http://${base}`;
  }
  return base;
};

export const computeApiUrl = (base: string): string => {
  const normalized = normalizeApiBase(base);
  if (!normalized) return '';
  return `${normalized}${MANAGEMENT_API_PREFIX}`;
};

/**
 * Local environment detection for the auth bypass. When the panel is opened on a
 * loopback host (localhost/127.0.0.1/::1) or VITE_DISABLE_AUTH=true is set, the app
 * skips every login flow and behaves as already authenticated. Requests then go out
 * without credentials, so this is only suitable for a local backend that does not
 * require management auth. Never enable it for remote deployments.
 */
export const isLocalAuthBypassEnabled = (): boolean => {
  const envFlag = (import.meta.env as Record<string, string | undefined>).VITE_DISABLE_AUTH;
  if (envFlag === 'true' || envFlag === '1') return true;
  try {
    const { hostname } = window.location;
    return (
      hostname === 'localhost' ||
      hostname === '127.0.0.1' ||
      hostname === '::1' ||
      hostname === '[::1]' ||
      hostname.endsWith('.localhost')
    );
  } catch {
    return false;
  }
};

export const detectApiBaseFromLocation = (): string => {
  try {
    const { protocol, hostname, port } = window.location;
    const normalizedPort = port ? `:${port}` : '';
    return normalizeApiBase(`${protocol}//${hostname}${normalizedPort}`);
  } catch (error) {
    console.warn('Failed to detect api base from location, fallback to default', error);
    return normalizeApiBase(`http://localhost:${DEFAULT_API_PORT}`);
  }
};
