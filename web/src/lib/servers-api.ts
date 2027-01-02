import { ApiError, request, requestLocal, type NameInfo } from './api';

export type Role = 'observer' | 'admin';

export interface SavedServer {
  name: string;
  address: string;
}

export interface ServerKey {
  name: string;
  role: Role;
  created: string | null;
  expires: string | null;
  last_used: string | null;
  current: boolean;
}

/** `role` is '' when the other server was not asked. */
export type ChangedServer = SavedServer & { role: Role | '' };

export interface NewKey {
  name: string;
  role: Role;
  key: string;
  /** Only after a rotation: the login that asked uses this key. */
  current?: boolean;
}

const body = (method: string, value: unknown): RequestInit => ({ method, body: JSON.stringify(value) });
const serverPath = (name: string) => `/api/servers/${encodeURIComponent(name)}`;
const keyPath = (name: string) => `/api/keys/${encodeURIComponent(name)}`;

export function fetchLocalName(signal?: AbortSignal): Promise<NameInfo> {
  return requestLocal<NameInfo>('/api/name', { signal });
}

/** '' is this machine. */
export async function fetchServerName(server: string, signal?: AbortSignal): Promise<NameInfo> {
  try {
    return await requestLocal<NameInfo>(server ? `/servers/${encodeURIComponent(server)}/api/name` : '/api/name', { signal });
  } catch (err) {
    if (server && err instanceof ApiError && err.status === 404 && err.message === 'api endpoint not found') {
      throw new ApiError(404, `Needs a newer actr on ${server}`, 'too_old');
    }
    throw err;
  }
}

export async function fetchServers(signal?: AbortSignal): Promise<SavedServer[]> {
  return (await requestLocal<{ servers?: SavedServer[] }>('/api/servers', { signal })).servers ?? [];
}

export function addServer(server: { address: string; key: string; name?: string }): Promise<ChangedServer> {
  return requestLocal('/api/servers', body('POST', server));
}

export function updateServer(name: string, changes: { address?: string; key?: string; name?: string }): Promise<ChangedServer> {
  return requestLocal(serverPath(name), body('PUT', changes));
}

export function removeServer(name: string): Promise<{ name: string }> {
  return requestLocal(serverPath(name), { method: 'DELETE' });
}

export async function fetchKeys(signal?: AbortSignal): Promise<ServerKey[]> {
  return (await request<{ keys?: ServerKey[] }>('/api/keys', { signal })).keys ?? [];
}

export function createKey(key: { name: string; role: Role; expires_days?: number }): Promise<NewKey> {
  return request('/api/keys', body('POST', key));
}

export function rotateKey(name: string): Promise<NewKey> {
  return request(`${keyPath(name)}/rotate`, { method: 'POST' });
}

export function revokeKey(name: string): Promise<{ name: string }> {
  return request(keyPath(name), { method: 'DELETE' });
}
