import { useAppContext, type AppContextValue } from '@/context/AppContext';

export function useOptionalAppContext(): AppContextValue | null {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}

export function validateSecretKey(rawKey: string, requireNonEmpty: boolean): string | null {
  const trimmed = rawKey.trim();
  if (!trimmed) {
    return requireNonEmpty ? 'Key name is required.' : null;
  }
  if (/[\s=\0]/.test(trimmed)) {
    return 'No spaces and no equals sign.';
  }
  return null;
}

export function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}
