package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkoutRig runs the generated checkout script against local repositories in place of github.com.
type checkoutRig struct {
	t         *testing.T
	root      string
	env       []string
	workspace string
}

func newCheckoutRig(t *testing.T) *checkoutRig {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	config := filepath.Join(root, "gitconfig")
	require.NoError(t, os.WriteFile(config, []byte(
		"[user]\n\tname = t\n\temail = t@example.invalid\n[init]\n\tdefaultBranch = main\n"+
			"[url \""+filepath.ToSlash(root)+"/\"]\n\tinsteadOf = https://github.com/\n"+
			"[url \""+filepath.ToSlash(root)+"/owner/\"]\n\tinsteadOf = https://github.com/OWNER/\n"), 0o600))
	workspace := filepath.Join(root, "workspace")
	require.NoError(t, os.Mkdir(workspace, 0o755))
	return &checkoutRig{t: t, root: root, workspace: workspace, env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + root, "TMPDIR=" + root,
		"GIT_CONFIG_GLOBAL=" + config, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
	}}
}

func (r *checkoutRig) git(repo string, args ...string) string {
	r.t.Helper()
	return r.gitIn(filepath.Join(r.root, repo+".git"), args...)
}

func (r *checkoutRig) gitIn(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	require.NoError(r.t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// commit writes docs/state, so that every repository has a folder called docs, and names the commit.
func (r *checkoutRig) commit(repo, state string) string {
	r.t.Helper()
	docs := filepath.Join(r.root, repo+".git", "docs")
	if _, err := os.Stat(docs); err != nil {
		require.NoError(r.t, os.MkdirAll(docs, 0o755))
		r.git(repo, "init", "-q")
	}
	require.NoError(r.t, os.WriteFile(filepath.Join(docs, "state"), []byte(state), 0o600))
	r.git(repo, "add", ".")
	r.git(repo, "commit", "-qm", state)
	return r.git(repo, "rev-parse", "HEAD")
}

// run executes the script as a job of owner/repo and returns the state of the checked out files.
func (r *checkoutRig) run(inputs map[string]string, sha string) (string, error) {
	r.t.Helper()
	env := map[string]string{
		"GITHUB_WORKSPACE":  r.workspace,
		"GITHUB_REPOSITORY": "owner/repo",
		"GITHUB_SHA":        sha,
		"GITHUB_REF":        "refs/heads/main",
	}
	script := generateCheckoutScript(protocol.JobStep{Inputs: inputs}, env)
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = r.workspace
	cmd.Env = append([]string{}, r.env...)
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return string(out), err
	}
	state, err := os.ReadFile(filepath.Join(r.workspace, "docs", "state"))
	require.NoError(r.t, err)
	return string(state), nil
}

func TestCheckoutScript_EndsOnTheNamedRevision(t *testing.T) {
	// "docs" is a tag, "side" a branch, and both are also names in the repository.
	for name, ref := range map[string]string{
		"tag":                           "v1",
		"tag named like a folder":       "docs",
		"branch":                        "feature",
		"branch named like a folder":    "side",
		"full name of a branch":         "refs/heads/side",
		"full name of a tag":            "refs/tags/docs",
		"commit":                        "SHA",
		"nothing: the job's own commit": "",
	} {
		t.Run(name, func(t *testing.T) {
			r := newCheckoutRig(t)
			require.NoError(t, os.MkdirAll(filepath.Join(r.root, "owner/repo.git", "side"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(r.root, "owner/repo.git", "side", "file"), nil, 0o600))
			old := r.commit("owner/repo", "old")
			for _, args := range [][]string{{"tag", "v1"}, {"tag", "docs"}, {"branch", "feature"}, {"branch", "side"}} {
				r.git("owner/repo", args...)
			}
			// The job's own commit is the other one, so that taking it by mistake shows.
			jobSHA := r.commit("owner/repo", "new")
			switch ref {
			case "SHA":
				ref = old
			case "":
				jobSHA = old
			}
			state, err := r.run(map[string]string{"repository": "owner/repo", "ref": ref}, jobSHA)
			require.NoError(t, err, state)
			assert.Equal(t, "old", state)
		})
	}
}

func TestCheckoutScript_OtherRepositoryWithoutRefUsesItsDefaultBranch(t *testing.T) {
	r := newCheckoutRig(t)
	sha := r.commit("owner/repo", "mine")
	r.commit("owner/other", "first")
	r.git("owner/other", "branch", "-m", "trunk")

	// The folder was used for the job's own repository before.
	state, err := r.run(nil, sha)
	require.NoError(t, err, state)
	require.Equal(t, "mine", state)

	for _, want := range []string{"first", "second"} {
		if want == "second" {
			r.commit("owner/other", want)
		}
		state, err = r.run(map[string]string{"repository": "owner/other"}, sha)
		require.NoError(t, err, state)
		assert.Equal(t, want, state)
		// On the branch and with the right origin, a job can commit and push, and origin/trunk is fresh.
		assert.Equal(t, "refs/heads/trunk", r.gitIn(r.workspace, "symbolic-ref", "HEAD"))
		assert.Equal(t, r.gitIn(r.workspace, "rev-parse", "HEAD"), r.gitIn(r.workspace, "rev-parse", "refs/remotes/origin/trunk"))
		assert.Equal(t, "https://github.com/owner/other.git", r.gitIn(r.workspace, "config", "remote.origin.url"))
	}
}

func TestCheckoutScript_MissingRefFailsAndSaysWhy(t *testing.T) {
	r := newCheckoutRig(t)
	sha := r.commit("owner/repo", "only")
	r.git("owner/repo", "branch", "gone")
	inputs := map[string]string{"ref": "gone"}

	state, err := r.run(inputs, sha)
	require.NoError(t, err, state)

	// The folder still has the branch from the first run.
	r.git("owner/repo", "branch", "-D", "gone")
	out, err := r.run(inputs, sha)
	require.Error(t, err)
	assert.Contains(t, out, "couldn't find remote ref gone")
}

func TestCheckoutScript_OwnRepositoryInOtherCaseUsesTheJobsCommit(t *testing.T) {
	r := newCheckoutRig(t)
	sha := r.commit("owner/repo", "old")
	r.commit("owner/repo", "new")

	state, err := r.run(map[string]string{"repository": "OWNER/repo"}, sha)
	require.NoError(t, err, state)
	assert.Equal(t, "old", state)
}

func TestCheckoutScript_RejectsLeadingDashRef(t *testing.T) {
	r := newCheckoutRig(t)
	sha := r.commit("owner/repo", "only")

	out, err := r.run(map[string]string{"ref": "--upload-pack=evil"}, sha)
	require.Error(t, err)
	assert.Contains(t, out, "invalid ref format")
}
