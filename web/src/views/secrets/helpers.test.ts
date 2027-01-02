import { describe, expect, it } from 'vitest';
import { providerLabel } from './helpers';

describe('providerLabel', () => {
  it.each([
    ['keychain', 'macOS Keychain'],
    ['encrypted-file', 'Encrypted file'],
    ['aws-secrets-manager', 'AWS Secrets Manager'],
    ['hashicorp-vault', 'HashiCorp Vault'],
    ['something-new', 'something-new'],
    [undefined, '--'],
  ])('names %s', (provider, label) => {
    expect(providerLabel(provider)).toBe(label);
  });
});
