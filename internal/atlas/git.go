package atlas

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DriftStatus describes whether an artifact or memory has drifted behind HEAD.
type DriftStatus struct {
	Status        string `json:"status"` // fresh | drifted | unknown
	CommitsBehind int    `json:"commitsBehind"`
	LatestSHA     string `json:"latestSha,omitempty"`
}

// GitCommit is one commit summary for the Changelog view.
type GitCommit struct {
	SHA     string   `json:"sha"`
	Date    string   `json:"date"`
	Author  string   `json:"author"`
	Subject string   `json:"subject"`
	Files   []string `json:"files"`
}

// BranchInfo describes a git branch and its local Atlas index state.
type BranchInfo struct {
	Name        string `json:"name"`
	HeadSHA     string `json:"headSha"`
	CommitDate  string `json:"commitDate,omitempty"`
	IsCurrent   bool   `json:"isCurrent"`
	Indexed     bool   `json:"indexed"`
	IndexedSHA  string `json:"indexedSha,omitempty"`
	IndexedAt   string `json:"indexedAt,omitempty"`
	FileCount   int    `json:"fileCount"`
	SymbolCount int    `json:"symbolCount"`
	Stale       bool   `json:"stale"`
}

// TreeEntry is one file entry from `git ls-tree -r -z <ref>`.
type TreeEntry struct {
	Path    string
	BlobSHA string
	Mode    string
}

type driftCacheItem struct {
	expires time.Time
	value   DriftStatus
}

var (
	driftMu    sync.Mutex
	driftCache = map[string]driftCacheItem{}
)

// IsInsideRoot guards against path traversal outside a repository root.
func IsInsideRoot(rootPath, candidate string) bool {
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return false
	}
	absCand, err := filepath.Abs(filepath.Join(absRoot, candidate))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absCand)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// IsSafeGitRef rejects option-injection or control characters in branch/ref names.
func IsSafeGitRef(ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") || strings.ContainsAny(ref, " \t\r\n\x00~^:?*[\\") {
		return false
	}
	return true
}

