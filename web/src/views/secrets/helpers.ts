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

const PROVIDER_LABELS: Record<string, string> = {
  keychain: 'macOS Keychain',
  'encrypted-file': 'Encrypted file',
  'aws-secrets-manager': 'AWS Secrets Manager',
  'hashicorp-vault': 'HashiCorp Vault',
};

export function providerLabel(provider?: string): string {
  return (provider && PROVIDER_LABELS[provider]) || provider || '--';
}
