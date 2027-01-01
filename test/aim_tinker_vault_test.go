package test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/driver/host"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAim_TinkerVaultIntegration(t *testing.T) {
	ctx := context.Background()

	// Never mutate the production OS keychain namespace during tests.
	// Load credentials from environment variables, or read-only from the OS
	// keychain when explicitly opted in via ACTR_RUN_LIVE_KEYCHAIN_TEST=1.
	tinkerKey := os.Getenv("TINKER_API_KEY")
	baseURL := os.Getenv("TINKER_API_BASE_URL")
	if (tinkerKey == "" || baseURL == "") && os.Getenv("ACTR_RUN_LIVE_KEYCHAIN_TEST") == "1" {
		keychainV := vault.NewKeychainProvider("com.github.actr.secrets")
		if tinkerKey == "" {
			if v, err := keychainV.Get(ctx, "TINKER_API_KEY"); err == nil {
				tinkerKey = v
			}
		}
		if baseURL == "" {
			if v, err := keychainV.Get(ctx, "TINKER_API_BASE_URL"); err == nil {
				baseURL = v
			}
		}
	}
	if tinkerKey == "" {
		t.Skip("TINKER_API_KEY not configured (set env var or ACTR_RUN_LIVE_KEYCHAIN_TEST=1); skipping live Tinker API test")
	}
	if baseURL == "" {
		baseURL = "https://tinker.thinkingmachines.dev/services/tinker-prod/oai/api/v1"
	}

	tmpDir := t.TempDir()
	vaultPath := filepath.Join(tmpDir, "tinker-vault.enc")
	testVault, err := vault.NewFileProvider(vaultPath, []byte("test-passphrase-tinker"))
	require.NoError(t, err)
	require.NoError(t, testVault.Set(ctx, "TINKER_API_KEY", tinkerKey))
	require.NoError(t, testVault.Set(ctx, "TINKER_API_BASE_URL", baseURL))

	workDir := filepath.Join(tmpDir, "aim-work")
	require.NoError(t, os.MkdirAll(workDir, 0o755))

	var logCapture safeBuffer
	coord := engine.NewCoordinator(host.NewDriver(), nil, workDir).
		WithColor(false).
		WithVault(testVault).
		WithOutput(&logCapture, &logCapture).
		WithRepoAlias("aim").
		WithRepositoryURL("https://github.com/adrijshikhar/aim")

	// Test 1: Trusted Aim Workflow Execution (Simulating .github/workflows/ci.yml step)
	t.Run("TrustedAimCI_TinkerResolutionAndMasking", func(t *testing.T) {
		logCapture.Reset()
		job := &protocol.JobSpecification{
			ID:        "job-aim-ci-1",
			JobID:     "job-aim-ci-1",
			JobName:   "Run Web Dashboard E2E Tests (Aim CI)",
			EventName: "push",
			Variables: map[string]string{
				"GITHUB_REPOSITORY": "adrijshikhar/aim",
			},
			Steps: []protocol.Step{
				{
					ID:   "step-tinker-auth",
					Name: "Authenticate and Validate Tinker API",
					Type: "script",
					Environment: map[string]string{
						"TINKER_API_KEY":      "",
						"TINKER_API_BASE_URL": "",
					},
					Script: `
						if [ -z "$TINKER_API_KEY" ]; then
							echo "ERROR: TINKER_API_KEY was not resolved from vault"
							exit 1
						fi
						if [ -z "$TINKER_API_BASE_URL" ]; then
							echo "ERROR: TINKER_API_BASE_URL was not resolved from vault"
							exit 1
						fi

						# Verify Tinker API connectivity using resolved secret
						STATUS=$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer $TINKER_API_KEY" "$TINKER_API_BASE_URL/models")
						echo "Tinker API HTTP Status: $STATUS"

						if [ "$STATUS" != "200" ]; then
							echo "ERROR: Tinker API returned non-200 status: $STATUS"
							exit 1
						fi

						# Intentionally attempt to echo the key to prove secret masking
						echo "MASK_CHECK: KEY_IS=$TINKER_API_KEY"
					`,
				},
			},
		}

		resp, err := coord.ExecuteJob(ctx, job, "", "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "success", resp.Conclusion)

		output := logCapture.String()
		// 1. Proves live Tinker API authentication succeeded
		assert.Contains(t, output, "Tinker API HTTP Status: 200")
		// 2. Proves raw secret value NEVER appears in runner output
		assert.NotContains(t, output, tinkerKey, "Raw TINKER_API_KEY must NEVER leak into step logs")
		// 3. Proves secret was redacted to ***
		assert.Contains(t, output, "MASK_CHECK: KEY_IS=***")
	})

	// Test 2: Fork Guard Protection on Aim PR
	t.Run("ForkGuard_UntrustedAimPRDenied", func(t *testing.T) {
		logCapture.Reset()
		forkJob := &protocol.JobSpecification{
			ID:        "job-aim-fork-1",
			JobID:     "job-aim-fork-1",
			JobName:   "Untrusted Fork PR Job",
			EventName: "pull_request",
			Variables: map[string]string{
				"GITHUB_HEAD_REF_REPO": "untrusted-fork/aim",
				"GITHUB_REPOSITORY":    "adrijshikhar/aim",
			},
			Steps: []protocol.Step{
				{
					ID:   "step-exfiltrate",
					Name: "Attempt Exfiltration",
					Type: "script",
					Environment: map[string]string{
						"TINKER_API_KEY": "",
					},
					Script: `
						echo "FORK_KEY_VAL='$TINKER_API_KEY'"
					`,
				},
			},
		}

		resp, err := coord.ExecuteJob(ctx, forkJob, "", "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "success", resp.Conclusion)

		output := logCapture.String()
		assert.NotContains(t, output, tinkerKey)
		assert.Contains(t, output, "FORK_KEY_VAL=''")
		assert.Contains(t, output, "Vault secret resolution blocked for untrusted fork PR: TINKER_API_KEY")
	})

	// Test 3: Aim Web Workspace Step Execution
	t.Run("AimWebWorkspace_SecretFulfillment", func(t *testing.T) {
		logCapture.Reset()
		job := &protocol.JobSpecification{
			ID:        "job-aim-web-1",
			JobID:     "job-aim-web-1",
			JobName:   "Aim Web E2E Step Execution",
			EventName: "push",
			Variables: map[string]string{
				"GITHUB_REPOSITORY": "adrijshikhar/aim",
			},
			Steps: []protocol.Step{
				{
					ID:               "step-node-env",
					Name:             "Verify Node process.env in aim/web",
					Type:             "script",
					WorkingDirectory: "web",
					Environment: map[string]string{
						"TINKER_API_KEY":      "",
						"TINKER_API_BASE_URL": "",
					},
					Script: `
						node -e '
							const isLive = Boolean(process.env.TINKER_API_KEY);
							const hasBase = Boolean(process.env.TINKER_API_BASE_URL);
							console.log("AIM_WEB_TINKER_CONFIGURED:", isLive && hasBase);
						'
					`,
				},
			},
		}

		resp, err := coord.ExecuteJob(ctx, job, "", "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "success", resp.Conclusion)

		output := logCapture.String()
		assert.Contains(t, output, "AIM_WEB_TINKER_CONFIGURED: true")
		assert.NotContains(t, output, tinkerKey)
	})
}
