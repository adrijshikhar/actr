package action

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
)

const (
	defaultActionHTTPTimeout  = 2 * time.Minute
	maxArchiveEntries         = 20000
	maxTotalArchiveBytes      = 500 * 1024 * 1024 // 500MB
	maxCompressedArchiveBytes = 500 * 1024 * 1024 // 500MB
	maxSingleFileSize         = 100 * 1024 * 1024 // 100MB
	maxArchiveHeaderBytes     = 64 * 1024 * 1024  // 64MB
)

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultActionHTTPTimeout}
}

func actionMetaPaths(baseDir, owner, repo, cleanVersion string) (markerFile, lockFilePath string) {
	sum := sha256.Sum256([]byte(owner + "\x00" + repo + "\x00" + cleanVersion))
	keyHex := hex.EncodeToString(sum[:])
	metaDir := filepath.Join(baseDir, "_actions_meta")
	return filepath.Join(metaDir, keyHex+".completed"), filepath.Join(metaDir, keyHex+".lock")
}

func isValidRefSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	if strings.ContainsAny(s, `/\?#%`) || filepath.VolumeName(s) != "" {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

type boundedReader struct {
	r         io.Reader
	remaining int64
	exceeded  bool
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var probe [1]byte
		n, err := b.r.Read(probe[:])
		if n > 0 {
			b.exceeded = true
			return 0, fmt.Errorf("stream exceeds maximum allowed size")
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.r.Read(p)
	b.remaining -= int64(n)
	return n, err
}

var (
	// ErrPathTraversal indicates an archive entry attempts path traversal outside destination.
	ErrPathTraversal = errors.New("archive contains invalid path traversal")
	// ErrInvalidReference indicates an invalid action step reference name or format.
	ErrInvalidReference = errors.New("invalid action reference")

	errCacheRootMissing = errors.New("action cache root directory missing")
)

// Resolver resolves action references to local filesystem paths.
type Resolver interface {
	Resolve(ctx context.Context, ref *protocol.StepReference) (string, error)
}

// ActionResolver downloads, verifies, and caches remote actions.
type ActionResolver struct {
	BaseDir    string
	HTTPClient *http.Client
	BaseURL    string // for testing; defaults to "https://codeload.github.com"
}

var _ Resolver = (*ActionResolver)(nil)

// NewActionResolver creates a new ActionResolver instance with default options.
func NewActionResolver(baseDir string, client *http.Client) *ActionResolver {
	if client == nil {
		client = defaultHTTPClient()
	}
	if absBase, err := filepath.Abs(baseDir); err == nil {
		baseDir = absBase
	}
	return &ActionResolver{
		BaseDir:    baseDir,
		HTTPClient: client,
		BaseURL:    "https://codeload.github.com",
	}
}

type resolvedActionTarget struct {
	owner        string
	repo         string
	cleanVersion string
	subpath      string
	destDir      string
	markerFile   string
	lockFilePath string
}

// Resolve resolves a StepReference to a local directory path, downloading and extracting it if needed.
func (r *ActionResolver) Resolve(ctx context.Context, ref *protocol.StepReference) (string, error) {
	if ref == nil || strings.TrimSpace(ref.Name) == "" {
		return "", ErrInvalidReference
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	target, err := r.parseActionRef(ref)
	if err != nil {
		return "", err
	}

	// Fast path: check if already downloaded and completed.
	if resolved, ok, err := r.tryCachedAction(target, false); err != nil {
		return "", err
	} else if ok {
		return resolved, nil
	}

	// Ensure isolated metadata directory exists for lock and marker files.
	metaDir := filepath.Dir(target.markerFile)
	if err := os.MkdirAll(metaDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create action metadata directory %s: %w", metaDir, err)
	}

	lockF, err := os.OpenFile(target.lockFilePath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return "", fmt.Errorf("failed to open lock file %s: %w", target.lockFilePath, err)
	}
	defer func() {
		_ = unlockFile(lockF)
		_ = lockF.Close()
	}()

	// Acquire cross-platform exclusive advisory lock with context cancellation support.
	if err := lockFile(ctx, lockF); err != nil {
		return "", fmt.Errorf("failed to acquire advisory lock on %s: %w", target.lockFilePath, err)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// Re-check markerFile after acquiring the lock (another process might have completed it).
	// Remove stale marker before repairing so concurrent fast-path readers never observe
	// a partially extracted directory.
	if resolved, ok, err := r.tryCachedAction(target, true); err != nil {
		return "", err
	} else if ok {
		return resolved, nil
	}

	tmpDir, err := r.downloadAndExtractAction(ctx, target)
	if err != nil {
		return "", err
	}

	var published bool
	defer func() {
		if !published {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	resolved, err := r.publishCachedAction(target, tmpDir)
	if err != nil {
		return "", err
	}
	published = true
	return resolved, nil
}

func (r *ActionResolver) parseActionRef(ref *protocol.StepReference) (resolvedActionTarget, error) {
	trimmedName := strings.Trim(strings.TrimSpace(ref.Name), "/")
	parts := strings.Split(trimmedName, "/")
	var cleanParts []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			cleanParts = append(cleanParts, p)
		}
	}
	if len(cleanParts) < 2 {
		return resolvedActionTarget{}, ErrInvalidReference
	}

	owner := cleanParts[0]
	repo := cleanParts[1]
	if !isValidRefSegment(owner) || !isValidRefSegment(repo) {
		return resolvedActionTarget{}, ErrInvalidReference
	}

	var subpath string
	if len(cleanParts) > 2 {
		subpath = filepath.Join(cleanParts[2:]...)
	}
	if trimmedPath := strings.TrimSpace(ref.Path); trimmedPath != "" {
		if subpath != "" {
			subpath = filepath.Join(subpath, trimmedPath)
		} else {
			subpath = trimmedPath
		}
	}
	if subpath != "" {
		cleanSub := filepath.Clean(subpath)
		if strings.HasPrefix(cleanSub, "..") || filepath.IsAbs(cleanSub) {
			return resolvedActionTarget{}, ErrPathTraversal
		}
		subpath = cleanSub
	}

	version := strings.TrimSpace(ref.Ref)
	if version == "" {
		version = strings.TrimSpace(ref.Version)
	}
	if version == "" {
		version = "main"
	}
	if !isValidRefSegment(version) {
		return resolvedActionTarget{}, ErrPathTraversal
	}
	cleanVersion := filepath.Clean(version)
	if !isValidRefSegment(cleanVersion) || strings.HasPrefix(cleanVersion, "..") || filepath.IsAbs(cleanVersion) {
		return resolvedActionTarget{}, ErrPathTraversal
	}

	baseDir := r.BaseDir
	if absBase, err := filepath.Abs(baseDir); err == nil {
		baseDir = absBase
	}
	destDir := filepath.Join(baseDir, "_actions", owner, repo, cleanVersion)
	markerFile, lockFilePath := actionMetaPaths(baseDir, owner, repo, cleanVersion)

	return resolvedActionTarget{
		owner:        owner,
		repo:         repo,
		cleanVersion: cleanVersion,
		subpath:      subpath,
		destDir:      destDir,
		markerFile:   markerFile,
		lockFilePath: lockFilePath,
	}, nil
}

func (r *ActionResolver) tryCachedAction(target resolvedActionTarget, removeStaleMarker bool) (string, bool, error) {
	if _, err := os.Stat(target.markerFile); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}

	resolved, err := filepath.Abs(filepath.Join(target.destDir, target.subpath))
	if err != nil {
		return "", false, err
	}
	if _, err := verifyWithinDest(target.destDir, resolved); err == nil {
		return resolved, true, nil
	} else if !errors.Is(err, errCacheRootMissing) {
		return "", false, err
	}

	if removeStaleMarker {
		if err := os.Remove(target.markerFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", false, fmt.Errorf("failed to remove stale completed marker %s: %w", target.markerFile, err)
		}
	}
	return "", false, nil
}

func (r *ActionResolver) downloadAndExtractAction(ctx context.Context, target resolvedActionTarget) (string, error) {
	baseURL := r.BaseURL
	if baseURL == "" {
		baseURL = "https://codeload.github.com"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	reqURL := fmt.Sprintf("%s/%s/%s/tar.gz/%s",
		baseURL,
		url.PathEscape(target.owner),
		url.PathEscape(target.repo),
		url.PathEscape(target.cleanVersion),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create download request: %w", err)
	}

	client := r.HTTPClient
	if client == nil {
		client = defaultHTTPClient()
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to download action %s/%s@%s: %w", target.owner, target.repo, target.cleanVersion, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d (%s) downloading action %s/%s@%s", resp.StatusCode, resp.Status, target.owner, target.repo, target.cleanVersion)
	}

	bodyReader := &boundedReader{r: resp.Body, remaining: maxCompressedArchiveBytes}
	gz, err := gzip.NewReader(bodyReader)
	if err != nil {
		return "", fmt.Errorf("failed to create gzip reader for %s/%s@%s: %w", target.owner, target.repo, target.cleanVersion, err)
	}
	defer func() {
		_ = gz.Close()
	}()

	gzReader := &boundedReader{r: gz, remaining: maxTotalArchiveBytes + maxArchiveHeaderBytes}
	tr := tar.NewReader(gzReader)

	destParent := filepath.Dir(target.destDir)
	if err := os.MkdirAll(destParent, 0755); err != nil {
		return "", fmt.Errorf("failed to create destination parent directory: %w", err)
	}
	tmpDir, err := os.MkdirTemp(destParent, ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("failed to create staging directory: %w", err)
	}
	if err := os.Chmod(tmpDir, 0755); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", fmt.Errorf("failed to chmod staging directory: %w", err)
	}

	var success bool
	defer func() {
		if !success {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	cleanDest := filepath.Clean(tmpDir)
	if evalDest, err := filepath.EvalSymlinks(cleanDest); err == nil {
		cleanDest = filepath.Clean(evalDest)
	}

	if err := extractTarArchive(ctx, tr, cleanDest); err != nil {
		return "", err
	}

	success = true
	return tmpDir, nil
}

func (r *ActionResolver) publishCachedAction(target resolvedActionTarget, tmpDir string) (string, error) {
	destParent := filepath.Dir(target.destDir)
	var oldDir string
	if _, statErr := os.Lstat(target.destDir); statErr == nil {
		oldDir = filepath.Join(destParent, ".old-"+filepath.Base(tmpDir))
		if err := os.Rename(target.destDir, oldDir); err != nil {
			return "", fmt.Errorf("failed to move stale destination %s: %w", target.destDir, err)
		}
	}
	if err := os.Rename(tmpDir, target.destDir); err != nil {
		if oldDir != "" {
			_ = os.Rename(oldDir, target.destDir)
		}
		return "", fmt.Errorf("failed to publish action directory %s: %w", target.destDir, err)
	}
	if oldDir != "" {
		_ = os.RemoveAll(oldDir)
	}

	if err := config.WriteFileAtomic(target.markerFile, []byte(time.Now().UTC().Format(time.RFC3339)), 0o644); err != nil {
		return "", fmt.Errorf("failed to write completed marker: %w", err)
	}

	resolved, err := filepath.Abs(filepath.Join(target.destDir, target.subpath))
	if err != nil {
		return "", err
	}
	if _, err := verifyWithinDest(target.destDir, resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func isPathWithin(cleanBase, cleanCandidate string) bool {
	if cleanCandidate == cleanBase {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(cleanCandidate, strings.TrimSuffix(cleanBase, sep)+sep)
}

func verifyWithinDest(destDir, candidate string) (string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}
	evalDest, err := filepath.EvalSymlinks(absDest)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", errCacheRootMissing
		}
		return "", err
	}
	evalCand, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	cleanDest := filepath.Clean(evalDest)
	cleanCand := filepath.Clean(evalCand)
	if !isPathWithin(cleanDest, cleanCand) {
		return "", ErrPathTraversal
	}
	return cleanCand, nil
}

func extractTarArchive(ctx context.Context, tr *tar.Reader, cleanDest string) error {
	// Zero-allocation streaming buffer reused across files.
	buf := make([]byte, 32*1024)
	var totalEntries int
	var totalBytes int64
	var totalHeaderBytes int64

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("archive read error: %w", err)
		}

		totalEntries++
		if totalEntries > maxArchiveEntries {
			return fmt.Errorf("archive exceeds entry limit of %d entries", maxArchiveEntries)
		}
		totalHeaderBytes += int64(len(hdr.Name) + len(hdr.Linkname) + 512)
		if totalHeaderBytes > maxArchiveHeaderBytes {
			return fmt.Errorf("archive exceeds header metadata limit of %d bytes", maxArchiveHeaderBytes)
		}

		if hdr.Typeflag == tar.TypeXHeader || hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}

		posixName := path.Clean(strings.ReplaceAll(hdr.Name, "\\", "/"))
		if posixName == "." || posixName == "" {
			continue
		}

		// Zip Slip validation on raw archive entry name.
		if strings.HasPrefix(posixName, "..") || strings.HasPrefix(posixName, "/") {
			return ErrPathTraversal
		}

		// Check for forbidden setuid / setgid.
		if hdr.Mode&06000 != 0 || hdr.FileInfo().Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			return fmt.Errorf("archive entry %s contains forbidden setuid/setgid bits", hdr.Name)
		}

		// Strip top-level directory segment if present (GitHub codeload tarballs wrap entries in repo-ref/).
		var relPosix string
		if slashIdx := strings.IndexByte(posixName, '/'); slashIdx != -1 {
			relPosix = posixName[slashIdx+1:]
		} else {
			if hdr.Typeflag == tar.TypeDir {
				// Root directory entry itself.
				continue
			}
			relPosix = posixName
		}

		if relPosix == "" || relPosix == "." {
			continue
		}

		cleanTarget := filepath.Clean(filepath.Join(cleanDest, filepath.FromSlash(relPosix)))
		if !isPathWithin(cleanDest, cleanTarget) {
			return ErrPathTraversal
		}

		cleanEvalParent, err := ensureParentWithinDest(cleanDest, cleanTarget)
		if err != nil {
			return err
		}

		if err := extractTarEntry(tr, hdr, cleanDest, cleanTarget, cleanEvalParent, buf, &totalBytes); err != nil {
			return err
		}
	}

	return verifyExtractedSymlinks(cleanDest)
}

