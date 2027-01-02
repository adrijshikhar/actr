package vault

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/filelock"
	"github.com/adrijshikhar/actr/internal/logger"
)

const (
	defaultVaultKeyBytes  = 32
	legacyDefaultVaultKey = "default-actr-key"
)

// NewProviderFromConfig constructs a Provider or ChainedProvider based on VaultYAMLConfig.
// If cfg is nil or has no providers configured, it returns the platform default provider:
//   - macOS: KeychainProvider (service: "com.github.actr.secrets")
//   - other OS: FileVaultProvider (path: defaultDir/vault.enc) keyed by ACTR_VAULT_PASSPHRASE
//     or a randomly generated 32-byte key stored in defaultDir/vault.key.
func NewProviderFromConfig(cfg *config.VaultYAMLConfig, defaultDir string) (Provider, error) {
	if cfg == nil || len(cfg.Providers) == 0 {
		if runtime.GOOS == "darwin" {
			return NewKeychainProvider("com.github.actr.secrets"), nil
		}
		passphrase := []byte(os.Getenv("ACTR_VAULT_PASSPHRASE"))
		vaultPath := filepath.Join(defaultDir, "vault.enc")
		keyPath := filepath.Join(defaultDir, "vault.key")

		if len(passphrase) == 0 {
			// Check if vault.enc exists and vault.key does not exist: attempt migration from legacy default key
			if _, vErr := os.Stat(vaultPath); vErr == nil {
				if _, kErr := os.Stat(keyPath); os.IsNotExist(kErr) {
					if legacyFp, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey)); err == nil {
						migrated, err := migrateLegacyDefaultVault(legacyFp, defaultDir, vaultPath, keyPath, func(fp *FileVaultProvider) error {
							return fp.save()
						})
						if err != nil {
							return nil, err
						}
						return migrated, nil
					}
				}
			}

			var err error
			passphrase, _, err = loadOrCreateDefaultVaultKey(defaultDir)
			if err != nil {
				return nil, err
			}
		}
		fp, err := NewFileProvider(vaultPath, passphrase)
		if err != nil {
			return nil, err
		}
		return fp, nil
	}

	var providers []Provider
	for _, pcfg := range cfg.Providers {
		switch pcfg.Type {
		case "keychain":
			label := pcfg.Label
			if label == "" {
				label = "com.github.actr.secrets"
			}
			providers = append(providers, NewKeychainProvider(label))
		case "encrypted-file":
			p := pcfg.Path
			if p == "" {
				p = filepath.Join(defaultDir, "vault.enc")
			}
			passphrase, err := resolveFileVaultPassphrase(pcfg.Auth)
			if err != nil {
				if len(cfg.Providers) > 1 {
					logger.Warn("skipping encrypted-file vault provider without passphrase in multi-provider config", "path", p, "error", err)
					continue
				}
				return nil, err
			}
			fp, err := NewFileProvider(p, passphrase)
			if err != nil {
				return nil, err
			}
			providers = append(providers, fp)
		case "hashicorp-vault":
			token := ""
			if pcfg.Auth != nil {
				token = pcfg.Auth["token"]
			}
			providers = append(providers, NewHashiCorpVaultProvider(pcfg.Address, token, "secret", pcfg.Path))
		case "aws-secrets-manager":
			providers = append(providers, NewAWSSecretsManagerProvider(pcfg.Region, pcfg.Prefix))
		default:
			return nil, fmt.Errorf("unsupported vault provider type: %q", pcfg.Type)
		}
	}

	if len(providers) == 0 {
		return nil, errors.New("no valid vault providers configured")
	}
	if len(providers) == 1 {
		return providers[0], nil
	}
	return NewChainedProvider(providers...), nil
}

func withMigrateLock(defaultDir string, fn func() error) error {
	if defaultDir == "" {
		return errors.New("default vault directory is required when ACTR_VAULT_PASSPHRASE is not set")
	}
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		return fmt.Errorf("create default vault directory: %w", err)
	}
	lockPath := filepath.Join(defaultDir, "vault.migrate.lock")
	lockFileHandle, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open vault migration lock: %w", err)
	}
	defer func() {
		_ = lockFileHandle.Close()
	}()
	if err := filelock.Lock(lockFileHandle); err != nil {
		return fmt.Errorf("acquire vault migration lock: %w", err)
	}
	defer func() {
		_ = filelock.Unlock(lockFileHandle)
	}()
	return fn()
}

