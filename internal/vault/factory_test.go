package vault

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

	key1, created1, err := loadOrCreateDefaultVaultKey(dir)
	require.NoError(t, err)
	assert.True(t, created1)
	require.Len(t, key1, defaultVaultKeyBytes)

	keyPath := filepath.Join(dir, "vault.key")
	info, err := os.Stat(keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	key2, created2, err := loadOrCreateDefaultVaultKey(dir)
	require.NoError(t, err)
	assert.False(t, created2)
	assert.Equal(t, key1, key2)

	_, created3, err := loadOrCreateDefaultVaultKey("")
	require.Error(t, err)
	assert.False(t, created3)
}

func TestLoadOrCreateDefaultVaultKey_ConcurrentSameKey(t *testing.T) {
	dir := t.TempDir()
	const callers = 8
	keys := make([][]byte, callers)
	created := make([]bool, callers)
	errs := make([]error, callers)

	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			keys[idx], created[idx], errs[idx] = loadOrCreateDefaultVaultKey(dir)
		}(i)
	}
	wg.Wait()

	createdCount := 0
	for i := 0; i < callers; i++ {
		require.NoError(t, errs[i])
		assert.Equal(t, keys[0], keys[i], "all concurrent callers must observe the same vault.key")
		if created[i] {
			createdCount++
		}
	}
	assert.Equal(t, 1, createdCount, "exactly one concurrent caller must report created=true")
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

func TestMigrateLegacyDefaultVault_PreservesExistingKey(t *testing.T) {
	t.Run("already migrated by another process", func(t *testing.T) {
		dir := t.TempDir()
		vaultPath := filepath.Join(dir, "vault.enc")
		keyPath := filepath.Join(dir, "vault.key")

		// Snapshot legacy handle before the other process migrates.
		legacyFp, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
		require.NoError(t, err)
		require.NoError(t, legacyFp.Set(context.Background(), "K", "OLD"))

		// Simulate another process creating vault.key and migrating vault.enc.
		otherKey := bytes.Repeat([]byte{0x42}, defaultVaultKeyBytes)
		require.NoError(t, os.WriteFile(keyPath, otherKey, 0o600))
		migratedByOther, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
		require.NoError(t, err)
		migratedByOther.passphrase = append([]byte(nil), otherKey...)
		require.NoError(t, migratedByOther.Set(context.Background(), "K", "NEW"))

		saveCalled := false
		fp, err := migrateLegacyDefaultVault(legacyFp, dir, vaultPath, keyPath, func(*FileVaultProvider) error {
			saveCalled = true
			return errors.New("simulated save failure")
		})
		require.NoError(t, err)
		require.NotNil(t, fp)
		assert.False(t, saveCalled, "migration save must be skipped when vault.key already exists")

		// Existing key must be untouched and vault must contain the other process's data.
		gotKey, err := os.ReadFile(keyPath)
		require.NoError(t, err)
		assert.Equal(t, otherKey, gotKey)
		val, err := fp.Get(context.Background(), "K")
		require.NoError(t, err)
		assert.Equal(t, "NEW", val)
	})

	t.Run("existing key mismatch must not delete key", func(t *testing.T) {
		dir := t.TempDir()
		vaultPath := filepath.Join(dir, "vault.enc")
		keyPath := filepath.Join(dir, "vault.key")

		legacyFp, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
		require.NoError(t, err)
		require.NoError(t, legacyFp.Set(context.Background(), "K", "V"))

		otherKey := bytes.Repeat([]byte{0x99}, defaultVaultKeyBytes)
		require.NoError(t, os.WriteFile(keyPath, otherKey, 0o600))

		saveCalled := false
		fp, err := migrateLegacyDefaultVault(legacyFp, dir, vaultPath, keyPath, func(*FileVaultProvider) error {
			saveCalled = true
			return errors.New("simulated save failure")
		})
		require.Error(t, err)
		assert.Nil(t, fp)
		assert.False(t, saveCalled)

		gotKey, readErr := os.ReadFile(keyPath)
		require.NoError(t, readErr, "existing vault.key must not be deleted on failure")
		assert.Equal(t, otherKey, gotKey)
	})
}

func TestMigrateLegacyDefaultVault_ConcurrentSerialization(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")
	keyPath := filepath.Join(dir, "vault.key")

	seed, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
	require.NoError(t, err)
	require.NoError(t, seed.Set(context.Background(), "K", "V"))

	fp1, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
	require.NoError(t, err)
	fp2, err := NewFileProvider(vaultPath, []byte(legacyDefaultVaultKey))
	require.NoError(t, err)

	var saves atomic.Int32
	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]*FileVaultProvider, 2)

	for i, fp := range []*FileVaultProvider{fp1, fp2} {
		wg.Add(1)
		go func(idx int, candidate *FileVaultProvider) {
			defer wg.Done()
			results[idx], errs[idx] = migrateLegacyDefaultVault(candidate, dir, vaultPath, keyPath, func(p *FileVaultProvider) error {
				saves.Add(1)
				time.Sleep(50 * time.Millisecond)
				return p.save()
			})
		}(i, fp)
	}
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, int32(1), saves.Load(), "only one caller must perform legacy vault migration")

	for _, res := range results {
		val, gErr := res.Get(context.Background(), "K")
		require.NoError(t, gErr)
		assert.Equal(t, "V", val)
	}

	keyBytes, err := os.ReadFile(keyPath)
	require.NoError(t, err)
	reopened, err := NewFileProvider(vaultPath, keyBytes)
	require.NoError(t, err)
	val, err := reopened.Get(context.Background(), "K")
	require.NoError(t, err)
	assert.Equal(t, "V", val)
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