func ensureParentWithinDest(cleanDest, cleanTarget string) (string, error) {
	parentDir := filepath.Dir(cleanTarget)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create directory %s: %w", parentDir, err)
	}
	evalParent, err := filepath.EvalSymlinks(parentDir)
	if err != nil {
		return "", fmt.Errorf("failed to evaluate parent directory symlinks: %w", err)
	}
	cleanEvalParent := filepath.Clean(evalParent)
	if !isPathWithin(cleanDest, cleanEvalParent) {
		return "", fmt.Errorf("%w: target directory %s escapes destination through symlink", ErrPathTraversal, parentDir)
	}
	return cleanEvalParent, nil
}

func extractTarEntry(tr *tar.Reader, hdr *tar.Header, cleanDest, cleanTarget, cleanEvalParent string, buf []byte, totalBytes *int64) error {
	switch hdr.Typeflag {
	case tar.TypeDir:
		if err := os.MkdirAll(cleanTarget, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", cleanTarget, err)
		}
		return nil

	case tar.TypeReg:
		return extractTarRegularFile(tr, hdr, cleanTarget, buf, totalBytes)

	case tar.TypeSymlink:
		return extractTarSymlink(hdr, cleanDest, cleanTarget, cleanEvalParent)

	case tar.TypeLink:
		return extractTarHardlink(hdr, cleanDest, cleanTarget)

	default:
		if hdr.Typeflag == tar.TypeChar || hdr.Typeflag == tar.TypeBlock || hdr.Typeflag == tar.TypeFifo {
			return fmt.Errorf("unsupported special file type in archive: %v (%s)", hdr.Typeflag, hdr.Name)
		}
		return nil
	}
}