func migrateLegacyDefaultVault(legacyFp *FileVaultProvider, defaultDir, vaultPath, keyPath string, saveFn func(*FileVaultProvider) error) (*FileVaultProvider, error) {
	var result *FileVaultProvider
	err := withMigrateLock(defaultDir, func() error {
		// Recheck after acquiring the lock: another process may have already migrated the vault.
		if _, statErr := os.Stat(keyPath); statErr == nil {
			existingKey, _, err := loadOrCreateDefaultVaultKeyLocked(defaultDir)
			if err != nil {
				return fmt.Errorf("migrate legacy encrypted vault: %w", err)
			}
			fp, err := NewFileProvider(vaultPath, existingKey)
			if err != nil {
				return fmt.Errorf("open migrated encrypted vault: %w", err)
			}
			result = fp
			return nil
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("stat vault key: %w", statErr)
		}

		newKey, created, err := loadOrCreateDefaultVaultKeyLocked(defaultDir)
		if err != nil {
			logger.Warn("failed to create vault key for legacy vault migration", "path", vaultPath, "error", err)
			return fmt.Errorf("migrate legacy encrypted vault: %w", err)
		}
		if !created {
			// Another process created vault.key before we could link ours; do not overwrite the vault or remove its key.
			fp, err := NewFileProvider(vaultPath, newKey)
			if err != nil {
				return fmt.Errorf("open migrated encrypted vault: %w", err)
			}
			result = fp
			return nil
		}

		legacyFp.mu.Lock()
		legacyFp.passphrase = append([]byte(nil), newKey...)
		saveErr := saveFn(legacyFp)
		legacyFp.mu.Unlock()
		if saveErr != nil {
			if rmErr := os.Remove(keyPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				logger.Warn("failed to remove vault key after legacy migration failure", "path", keyPath, "error", rmErr)
			}
			logger.Warn("failed to migrate legacy encrypted vault", "path", vaultPath, "error", saveErr)
			return fmt.Errorf("migrate legacy encrypted vault: %w", saveErr)
		}
		result = legacyFp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func resolveFileVaultPassphrase(auth map[string]string) ([]byte, error) {
	if auth != nil {
		if pass, ok := auth["passphrase"]; ok && pass != "" {
			return []byte(pass), nil
		}
		if key, ok := auth["key"]; ok && key != "" {
			return []byte(key), nil
		}
	}
	if envPass := os.Getenv("ACTR_VAULT_PASSPHRASE"); envPass != "" {
		return []byte(envPass), nil
	}
	return nil, errors.New("encrypted-file vault requires auth.passphrase, auth.key, or ACTR_VAULT_PASSPHRASE")
}

func loadOrCreateDefaultVaultKey(defaultDir string) ([]byte, bool, error) {
	if defaultDir == "" {
		return nil, false, errors.New("default vault directory is required when ACTR_VAULT_PASSPHRASE is not set")
	}
	var (
		key     []byte
		created bool
	)
	err := withMigrateLock(defaultDir, func() error {
		var innerErr error
		key, created, innerErr = loadOrCreateDefaultVaultKeyLocked(defaultDir)
		return innerErr
	})
	if err != nil {
		return nil, false, err
	}
	return key, created, nil
}

func loadOrCreateDefaultVaultKeyLocked(defaultDir string) ([]byte, bool, error) {
	if defaultDir == "" {
		return nil, false, errors.New("default vault directory is required when ACTR_VAULT_PASSPHRASE is not set")
	}
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		return nil, false, fmt.Errorf("create default vault directory: %w", err)
	}

	keyPath := filepath.Join(defaultDir, "vault.key")
	existing, err := os.ReadFile(keyPath)
	if err == nil {
		if len(existing) == 0 {
			return nil, false, fmt.Errorf("default vault key file %q is empty", keyPath)
		}
		return existing, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read default vault key: %w", err)
	}

	key := make([]byte, defaultVaultKeyBytes)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, false, fmt.Errorf("generate default vault key: %w", err)
	}

	tmpFile, err := os.CreateTemp(defaultDir, ".vault.key-*")
	if err != nil {
		return nil, false, fmt.Errorf("create temp vault key file: %w", err)
	}
	tmpName := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := tmpFile.Write(key); err != nil {
		_ = tmpFile.Close()
		return nil, false, fmt.Errorf("write default vault key: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return nil, false, fmt.Errorf("sync default vault key: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, false, fmt.Errorf("close default vault key: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return nil, false, fmt.Errorf("chmod default vault key: %w", err)
	}

	if err := os.Link(tmpName, keyPath); err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := os.ReadFile(keyPath)
			if readErr != nil {
				return nil, false, fmt.Errorf("read existing default vault key: %w", readErr)
			}
			if len(existing) == 0 {
				return nil, false, fmt.Errorf("default vault key file %q is empty", keyPath)
			}
			return existing, false, nil
		}
		// If hard link failed for a reason other than already-exists (e.g., filesystem lacks
		// hard-link support), fall back to atomic no-replace creation via O_CREATE|O_EXCL so a
		// competing vault.key can never be overwritten.
		existing, readErr := os.ReadFile(keyPath)
		if readErr == nil && len(existing) > 0 {
			return existing, false, nil
		}
		if readErr == nil {
			return nil, false, fmt.Errorf("default vault key file %q is empty", keyPath)
		}
		if !errors.Is(readErr, os.ErrNotExist) {
			return nil, false, fmt.Errorf("read existing default vault key: %w", readErr)
		}

		exclFile, exclErr := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if exclErr != nil {
			if errors.Is(exclErr, os.ErrExist) {
				existing, rErr := os.ReadFile(keyPath)
				if rErr != nil {
					return nil, false, fmt.Errorf("read existing default vault key: %w", rErr)
				}
				if len(existing) == 0 {
					return nil, false, fmt.Errorf("default vault key file %q is empty", keyPath)
				}
				return existing, false, nil
			}
			return nil, false, fmt.Errorf("create default vault key file: %w (after link error: %w)", exclErr, err)
		}
		if _, wErr := exclFile.Write(key); wErr != nil {
			_ = exclFile.Close()
			_ = os.Remove(keyPath)
			return nil, false, fmt.Errorf("write default vault key: %w", wErr)
		}
		if sErr := exclFile.Sync(); sErr != nil {
			_ = exclFile.Close()
			_ = os.Remove(keyPath)
			return nil, false, fmt.Errorf("sync default vault key: %w", sErr)
		}
		if cErr := exclFile.Close(); cErr != nil {
			_ = os.Remove(keyPath)
			return nil, false, fmt.Errorf("close default vault key: %w", cErr)
		}
		return key, true, nil
	}

	return key, true, nil
}