func runGit(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// HeadSHA returns the short 12-char HEAD SHA of a git repository, or "".
func HeadSHA(ctx context.Context, root string) string {
	out, err := runGit(ctx, root, "rev-parse", "--short=12", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// CurrentBranch returns the currently checked-out branch name (or short SHA if detached).
func CurrentBranch(ctx context.Context, root string) string {
	if root == "" {
		return ""
	}
	out, err := runGit(ctx, root, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" {
		if sha := HeadSHA(ctx, root); sha != "" {
			return sha
		}
	}
	return b
}

// ResolveRefSHA resolves a branch/tag/commit ref to a short 12-char commit SHA.
func ResolveRefSHA(ctx context.Context, root, ref string) (string, error) {
	if !IsSafeGitRef(ref) {
		return "", fmt.Errorf("invalid git ref %q", ref)
	}
	out, err := runGit(ctx, root, "rev-parse", "--short=12", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("git ref %q not found", ref)
	}
	return strings.TrimSpace(string(out)), nil
}

// ListGitBranches returns local git branches sorted by most recent commit date.
func ListGitBranches(ctx context.Context, root string) ([]BranchInfo, error) {
	if root == "" {
		return []BranchInfo{}, nil
	}
	out, err := runGit(ctx, root, "for-each-ref",
		"--sort=-committerdate",
		"--format=%(refname:short)%1f%(objectname:short=12)%1f%(committerdate:iso-strict)%1f%(HEAD)",
		"refs/heads")
	if err != nil {
		return nil, err
	}
	res := []BranchInfo{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 4 || parts[0] == "" {
			continue
		}
		res = append(res, BranchInfo{
			Name:       parts[0],
			HeadSHA:    parts[1],
			CommitDate: parts[2],
			IsCurrent:  strings.TrimSpace(parts[3]) == "*",
		})
	}
	return res, nil
}

// DiffFileChange describes one file changed between two git refs.
type DiffFileChange struct {
	Status  string `json:"status"` // A | M | D | R
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
}

// DiffBranches lists files changed between baseRef and targetRef using git diff --name-status.
func DiffBranches(ctx context.Context, root, baseRef, targetRef string) ([]DiffFileChange, error) {
	if root == "" {
		return nil, fmt.Errorf("repository root is required")
	}
	if !IsSafeGitRef(baseRef) || !IsSafeGitRef(targetRef) {
		return nil, fmt.Errorf("invalid git ref")
	}
	out, err := runGit(ctx, root, "diff", "--name-status", "-z", baseRef+".."+targetRef)
	if err != nil {
		return nil, err
	}
	tokens := bytes.Split(out, []byte{0})
	changes := []DiffFileChange{}
	for i := 0; i < len(tokens); {
		st := string(tokens[i])
		i++
		if st == "" {
			continue
		}
		code := st[:1]
		if (code == "R" || code == "C") && i+1 < len(tokens) {
			oldP := filepath.ToSlash(string(tokens[i]))
			newP := filepath.ToSlash(string(tokens[i+1]))
			i += 2
			changes = append(changes, DiffFileChange{Status: code, Path: newP, OldPath: oldP})
		} else if i < len(tokens) {
			p := filepath.ToSlash(string(tokens[i]))
			i++
			changes = append(changes, DiffFileChange{Status: code, Path: p})
		}
	}
	return changes, nil
}

// ListTrackedFiles returns all git-tracked relative paths (POSIX slashes).
func ListTrackedFiles(ctx context.Context, root string) ([]string, error) {
	out, err := runGit(ctx, root, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	parts := bytes.Split(out, []byte{0})
	files := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		files = append(files, filepath.ToSlash(string(p)))
	}
	return files, nil
}

// ListTreeFiles lists all regular files (blobs) at a given git ref WITHOUT touching the working tree.
func ListTreeFiles(ctx context.Context, root, ref string) ([]TreeEntry, error) {
	if !IsSafeGitRef(ref) {
		return nil, fmt.Errorf("invalid git ref %q", ref)
	}
	out, err := runGit(ctx, root, "ls-tree", "-r", "-z", ref)
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s failed: %w", ref, err)
	}
	entries := []TreeEntry{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		tab := bytes.IndexByte(rec, '\t')
		if tab <= 0 {
			continue
		}
		meta := strings.Fields(string(rec[:tab]))
		if len(meta) < 3 || meta[1] != "blob" {
			continue
		}
		entries = append(entries, TreeEntry{
			Mode:    meta[0],
			BlobSHA: meta[2],
			Path:    filepath.ToSlash(string(rec[tab+1:])),
		})
	}
	return entries, nil
}

// ReadGitBlobs reads multiple git blobs in a single `git cat-file --batch` subprocess.
// Blobs larger than maxBytes are skipped without buffering them into memory.
func ReadGitBlobs(ctx context.Context, root string, blobSHAs []string, maxBytes int64) (map[string][]byte, error) {
	result := make(map[string][]byte, len(blobSHAs))
	if len(blobSHAs) == 0 {
		return result, nil
	}
	// Deduplicate input SHAs
	unique := make([]string, 0, len(blobSHAs))
	seen := make(map[string]bool, len(blobSHAs))
	for _, s := range blobSHAs {
		if s != "" && !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}

	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch")
	cmd.Dir = root
	var inBuf bytes.Buffer
	for _, s := range unique {
		inBuf.WriteString(s)
		inBuf.WriteByte('\n')
	}
	cmd.Stdin = &inBuf

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(stdout, 64*1024)
	for range unique {
		header, err := br.ReadString('\n')
		if err != nil {
			break
		}
		header = strings.TrimRight(header, "\r\n")
		parts := strings.Fields(header)
		if len(parts) < 3 || parts[1] == "missing" {
			continue
		}
		sha := parts[0]
		sz, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || sz < 0 {
			continue
		}
		if maxBytes > 0 && sz > maxBytes {
			// Discard oversized blob + trailing newline
			if _, err := io.CopyN(io.Discard, br, sz+1); err != nil {
				break
			}
			continue
		}
		buf := make([]byte, sz)
		if _, err := io.ReadFull(br, buf); err != nil {
			break
		}
		_, _ = br.ReadByte() // trailing '\n'
		result[sha] = buf
	}
	_ = cmd.Wait()
	return result, nil
}

// ComputeDrift counts commits touching relatedPaths between sourceSHA and HEAD.
func ComputeDrift(ctx context.Context, root, sourceSHA string, relatedPaths []string) DriftStatus {
	if root == "" || sourceSHA == "" || len(relatedPaths) == 0 {
		return DriftStatus{Status: "unknown"}
	}
	// The SHA comes from people and agents (sourceSha, verified_sha); one that looks like an option must not
	// reach git as one.
	if !IsSafeGitRef(sourceSHA) {
		return DriftStatus{Status: "unknown"}
	}
	if _, err := os.Stat(root); err != nil {
		return DriftStatus{Status: "unknown"}
	}

	key := root + "|" + sourceSHA + "|" + strings.Join(relatedPaths, ",")
	driftMu.Lock()
	if item, ok := driftCache[key]; ok && time.Now().Before(item.expires) {
		driftMu.Unlock()
		return item.value
	}
	driftMu.Unlock()

	safe := make([]string, 0, len(relatedPaths))
	for _, p := range relatedPaths {
		p = strings.TrimSpace(p)
		if p != "" && !filepath.IsAbs(p) && IsInsideRoot(root, p) {
			safe = append(safe, p)
		}
	}
	if len(safe) == 0 {
		return DriftStatus{Status: "unknown"}
	}

	args := append([]string{"log", sourceSHA + "..HEAD", "--format=%h", "--"}, safe...)
	out, err := runGit(ctx, root, args...)
	if err != nil {
		return DriftStatus{Status: "unknown"}
	}
	var shas []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			shas = append(shas, line)
		}
	}
	val := DriftStatus{Status: "fresh"}
	if len(shas) > 0 {
		val = DriftStatus{Status: "drifted", CommitsBehind: len(shas), LatestSHA: shas[0]}
	}

	driftMu.Lock()
	driftCache[key] = driftCacheItem{expires: time.Now().Add(15 * time.Second), value: val}
	driftMu.Unlock()
	return val
}