func extractTarRegularFile(tr *tar.Reader, hdr *tar.Header, cleanTarget string, buf []byte, totalBytes *int64) error {
	if fi, err := os.Lstat(cleanTarget); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		_ = os.Remove(cleanTarget)
	}

	var perm os.FileMode = 0644
	if hdr.Mode&0111 != 0 || hdr.FileInfo().Mode()&0111 != 0 {
		perm = 0755
	}

	remaining := maxTotalArchiveBytes - *totalBytes
	if remaining <= 0 {
		return fmt.Errorf("archive exceeds total size limit of 500MB")
	}
	fileLimit := int64(maxSingleFileSize)
	if remaining < fileLimit {
		fileLimit = remaining
	}

	out, err := os.OpenFile(cleanTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", cleanTarget, err)
	}

	limitedReader := io.LimitReader(tr, fileLimit+1)
	n, err := io.CopyBuffer(out, limitedReader, buf)
	if n > fileLimit {
		_ = out.Close()
		if fileLimit < maxSingleFileSize {
			return fmt.Errorf("archive exceeds total size limit of 500MB")
		}
		return fmt.Errorf("file %s exceeds maximum single file size limit of 100MB", hdr.Name)
	}
	*totalBytes += n
	if *totalBytes > maxTotalArchiveBytes {
		_ = out.Close()
		return fmt.Errorf("archive exceeds total size limit of 500MB")
	}
	if err != nil {
		_ = out.Close()
		return fmt.Errorf("failed to write file %s: %w", cleanTarget, err)
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("failed to close file %s: %w", cleanTarget, err)
	}

	_ = os.Chmod(cleanTarget, perm)
	return nil
}

