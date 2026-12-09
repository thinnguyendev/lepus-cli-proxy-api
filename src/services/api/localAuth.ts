export interface LocalUser {
  id: string;
  email: string;
  name?: string;
  username?: string;
  display_name?: string;
  must_change_password?: boolean;
  role: 'admin' | 'user';
  status?: 'pending' | 'active';
  group?: string;
  disabled?: boolean;
}

export interface UserApiKey {
  id: string;
  account_id?: string;
  name: string;
  key_prefix: string;
  created_at?: string;
  last_used_at?: string;
  disabled?: boolean;
}

export interface AccessPolicy {
  id: string;
  subject_type: 'account' | 'group';
  subject_id: string;
  allowed_providers: string[];
  allowed_models: string[];
  created_at?: string;
  updated_at?: string;
}

export interface LocalSession {
  persistent?: boolean;
  id: string;
  current?: boolean;
  created_at?: string;
  expires_at?: string;
  last_seen_at?: string;
  user_agent?: string;
}

let csrfToken = '';
let csrfRequest: Promise<string> | null = null;

export async function localRequest<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  retryCsrf = true
): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers['X-CSRF-Token'] = await getCsrfToken();
  }
  const response = await fetch(path, {
    method,
    credentials: 'include',
    cache: 'no-store',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await response.json().catch(() => null);
  if (!response.ok) {
    // The server rotates its CSRF signing secret when it restarts.
    if (
      retryCsrf &&
      response.status === 403 &&
      data?.error === 'invalid request origin or CSRF token'
    ) {
      resetCsrfToken();
      return localRequest<T>(path, method, body, false);
    }
    if (response.status === 401 && path !== '/auth/login') {
      window.dispatchEvent(new Event('unauthorized'));
    }
    const message = typeof data?.error === 'string' ? data.error : data?.error?.message;
    throw new Error(message || data?.message || `HTTP ${response.status}`);
  }
  return data as T;
}

export function resetCsrfToken() {
  csrfToken = '';
  csrfRequest = null;
}

export async function getCsrfToken(): Promise<string> {
  // Another tab can replace the token; the cookie can also expire during a long session.
  const cookie = document.cookie.split('; ').find((value) => value.startsWith('cpa_local_csrf='));
  if (csrfToken && (!cookie || cookie.slice('cpa_local_csrf='.length) !== csrfToken)) {
    csrfToken = '';
  }
  if (csrfToken) return csrfToken;
  if (!csrfRequest) {
    csrfRequest = localRequest<{ csrf_token?: string; token?: string }>('/auth/csrf')
      .then((data) => {
        const token = data.csrf_token || data.token;
        if (!token) throw new Error('CSRF token missing');
        csrfToken = token;
        return token;
      })
      .finally(() => {
        csrfRequest = null;
      });
  }
  return csrfRequest;
}

export async function getLocalUser(): Promise<LocalUser> {
  const data = await localRequest<{ user: LocalUser }>('/auth/me');
  if (!data.user || !['admin', 'user'].includes(data.user.role)) {
    throw new Error('Invalid account response');
  }
  return data.user;
}

export function loginWithGoogle() {
  window.location.assign('/auth/google/login');
}

export async function listMyKeys(): Promise<UserApiKey[]> {
  const data = await localRequest<{ keys: UserApiKey[] }>('/auth/keys');
  return data.keys || [];
}

export async function createMyKey(name: string): Promise<{ key: UserApiKey; token: string }> {
  return localRequest('/auth/keys', 'POST', { name });
}

export async function deleteMyKey(id: string): Promise<void> {
  await localRequest(`/auth/keys/${encodeURIComponent(id)}`, 'DELETE');
}

export async function listAccessPolicies(): Promise<AccessPolicy[]> {
  const data = await localRequest<{ policies: AccessPolicy[] }>('/v0/management/access/policies');
  return data.policies || [];
}

export async function upsertAccessPolicy(policy: {
  subject_type: 'account' | 'group';
  subject_id: string;
  allowed_providers: string[];
  allowed_models: string[];
}): Promise<AccessPolicy> {
  const data = await localRequest<{ policy: AccessPolicy }>(
    '/v0/management/access/policies',
    'PUT',
    policy
  );
  return data.policy;
}

export async function deleteAccessPolicy(
  subjectType: string,
  subjectId: string
): Promise<void> {
  await localRequest(
    `/v0/management/access/policies?subject_type=${encodeURIComponent(subjectType)}&subject_id=${encodeURIComponent(subjectId)}`,
    'DELETE'
  );
}

export async function setUserAccess(
  userId: string,
  access: { status: 'pending' | 'active'; group?: string }
): Promise<void> {
  await localRequest(`/v0/management/users/${encodeURIComponent(userId)}/access`, 'POST', access);
}
