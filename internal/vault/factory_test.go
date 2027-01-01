package vault

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFactory_DefaultFallback(t *testing.T) {
	tmpDir := t.TempDir()

	// Case 1: nil config
	p, err := NewProviderFromConfig(nil, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)

	if runtime.GOOS == "darwin" {
		assert.Equal(t, "keychain", p.Name())
	} else {
		assert.Equal(t, "encrypted-file", p.Name())
	}

	// Case 2: empty providers list in config
	pEmpty, err := NewProviderFromConfig(&config.VaultYAMLConfig{
		Enabled:   true,
		Providers: []config.VaultProviderYAMLConfig{},
	}, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, pEmpty)

	if runtime.GOOS == "darwin" {
		assert.Equal(t, "keychain", pEmpty.Name())
	} else {
		assert.Equal(t, "encrypted-file", pEmpty.Name())
	}
}

func TestFactory_ConfiguredProviders_Chained(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled:     true,
		TrustedOnly: true,
		Providers: []config.VaultProviderYAMLConfig{
			{Type: "keychain", Label: "com.github.actr.custom"},
			{
				Type: "encrypted-file",
				Path: filepath.Join(tmpDir, "vault.enc"),
				Auth: map[string]string{"passphrase": "chained-passphrase"},
			},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "chained", p.Name())
}

func TestFactory_SingleProvider_Keychain(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{Type: "keychain", Label: "com.github.actr.single"},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "keychain", p.Name())
}

func TestFactory_SingleProvider_EncryptedFile(t *testing.T) {
	tmpDir := t.TempDir()
	vaultPath := filepath.Join(tmpDir, "custom-vault.enc")
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{
				Type: "encrypted-file",
				Path: vaultPath,
				Auth: map[string]string{
					"passphrase": "custom-passphrase-123",
				},
			},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "encrypted-file", p.Name())

	// Test store & retrieve
	ctx := context.Background()
	err = p.Set(ctx, "FACTORY_KEY", "factory-value-999")
	require.NoError(t, err)

	val, err := p.Get(ctx, "FACTORY_KEY")
	require.NoError(t, err)
	assert.Equal(t, "factory-value-999", val)
}

func TestFactory_SingleProvider_EncryptedFile_DefaultPath(t *testing.T) {
	t.Setenv("ACTR_VAULT_PASSPHRASE", "env-default-passphrase")
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{Type: "encrypted-file"},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "encrypted-file", p.Name())

	ctx := context.Background()
	err = p.Set(ctx, "DEF_PATH_KEY", "def-val")
	require.NoError(t, err)

	// Verify file was created in tmpDir/vault.enc
	_, err = os.Stat(filepath.Join(tmpDir, "vault.enc"))
	require.NoError(t, err)
}

func TestFactory_SingleProvider_HashiCorpVault(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{
				Type:    "hashicorp-vault",
				Address: "http://127.0.0.1:8200",
				Path:    "actr/secrets",
				Auth: map[string]string{
					"token": "hvs.mocktoken",
				},
			},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "hashicorp-vault", p.Name())
}

func TestFactory_SingleProvider_AWSSecretsManager(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{
				Type:   "aws-secrets-manager",
				Region: "us-west-2",
				Prefix: "actr/prod/",
			},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "aws-secrets-manager", p.Name())
}

func TestFactory_EncryptedFile_Corrupted(t *testing.T) {
	tmpDir := t.TempDir()
	corruptPath := filepath.Join(tmpDir, "corrupted.enc")
	err := os.WriteFile(corruptPath, []byte("not-a-valid-encrypted-file"), 0600)
	require.NoError(t, err)

	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{
				Type: "encrypted-file",
				Path: corruptPath,
				Auth: map[string]string{"passphrase": "corrupt-test-passphrase"},
			},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	assert.Error(t, err)
	assert.Nil(t, p)
}

func TestFactory_UnsupportedProviderType(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{Type: "invalid-type"},
		},
	}

	p, err := NewProviderFromConfig(cfg, tmpDir)
	assert.Error(t, err)
	assert.Nil(t, p)
	assert.Contains(t, err.Error(), `unsupported vault provider type: "invalid-type"`)
}

func TestNewProviderFromConfig_RejectsMissingFilePassphrase(t *testing.T) {
	t.Setenv("ACTR_VAULT_PASSPHRASE", "")
	_, err := NewProviderFromConfig(&config.VaultYAMLConfig{
		Providers: []config.VaultProviderYAMLConfig{{Type: "encrypted-file", Path: filepath.Join(t.TempDir(), "vault.enc")}},
	}, t.TempDir())
	require.Error(t, err)

	_, err = NewFileProvider(filepath.Join(t.TempDir(), "vault.enc"), nil)
	require.Error(t, err)

	_, err = NewFileProvider(filepath.Join(t.TempDir(), "vault.enc"), []byte{})
	require.Error(t, err)
}

func TestLoadOrCreateDefaultVaultKey(t *testing.T) {
	dir := t.TempDir()

	key1, err := loadOrCreateDefaultVaultKey(dir)
	require.NoError(t, err)
	require.Len(t, key1, defaultVaultKeyBytes)

	keyPath := filepath.Join(dir, "vault.key")
	info, err := os.Stat(keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	key2, err := loadOrCreateDefaultVaultKey(dir)
	require.NoError(t, err)
	assert.Equal(t, key1, key2)

	_, err = loadOrCreateDefaultVaultKey("")
	require.Error(t, err)
}

func TestMigrateLegacyDefaultVault_RemovesKeyOnSaveFailure(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")
	keyPath := filepath.Join(dir, "vault.key")

	legacyFp, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
	require.NoError(t, err)
	require.NoError(t, legacyFp.Set(context.Background(), "K", "V"))

	var logBuf bytes.Buffer
	logger.Init(false, &logBuf)
	t.Cleanup(func() { logger.Init(false, os.Stderr) })

	migrated, err := migrateLegacyDefaultVault(legacyFp, dir, vaultPath, keyPath, func(*FileVaultProvider) error {
		return errors.New("simulated save failure")
	})
	require.Error(t, err)
	assert.Nil(t, migrated)

	_, statErr := os.Stat(keyPath)
	assert.True(t, errors.Is(statErr, os.ErrNotExist), "vault.key must be removed when migration save fails")
	assert.Contains(t, logBuf.String(), "failed to migrate legacy encrypted vault")
}

func TestNewProviderFromConfig_MultiProviderLogsWarningOnMissingPassphrase(t *testing.T) {
	t.Setenv("ACTR_VAULT_PASSPHRASE", "")
	dir := t.TempDir()

	var logBuf bytes.Buffer
	logger.Init(false, &logBuf)
	t.Cleanup(func() { logger.Init(false, os.Stderr) })

	cfg := &config.VaultYAMLConfig{
		Enabled: true,
		Providers: []config.VaultProviderYAMLConfig{
			{Type: "encrypted-file", Path: filepath.Join(dir, "vault.enc")},
			{Type: "keychain", Label: "com.github.actr.test"},
		},
	}

	p, err := NewProviderFromConfig(cfg, dir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "keychain", p.Name())
	assert.Contains(t, logBuf.String(), "skipping encrypted-file vault provider without passphrase")
}