func extractTarSymlink(hdr *tar.Header, cleanDest, cleanTarget, cleanEvalParent string) error {
	linkClean := filepath.FromSlash(path.Clean(strings.ReplaceAll(hdr.Linkname, "\\", "/")))
	if filepath.IsAbs(hdr.Linkname) || filepath.IsAbs(linkClean) {
		return fmt.Errorf("%w: absolute symlink %s -> %s rejected", ErrPathTraversal, hdr.Name, hdr.Linkname)
	}
	resolvedLinkTarget := filepath.Clean(filepath.Join(cleanEvalParent, linkClean))
	if !isPathWithin(cleanDest, resolvedLinkTarget) {
		return fmt.Errorf("%w: symlink %s targets %s outside destination %s", ErrPathTraversal, hdr.Name, hdr.Linkname, cleanDest)
	}
	if evalParentOfLink, evalErr := filepath.EvalSymlinks(filepath.Dir(resolvedLinkTarget)); evalErr == nil {
		finalEval := filepath.Clean(filepath.Join(evalParentOfLink, filepath.Base(resolvedLinkTarget)))
		if !isPathWithin(cleanDest, finalEval) {
			return fmt.Errorf("%w: symlink %s escapes via parent chain", ErrPathTraversal, hdr.Name)
		}
	}
	_ = os.Remove(cleanTarget)
	if err := os.Symlink(linkClean, cleanTarget); err != nil {
		return fmt.Errorf("failed to create symlink %s -> %s: %w", cleanTarget, hdr.Linkname, err)
	}
	// Verify resolved link target if resolvable, plus loop-safe containment check.
	if realTarget, err := filepath.EvalSymlinks(cleanTarget); err == nil {
		cleanReal := filepath.Clean(realTarget)
		if !isPathWithin(cleanDest, cleanReal) {
			_ = os.Remove(cleanTarget)
			return fmt.Errorf("%w: symlink %s resolves outside %s", ErrPathTraversal, hdr.Name, cleanDest)
		}
	}
	return nil
}