// RecentCommits returns recent git commits with their touched files for HEAD (or a specific branch/ref).
func RecentCommits(ctx context.Context, root string, limit int) []GitCommit {
	return RecentCommitsForRef(ctx, root, "", limit)
}

// RecentCommitsForRef returns recent git commits on a specific branch/ref (or HEAD if ref is empty).
func RecentCommitsForRef(ctx context.Context, root, ref string, limit int) []GitCommit {
	if root == "" {
		return []GitCommit{}
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	args := []string{"log"}
	if ref != "" && IsSafeGitRef(ref) {
		args = append(args, ref)
	}
	args = append(args, "-n", strconv.Itoa(limit),
		"--pretty=format:---COMMIT---%n%h%x1f%aI%x1f%an%x1f%s", "--name-only")
	out, err := runGit(ctx, root, args...)
	if err != nil {
		return []GitCommit{}
	}
	chunks := strings.Split(string(out), "---COMMIT---")
	res := make([]GitCommit, 0, len(chunks))
	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		lines := strings.Split(chunk, "\n")
		parts := strings.Split(lines[0], "\x1f")
		if len(parts) < 4 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		files := []string{}
		for _, f := range lines[1:] {
			f = strings.TrimSpace(f)
			if f != "" {
				files = append(files, f)
			}
		}
		res = append(res, GitCommit{
			SHA:     parts[0],
			Date:    parts[1],
			Author:  parts[2],
			Subject: parts[3],
			Files:   files,
		})
	}
	return res
}

// IsGitRepo reports whether dir is inside a valid git working tree.
func IsGitRepo(ctx context.Context, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	out, err := runGit(ctx, dir, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// safePathWithinRoot joins relPath under rootPath and verifies that neither
// lexical traversal ("..") nor symlinks escape rootPath.
func safePathWithinRoot(rootPath, relPath string) (string, error) {
	if strings.TrimSpace(rootPath) == "" {
		return "", fmt.Errorf("empty repository root")
	}
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relPath)))
	if cleaned == "" || cleaned == "." || filepath.IsAbs(cleaned) ||
		cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid path %q", relPath)
	}
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(absRoot, cleaned)
	realTarget, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q escapes repository root", relPath)
	}
	return realTarget, nil
}
