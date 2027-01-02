const SESSION_STORAGE_KEY = 'actr.session';

/** Returns headers carrying the current browser session proof when present. */
export function authHeaders(): Record<string, string> {
  try {
    const proof = localStorage.getItem(SESSION_STORAGE_KEY);
    return proof ? { 'X-Actr-Session': proof } : {};
  } catch {
    return {};
  }
}
