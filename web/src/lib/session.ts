import { request } from './api';

const SESSION_STORAGE_KEY = 'actr.session';

// Holds the proof only while the browser blocks storage.
let memoryProof: string | null = null;

function readProof(): string | null {
  if (memoryProof) return memoryProof;
  try {
    return localStorage.getItem(SESSION_STORAGE_KEY);
  } catch {
    return null;
  }
}

/** Returns headers carrying the current browser session proof when present. */
export function authHeaders(): Record<string, string> {
  const proof = readProof();
  return proof ? { 'X-Actr-Session': proof } : {};
}

export function isLoggedIn(): boolean {
  return Boolean(readProof());
}

async function exchange(body: { key: string } | { code: string }, signal?: AbortSignal): Promise<void> {
  const run = async () => {
    const { proof } = await request<{ proof: string }>('/api/login', { method: 'POST', body: JSON.stringify(body), signal });
    try {
      localStorage.setItem(SESSION_STORAGE_KEY, proof);
      memoryProof = null;
    } catch {
      memoryProof = proof;
    }
  };
  // One tab at a time, so that the cookie and the proof come from the same login. Plain http has no locks.
  if (navigator.locks) await navigator.locks.request('actr.login', { signal }, run);
  else await run();
}

export function logIn(key: string): Promise<void> {
  return exchange({ key });
}

export async function logOut(): Promise<void> {
  try {
    await request('/api/logout', { method: 'POST' });
  } catch {
    // Without the proof the cookie alone is refused, so this browser is logged out anyway.
  }
  memoryProof = null;
  try {
    localStorage.removeItem(SESSION_STORAGE_KEY);
  } catch {
    // Storage is blocked: nothing was stored.
  }
  window.location.reload();
}

/** Exchanges the one-time code of a `/#login=<code>` link. */
export async function finishLoginFromAddress(): Promise<void> {
  const code = new URLSearchParams(window.location.hash.slice(1)).get('login');
  if (!code) return;
  history.replaceState(history.state, '', window.location.pathname + window.location.search);
  try {
    await exchange({ code }, AbortSignal.timeout(5000));
  } catch {
    // The page then asks for a key.
  }
}