func extractTarHardlink(hdr *tar.Header, cleanDest, cleanTarget string) error {
	posixLink := path.Clean(strings.ReplaceAll(hdr.Linkname, "\\", "/"))
	if posixLink == "." || posixLink == "" || strings.HasPrefix(posixLink, "..") || strings.HasPrefix(posixLink, "/") {
		return fmt.Errorf("%w: hard link %s targets outside destination", ErrPathTraversal, hdr.Name)
	}
	var relPosixLink string
	if slashIdx := strings.IndexByte(posixLink, '/'); slashIdx != -1 {
		relPosixLink = posixLink[slashIdx+1:]
	} else {
		relPosixLink = posixLink
	}
	if relPosixLink == "" || relPosixLink == "." {
		return fmt.Errorf("%w: hard link %s has invalid target", ErrPathTraversal, hdr.Name)
	}
	cleanResolvedLink := filepath.Clean(filepath.Join(cleanDest, filepath.FromSlash(relPosixLink)))

	if !isPathWithin(cleanDest, cleanResolvedLink) {
		return fmt.Errorf("%w: hard link %s targets outside destination", ErrPathTraversal, hdr.Name)
	}

	evalLinkDir, err := filepath.EvalSymlinks(filepath.Dir(cleanResolvedLink))
	if err != nil {
		return fmt.Errorf("failed to evaluate hard link parent %s: %w", filepath.Dir(cleanResolvedLink), err)
	}
	cleanEvalLinkDir := filepath.Clean(evalLinkDir)
	if !isPathWithin(cleanDest, cleanEvalLinkDir) {
		return fmt.Errorf("%w: hard link target parent %s escapes destination", ErrPathTraversal, filepath.Dir(cleanResolvedLink))
	}

	fi, err := os.Lstat(cleanResolvedLink)
	if err != nil {
		return fmt.Errorf("hard link target %s not found: %w", cleanResolvedLink, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: hard link %s targets a symlink", ErrPathTraversal, hdr.Name)
	}

	_ = os.Remove(cleanTarget)
	if err := os.Link(cleanResolvedLink, cleanTarget); err != nil {
		return fmt.Errorf("failed to create hard link %s -> %s: %w", cleanTarget, cleanResolvedLink, err)
	}
	return nil
}

func verifyExtractedSymlinks(cleanDest string) error {
	return filepath.WalkDir(cleanDest, func(entryPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			realTarget, err := filepath.EvalSymlinks(entryPath)
			if err != nil {
				return fmt.Errorf("%w: symlink %s resolves outside destination: %w", ErrPathTraversal, entryPath, err)
			}
			cleanReal := filepath.Clean(realTarget)
			if !isPathWithin(cleanDest, cleanReal) {
				return fmt.Errorf("%w: symlink %s resolves outside destination", ErrPathTraversal, entryPath)
			}
		}
		return nil
	})
}
