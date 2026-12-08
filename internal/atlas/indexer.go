package atlas

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxFileBytes = 512 * 1024

var skipBasenames = map[string]bool{
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"go.sum":            true,
	"uv.lock":           true,
	"Cargo.lock":        true,
	"poetry.lock":       true,
}

var skipSegments = map[string]bool{
	"node_modules": true,
	".next":        true,
	"dist":         true,
	"build":        true,
	"vendor":       true,
	".venv":        true,
	"__pycache__":  true,
	"coverage":     true,
	".git":         true,
}

var extToLang = map[string]string{
	".ts":         "typescript",
	".tsx":        "typescript",
	".mts":        "typescript",
	".cts":        "typescript",
	".js":         "javascript",
	".jsx":        "javascript",
	".mjs":        "javascript",
	".cjs":        "javascript",
	".go":         "go",
	".rs":         "rust",
	".py":         "python",
	".md":         "markdown",
	".mdx":        "markdown",
	".yml":        "yaml",
	".yaml":       "yaml",
	".json":       "json",
	".sh":         "shell",
	".sql":        "sql",
	".toml":       "toml",
	".css":        "css",
	".html":       "html",
	".dockerfile": "dockerfile",
}

var (
	envSecretRe   = regexp.MustCompile(`(?i)^\.env(\.|$)`)
	envExampleRe  = regexp.MustCompile(`(?i)\.example$`)
	binaryExtRe   = regexp.MustCompile(`(?i)\.(pem|key|p12|pfx|jks|crt|der|png|jpg|jpeg|gif|webp|ico|woff|woff2|ttf|pdf|mp3|mp4|wav|zip|tar|gz|sqlite3?)$`)
	goModLineRe   = regexp.MustCompile(`(?m)^\s*module\s+(\S+)`)
	tsImportRe    = regexp.MustCompile(`(?m)^\s*import\s+(?:([^'"]+?)\s+from\s+)?['"]([^'"]+)['"]`)
	tsNamedImpRe  = regexp.MustCompile(`\{([^}]+)\}`)
	tsClassRe     = regexp.MustCompile(`^(export\s+)?(default\s+)?(abstract\s+)?class\s+([A-Za-z_][A-Za-z0-9_]*)(?:\s+extends\s+([A-Za-z0-9_.]+))?(?:\s+implements\s+([A-Za-z0-9_.,\s]+))?`)
	tsIfaceRe     = regexp.MustCompile(`^(export\s+)?interface\s+([A-Za-z_][A-Za-z0-9_]*)(?:\s+extends\s+([A-Za-z0-9_.,\s]+))?`)
	tsTypeRe      = regexp.MustCompile(`^(export\s+)?type\s+([A-Za-z_][A-Za-z0-9_]*)\s*=`)
	tsFuncRe      = regexp.MustCompile(`^(export\s+)?(default\s+)?(async\s+)?function\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	tsExportVarRe = regexp.MustCompile(`^export\s+const\s+([A-Za-z_][A-Za-z0-9_]*)\s*=`)
	tsLocalFnRe   = regexp.MustCompile(`^(?:const|let)\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:async\s*)?(?:\([^)]*\)|[A-Za-z_][A-Za-z0-9_]*)\s*=>`)
	tsMethodRe    = regexp.MustCompile(`^(?:public|private|protected|readonly|static|async|\s)*([A-Za-z_][A-Za-z0-9_]*)\s*\([^;]*\)\s*(?::[^{]+)?\{`)
	tsObjMethodRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*:\s*(?:async\s*)?(?:\([^)]*\)\s*=>|function\s*\()`)
	tsCallRe      = regexp.MustCompile(`(?:new\s+([A-Z][A-Za-z0-9_]*)\s*\(|(?:([A-Za-z_$][A-Za-z0-9_$]*)\.)?([A-Za-z_$][A-Za-z0-9_$]*)\s*\()`)
	pyFromImpRe   = regexp.MustCompile(`^from\s+([A-Za-z0-9_.]+)\s+import\s+(.+)$`)
	pyClassRe     = regexp.MustCompile(`^class\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\(([^)]*)\))?\s*:`)
	pyDefRe       = regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	pyFieldRe     = regexp.MustCompile(`^([a-z_][A-Za-z0-9_]*)\s*:\s*([^=]+)`)
	pyCallRe      = regexp.MustCompile(`(?:([A-Za-z_][A-Za-z0-9_]*)\.)?([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	mdHeadingRe   = regexp.MustCompile(`^(#{1,3})\s+(.+)$`)
)

var goBuiltins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true, "make": true, "max": true, "min": true,
	"new": true, "panic": true, "print": true, "println": true, "real": true, "recover": true,
	"bool": true, "byte": true, "error": true, "int": true, "int8": true, "int16": true,
	"int32": true, "int64": true, "uint": true, "uint8": true, "uint16": true, "uint32": true,
	"uint64": true, "uintptr": true, "float32": true, "float64": true, "rune": true, "string": true,
	"any": true, "nil": true, "true": true, "false": true,
}

var tsNoiseCalls = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true,
	"typeof": true, "await": true, "require": true, "import": true, "super": true, "function": true,
	"map": true, "filter": true, "reduce": true, "forEach": true, "find": true, "some": true,
	"every": true, "push": true, "pop": true, "shift": true, "unshift": true, "slice": true,
	"splice": true, "join": true, "split": true, "trim": true, "replace": true, "match": true,
	"includes": true, "indexOf": true, "startsWith": true, "endsWith": true, "toLowerCase": true,
	"toUpperCase": true, "toString": true, "valueOf": true, "keys": true, "values": true,
	"entries": true, "assign": true, "from": true, "isArray": true, "parse": true, "stringify": true,
	"log": true, "warn": true, "error": true, "info": true, "debug": true, "then": true,
	"finally": true, "resolve": true, "reject": true, "setTimeout": true, "clearTimeout": true,
	"setInterval": true, "clearInterval": true, "addEventListener": true, "removeEventListener": true,
	"preventDefault": true, "stopPropagation": true, "has": true, "get": true, "set": true, "delete": true,
	"add": true, "sort": true, "concat": true, "flat": true, "flatMap": true, "Number": true,
	"String": true, "Boolean": true, "Array": true, "Object": true, "Set": true, "Map": true,
	"Date": true, "Error": true, "Promise": true, "RegExp": true, "URL": true, "URLSearchParams": true,
	"encodeURIComponent": true, "decodeURIComponent": true, "parseInt": true, "parseFloat": true,
	"useState": true, "useEffect": true, "useMemo": true, "useCallback": true, "useRef": true, "useId": true,
}

var pyNoiseCalls = map[string]bool{
	"if": true, "for": true, "while": true, "return": true, "def": true, "class": true,
	"len": true, "str": true, "int": true, "float": true, "bool": true, "dict": true, "list": true,
	"set": true, "tuple": true, "range": true, "print": true, "isinstance": true, "issubclass": true,
	"getattr": true, "setattr": true, "hasattr": true, "delattr": true, "super": true, "enumerate": true,
	"zip": true, "min": true, "max": true, "sum": true, "any": true, "all": true, "open": true,
	"sorted": true, "reversed": true, "abs": true, "round": true, "type": true, "id": true,
	"repr": true, "hash": true, "callable": true, "iter": true, "next": true, "map": true, "filter": true,
	"append": true, "extend": true, "insert": true, "pop": true, "remove": true, "clear": true,
	"get": true, "items": true, "keys": true, "values": true, "update": true, "setdefault": true,
	"strip": true, "lstrip": true, "rstrip": true, "split": true, "rsplit": true, "join": true,
	"replace": true, "format": true, "startswith": true, "endswith": true, "lower": true, "upper": true,
	"encode": true, "decode": true, "add": true, "discard": true, "copy": true,
	"debug": true, "info": true, "warning": true, "error": true, "exception": true,
}

type rawSymbol struct {
	Name       string
	Kind       string
	ParentName string
	Signature  string
	StartLine  int
	EndLine    int
	Exported   int
}

type rawEdge struct {
	TargetPath   string
	SourceSymbol string
	TargetSymbol string
	Kind         string
}

type rawRef struct {
	Enclosing  string
	TargetName string
	Qualifier  string
	Kind       string // call | type_ref | import_sym
	Line       int
}

type goModuleInfo struct {
	dir        string
	modulePath string
}

// IndexReport summarizes an incremental repository indexing pass for a project branch.
type IndexReport struct {
	ProjectID    string `json:"projectId"`
	Branch       string `json:"branch"`
	SourceMode   string `json:"sourceMode"` // git-tree | worktree
	SHA          string `json:"sha"`
	TotalTracked int    `json:"totalTracked"`
	Indexed      int    `json:"indexed"`
	ReusedBlobs  int    `json:"reusedBlobs"`
	Unchanged    int    `json:"unchanged"`
	Removed      int    `json:"removed"`
	Skipped      int    `json:"skipped"`
	DurationMs   int64  `json:"durationMs"`
}

func isSecretOrSkipped(rel string) bool {
	parts := strings.Split(rel, "/")
	base := parts[len(parts)-1]
	if skipBasenames[base] {
		return true
	}
	for _, seg := range parts[:len(parts)-1] {
		if skipSegments[seg] {
			return true
		}
	}
	if envSecretRe.MatchString(base) && !envExampleRe.MatchString(base) {
		return true
	}
	if binaryExtRe.MatchString(base) {
		return true
	}
	return false
}

func detectLanguage(rel string) string {
	base := path.Base(rel)
	if base == "Makefile" || base == "Dockerfile" {
		return strings.ToLower(base)
	}
	return extToLang[strings.ToLower(path.Ext(base))]
}

func discoverGoModulesFromData(goModFiles map[string][]byte) []goModuleInfo {
	var mods []goModuleInfo
	for rel, b := range goModFiles {
		if m := goModLineRe.FindSubmatch(b); len(m) == 2 {
			d := path.Dir(rel)
			if d == "." {
				d = ""
			}
			mods = append(mods, goModuleInfo{dir: d, modulePath: string(m[1])})
		}
	}
	return mods
}

// IndexProject incrementally indexes the default/current branch of the linked git repo.
func (s *Store) IndexProject(ctx context.Context, projectID string) (*IndexReport, error) {
	return s.IndexBranch(ctx, projectID, "", "")
}

// IndexBranch incrementally indexes a specific git branch (or worktree) of projectID.
// When branch differs from the currently checked-out branch (and worktreePath is empty),
// files are read directly from git objects (`git ls-tree` + `git cat-file --batch`)
// WITHOUT touching the working tree, reusing cached blobs already stored in SQLite.
func (s *Store) IndexBranch(ctx context.Context, projectID, branch, worktreePath string) (*IndexReport, error) {
	started := time.Now()
	cfg, err := s.GetRepo(ctx, projectID)
	if err != nil {
		return nil, err
	}
	scanRoot := cfg.RootPath
	if strings.TrimSpace(worktreePath) != "" {
		absWT, err := filepath.Abs(strings.TrimSpace(worktreePath))
		if err != nil {
			return nil, err
		}
		if st, err := os.Stat(absWT); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("worktree directory does not exist: %s", absWT)
		}
		if !IsGitRepo(ctx, absWT) {
			return nil, fmt.Errorf("worktree directory is not a git repository: %s", absWT)
		}
		scanRoot = absWT
	}
	if scanRoot == "" {
		return nil, fmt.Errorf("no repository path configured for project %q", projectID)
	}
	if _, err := os.Stat(scanRoot); err != nil {
		return nil, fmt.Errorf("repository root missing: %s", scanRoot)
	}

	currentBranch := CurrentBranch(ctx, scanRoot)
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = currentBranch
	}

	// Choose scan mode:
	// - "worktree" if explicit worktreePath provided OR indexing the currently checked-out branch
	// - "git-tree" for any other branch/ref (never modifies working tree!)
	useGitTree := strings.TrimSpace(worktreePath) == "" && branch != "" && branch != currentBranch
	sourceMode := "worktree"
	var sha string
	if useGitTree {
		sourceMode = "git-tree"
		resolvedSHA, rerr := ResolveRefSHA(ctx, scanRoot, branch)
		if rerr != nil {
			return nil, rerr
		}
		sha = resolvedSHA
	} else {
		sha = HeadSHA(ctx, scanRoot)
	}

	type fileCandidate struct {
		path    string
		lang    string
		blobSHA string
	}

	var candidates []fileCandidate
	trackedSet := map[string]bool{}
	goPkgRep := map[string]string{}
	goModBlobSHAs := map[string]string{} // relPath -> blobSHA (git-tree mode)
	goModPaths := []string{}             // relPaths (worktree mode)
	totalTracked := 0

	if useGitTree {
		treeEntries, err := ListTreeFiles(ctx, scanRoot, branch)
		if err != nil {
			return nil, err
		}
		totalTracked = len(treeEntries)
		for _, e := range treeEntries {
			trackedSet[e.Path] = true
			if path.Base(e.Path) == "go.mod" {
				goModBlobSHAs[e.Path] = e.BlobSHA
			}
			if strings.HasSuffix(e.Path, ".go") && !strings.HasSuffix(e.Path, "_test.go") {
				dir := path.Dir(e.Path)
				if dir == "." {
					dir = ""
				}
				if _, exists := goPkgRep[dir]; !exists {
					goPkgRep[dir] = e.Path
				}
			}
			if isSecretOrSkipped(e.Path) {
				continue
			}
			lang := detectLanguage(e.Path)
			if lang == "" {
				continue
			}
			candidates = append(candidates, fileCandidate{path: e.Path, lang: lang, blobSHA: e.BlobSHA})
		}
	} else {
		tracked, err := ListTrackedFiles(ctx, scanRoot)
		if err != nil {
			return nil, fmt.Errorf("git ls-files failed: %w", err)
		}
		totalTracked = len(tracked)
		for _, f := range tracked {
			trackedSet[f] = true
			if path.Base(f) == "go.mod" {
				goModPaths = append(goModPaths, f)
			}
			if strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") {
				dir := path.Dir(f)
				if dir == "." {
					dir = ""
				}
				if _, exists := goPkgRep[dir]; !exists {
					goPkgRep[dir] = f
				}
			}
			if isSecretOrSkipped(f) {
				continue
			}
			lang := detectLanguage(f)
			if lang == "" {
				continue
			}
			candidates = append(candidates, fileCandidate{path: f, lang: lang})
		}
	}

	// Resolve go.mod files
	goModContents := map[string][]byte{}
	if useGitTree {
		shas := make([]string, 0, len(goModBlobSHAs))
		for _, bsha := range goModBlobSHAs {
			shas = append(shas, bsha)
		}
		if blobs, berr := ReadGitBlobs(ctx, scanRoot, shas, 128*1024); berr == nil {
			for rel, bsha := range goModBlobSHAs {
				if data, ok := blobs[bsha]; ok {
					goModContents[rel] = data
				}
			}
		}
	} else {
		for _, rel := range goModPaths {
			if b, rerr := os.ReadFile(filepath.Join(scanRoot, filepath.FromSlash(rel))); rerr == nil {
				goModContents[rel] = b
			}
		}
	}
	goMods := discoverGoModulesFromData(goModContents)

	// Step 1 (brief lock): read branch manifest & already-parsed blob SHAs.
	type existingEntry struct {
		sha256  string
		blobSHA string
	}
	existing := map[string]existingEntry{}
	parsedBlobs := map[string]bool{}
	reusableBlobs := map[string][]byte{}

	s.mu.Lock()
	if rows, qerr := s.db.QueryContext(ctx,
		`SELECT path, sha256, blob_sha FROM files WHERE project_id = ? AND branch = ?`, projectID, branch); qerr == nil {
		for rows.Next() {
			var p, h, b string
			if rows.Scan(&p, &h, &b) == nil {
				existing[p] = existingEntry{sha256: h, blobSHA: b}
			}
		}
		rows.Close()
	}
	if rows, qerr := s.db.QueryContext(ctx, `SELECT blob_sha, parsed FROM blobs`); qerr == nil {
		for rows.Next() {
			var bsha string
			var parsed int
			if rows.Scan(&bsha, &parsed) == nil {
				parsedBlobs[bsha] = parsed != 0
			}
		}
		rows.Close()
	}
	// Preload contents ONLY for reusable git-tree blobs that are new to this branch (needed for branch-specific edges)
	neededReuseSHAs := map[string]bool{}
	if useGitTree {
		for _, c := range candidates {
			if ex, ok := existing[c.path]; ok && ex.blobSHA != "" && ex.blobSHA == c.blobSHA && parsedBlobs[c.blobSHA] {
				continue
			}
			if c.blobSHA != "" {
				if _, known := parsedBlobs[c.blobSHA]; known {
					neededReuseSHAs[c.blobSHA] = true
				}
			}
		}
		if len(neededReuseSHAs) > 0 {
			if rows, qerr := s.db.QueryContext(ctx, `SELECT blob_sha, content FROM blobs`); qerr == nil {
				for rows.Next() {
					var bsha, content string
					if rows.Scan(&bsha, &content) == nil && neededReuseSHAs[bsha] {
						reusableBlobs[bsha] = []byte(content)
					}
				}
				rows.Close()
			}
		}
	}
	s.mu.Unlock()

	// Step 2 (UNLOCKED): read missing blobs from git/worktree and parse AST/regex outside Store.mu!
	var missingBlobSHAs []string
	if useGitTree {
		seenMissing := map[string]bool{}
		for _, c := range candidates {
			if ex, ok := existing[c.path]; ok && ex.blobSHA != "" && ex.blobSHA == c.blobSHA && parsedBlobs[c.blobSHA] {
				continue
			}
			if c.blobSHA != "" && reusableBlobs[c.blobSHA] == nil && !seenMissing[c.blobSHA] {
				seenMissing[c.blobSHA] = true
				missingBlobSHAs = append(missingBlobSHAs, c.blobSHA)
			}
		}
	}

	var fetchedBlobs map[string][]byte
	if useGitTree && len(missingBlobSHAs) > 0 {
		fetchedBlobs, err = ReadGitBlobs(ctx, scanRoot, missingBlobSHAs, maxFileBytes)
		if err != nil {
			return nil, fmt.Errorf("git cat-file failed: %w", err)
		}
	}

	type preparedBlob struct {
		blobSHA string
		content string
		syms    []rawSymbol
		refs    []rawRef
	}
	type preparedFile struct {
		rel       string
		lang      string
		hash      string
		blobSHA   string
		sizeBytes int64
		lineCount int
		edges     []rawEdge
		existed   bool
	}

	newBlobs := map[string]preparedBlob{}
	preparedFiles := make([]preparedFile, 0, len(candidates))

	report := &IndexReport{
		ProjectID:    projectID,
		Branch:       branch,
		SourceMode:   sourceMode,
		SHA:          sha,
		TotalTracked: totalTracked,
		Skipped:      totalTracked - len(candidates),
	}
	seen := map[string]bool{}

	for _, cand := range candidates {
		rel := cand.path
		lang := cand.lang
		seen[rel] = true

		// Fast path for unchanged git-tree files whose blob is already parsed
		if useGitTree {
			if ex, ok := existing[rel]; ok && ex.blobSHA != "" && ex.blobSHA == cand.blobSHA && parsedBlobs[cand.blobSHA] {
				report.Unchanged++
				continue
			}
		}

		var data []byte
		var blobSHA = cand.blobSHA
		if useGitTree {
			if b, ok := reusableBlobs[blobSHA]; ok {
				data = b
				report.ReusedBlobs++
			} else if b, ok := fetchedBlobs[blobSHA]; ok {
				data = b
			} else {
				delete(seen, rel)
				report.Skipped++
				continue
			}
		} else {
			abs, perr := safePathWithinRoot(scanRoot, rel)
			if perr != nil {
				delete(seen, rel)
				report.Skipped++
				continue
			}
			st, serr := os.Stat(abs)
			if serr != nil || !st.Mode().IsRegular() || st.Size() > maxFileBytes {
				delete(seen, rel)
				report.Skipped++
				continue
			}
			var rerr error
			data, rerr = os.ReadFile(abs)
			if rerr != nil {
				delete(seen, rel)
				report.Skipped++
				continue
			}
			bh := sha1.New()
			fmt.Fprintf(bh, "blob %d\x00", len(data))
			bh.Write(data)
			blobSHA = hex.EncodeToString(bh.Sum(nil))
		}

		if bytes.IndexByte(data, 0) != -1 {
			delete(seen, rel)
			report.Skipped++
			continue
		}

		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		if ex, ok := existing[rel]; ok && ex.sha256 == hash && parsedBlobs[blobSHA] {
			report.Unchanged++
			continue
		}

		content := string(data)
		lineCount := strings.Count(content, "\n") + 1
		alreadyParsed := parsedBlobs[blobSHA]
		if _, pending := newBlobs[blobSHA]; pending {
			alreadyParsed = true
		}

		var syms []rawSymbol
		var edges []rawEdge
		var refs []rawRef
		switch lang {
		case "go":
			syms, edges, refs = extractGoAST(rel, content, goMods, goPkgRep)
		case "typescript", "javascript":
			syms, edges, refs = extractTS(rel, content, trackedSet)
		case "python":
			syms, edges, refs = extractPython(rel, content, trackedSet)
		case "markdown":
			if !alreadyParsed {
				syms = extractMarkdown(content)
			}
		}

		if !alreadyParsed {
			newBlobs[blobSHA] = preparedBlob{
				blobSHA: blobSHA,
				content: content,
				syms:    syms,
				refs:    refs,
			}
		}
		_, wasExisting := existing[rel]
		preparedFiles = append(preparedFiles, preparedFile{
			rel:       rel,
			lang:      lang,
			hash:      hash,
			blobSHA:   blobSHA,
			sizeBytes: int64(len(data)),
			lineCount: lineCount,
			edges:     edges,
			existed:   wasExisting,
		})
		report.Indexed++
	}

	// Step 3 (brief lock): commit prepared blobs, files, and edges in one transaction.
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

	upsertBlobStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO blobs (blob_sha, content, parsed) VALUES (?, ?, 1)
		 ON CONFLICT(blob_sha) DO UPDATE SET parsed = 1`)
	if err != nil {
		return nil, err
	}
	defer upsertBlobStmt.Close()

	insertSymStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO blob_symbols (blob_sha, name, kind, parent_name, signature, start_line, end_line, exported)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer insertSymStmt.Close()

	insertRefStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO blob_refs (blob_sha, enclosing_symbol, target_name, qualifier, kind, line)
		 VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer insertRefStmt.Close()

	upsertFileStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO files (project_id, branch, path, language, sha256, blob_sha, size_bytes, line_count, indexed_sha, content)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '')
		 ON CONFLICT(project_id, branch, path) DO UPDATE SET
		   language = excluded.language, sha256 = excluded.sha256, blob_sha = excluded.blob_sha,
		   size_bytes = excluded.size_bytes, line_count = excluded.line_count,
		   indexed_sha = excluded.indexed_sha, content = ''`)
	if err != nil {
		return nil, err
	}
	defer upsertFileStmt.Close()

	insertEdgeStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO code_edges (project_id, branch, source_path, target_path, source_symbol, target_symbol, kind)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer insertEdgeStmt.Close()

	for _, pb := range newBlobs {
		if _, err := upsertBlobStmt.ExecContext(ctx, pb.blobSHA, pb.content); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM blob_symbols WHERE blob_sha = ?`, pb.blobSHA); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM blob_refs WHERE blob_sha = ?`, pb.blobSHA); err != nil {
			return nil, err
		}
		for _, sym := range pb.syms {
			if _, err := insertSymStmt.ExecContext(ctx, pb.blobSHA, sym.Name, sym.Kind, sym.ParentName, sym.Signature, sym.StartLine, sym.EndLine, sym.Exported); err != nil {
				return nil, err
			}
		}
		for _, rf := range pb.refs {
			if _, err := insertRefStmt.ExecContext(ctx, pb.blobSHA, rf.Enclosing, rf.TargetName, rf.Qualifier, rf.Kind, rf.Line); err != nil {
				return nil, err
			}
		}
	}

	for _, pf := range preparedFiles {
		if _, err := upsertFileStmt.ExecContext(ctx, projectID, branch, pf.rel, pf.lang, pf.hash, pf.blobSHA, pf.sizeBytes, pf.lineCount, sha); err != nil {
			return nil, err
		}
		if pf.existed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM code_edges WHERE project_id = ? AND branch = ? AND source_path = ?`, projectID, branch, pf.rel); err != nil {
				return nil, err
			}
		}
		for _, ed := range pf.edges {
			if _, err := insertEdgeStmt.ExecContext(ctx, projectID, branch, pf.rel, ed.TargetPath, ed.SourceSymbol, ed.TargetSymbol, ed.Kind); err != nil {
				return nil, err
			}
		}
	}

	for oldPath := range existing {
		if !seen[oldPath] {
			_, _ = tx.ExecContext(ctx, `DELETE FROM files WHERE project_id = ? AND branch = ? AND path = ?`, projectID, branch, oldPath)
			_, _ = tx.ExecContext(ctx, `DELETE FROM code_edges WHERE project_id = ? AND branch = ? AND source_path = ?`, projectID, branch, oldPath)
			report.Removed++
		}
	}

	// Clean up legacy branch='' rows once a real named branch is indexed for this project
	if branch != "" {
		var hasLegacy int
		_ = tx.QueryRowContext(ctx, `SELECT 1 FROM files WHERE project_id = ? AND branch = '' LIMIT 1`, projectID).Scan(&hasLegacy)
		if hasLegacy == 1 {
			_, _ = tx.ExecContext(ctx, `DELETE FROM files WHERE project_id = ? AND branch = ''`, projectID)
			_, _ = tx.ExecContext(ctx, `DELETE FROM code_edges WHERE project_id = ? AND branch = ''`, projectID)
		}
	}

	// Lightweight GC: prune orphaned blobs no longer referenced by any branch
	if report.Removed > 0 || report.Indexed > 0 {
		_, _ = tx.ExecContext(ctx, `DELETE FROM blob_symbols WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`)
		_, _ = tx.ExecContext(ctx, `DELETE FROM blob_refs WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`)
		_, _ = tx.ExecContext(ctx, `DELETE FROM blobs WHERE blob_sha NOT IN (SELECT DISTINCT blob_sha FROM files WHERE blob_sha <> '')`)
	}

	var fileCnt, symCnt int
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE project_id = ? AND branch = ?`, projectID, branch).Scan(&fileCnt)
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM symbols WHERE project_id = ? AND branch = ?`, projectID, branch).Scan(&symCnt)

	now := nowISO()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO branch_index (project_id, branch, head_sha, indexed_at, file_count, symbol_count)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, branch) DO UPDATE SET
		   head_sha = excluded.head_sha, indexed_at = excluded.indexed_at,
		   file_count = excluded.file_count, symbol_count = excluded.symbol_count`,
		projectID, branch, sha, now, fileCnt, symCnt); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE repos SET
		   default_branch = CASE WHEN default_branch = '' THEN ? ELSE default_branch END,
		   last_indexed_sha = ?, last_indexed_at = ?, updated_at = ?
		 WHERE project_id = ?`,
		branch, sha, now, now, projectID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	tx = nil
	report.DurationMs = time.Since(started).Milliseconds()
	return report, nil
}

// --- Go AST extractor (stdlib go/parser + go/ast) ---

func extractGoAST(relPath, content string, mods []goModuleInfo, pkgRep map[string]string) ([]rawSymbol, []rawEdge, []rawRef) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relPath, content, 0)
	if err != nil {
		return nil, nil, nil
	}
	var syms []rawSymbol
	var edges []rawEdge
	var refs []rawRef

	for _, imp := range file.Imports {
		impPath := strings.Trim(imp.Path.Value, `"`)
		for _, m := range mods {
			if impPath == m.modulePath || strings.HasPrefix(impPath, m.modulePath+"/") {
				sub := strings.TrimPrefix(strings.TrimPrefix(impPath, m.modulePath), "/")
				targetDir := m.dir
				if sub != "" {
					if targetDir != "" {
						targetDir += "/" + sub
					} else {
						targetDir = sub
					}
				}
				if rep, ok := pkgRep[targetDir]; ok && rep != relPath {
					edges = append(edges, rawEdge{TargetPath: rep, Kind: "imports"})
				}
				break
			}
		}
	}

	lineOf := func(p token.Pos) int { return fset.Position(p).Line }
	isExp := func(name string) int {
		if ast.IsExported(name) {
			return 1
		}
		return 0
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				name := ts.Name.Name
				start, end := lineOf(ts.Pos()), lineOf(ts.End())
				switch tt := ts.Type.(type) {
				case *ast.StructType:
					syms = append(syms, rawSymbol{
						Name: name, Kind: "struct", Signature: "type " + name + " struct",
						StartLine: start, EndLine: end, Exported: isExp(name),
					})
					if tt.Fields != nil {
						for _, fld := range tt.Fields.List {
							tStr := exprString(fld.Type)
							if len(fld.Names) == 0 {
								edges = append(edges, rawEdge{
									TargetPath: relPath, SourceSymbol: name,
									TargetSymbol: strings.TrimPrefix(tStr, "*"), Kind: "extends",
								})
								continue
							}
							for _, fn := range fld.Names {
								syms = append(syms, rawSymbol{
									Name: fn.Name, Kind: "field", ParentName: name,
									Signature: fn.Name + " " + tStr,
									StartLine: lineOf(fn.Pos()), EndLine: lineOf(fn.Pos()),
									Exported: isExp(fn.Name),
								})
							}
						}
					}
				case *ast.InterfaceType:
					syms = append(syms, rawSymbol{
						Name: name, Kind: "interface", Signature: "type " + name + " interface",
						StartLine: start, EndLine: end, Exported: isExp(name),
					})
					if tt.Methods != nil {
						for _, m := range tt.Methods.List {
							for _, mn := range m.Names {
								syms = append(syms, rawSymbol{
									Name: mn.Name, Kind: "method", ParentName: name,
									Signature: mn.Name + "()",
									StartLine: lineOf(mn.Pos()), EndLine: lineOf(mn.Pos()),
									Exported: isExp(mn.Name),
								})
							}
						}
					}
				default:
					syms = append(syms, rawSymbol{
						Name: name, Kind: "type", Signature: "type " + name + " " + exprString(ts.Type),
						StartLine: start, EndLine: end, Exported: isExp(name),
					})
				}
			}
		case *ast.FuncDecl:
			name := d.Name.Name
			start, end := lineOf(d.Pos()), lineOf(d.End())
			enclosing := name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recv := strings.TrimPrefix(exprString(d.Recv.List[0].Type), "*")
				if idx := strings.IndexByte(recv, '['); idx != -1 {
					recv = recv[:idx]
				}
				enclosing = recv + "." + name
				syms = append(syms, rawSymbol{
					Name: name, Kind: "method", ParentName: recv,
					Signature: fmt.Sprintf("func (%s) %s(...)", recv, name),
					StartLine: start, EndLine: end, Exported: isExp(name),
				})
			} else {
				syms = append(syms, rawSymbol{
					Name: name, Kind: "function", Signature: fmt.Sprintf("func %s(...)", name),
					StartLine: start, EndLine: end, Exported: isExp(name),
				})
			}
			// Walk function body to extract call & type references
			if d.Body != nil {
				seenRef := map[string]bool{}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						ln := lineOf(x.Pos())
						switch fn := x.Fun.(type) {
						case *ast.Ident:
							if !goBuiltins[fn.Name] && len(fn.Name) >= 2 {
								k := fmt.Sprintf("call|%s|%d", fn.Name, ln)
								if !seenRef[k] {
									seenRef[k] = true
									refs = append(refs, rawRef{
										Enclosing: enclosing, TargetName: fn.Name,
										Kind: "call", Line: ln,
									})
								}
							}
						case *ast.SelectorExpr:
							sel := fn.Sel.Name
							if !goBuiltins[sel] && len(sel) >= 2 {
								qual := trunc(exprString(fn.X), 40)
								k := fmt.Sprintf("call|%s.%s|%d", qual, sel, ln)
								if !seenRef[k] {
									seenRef[k] = true
									refs = append(refs, rawRef{
										Enclosing: enclosing, TargetName: sel, Qualifier: qual,
										Kind: "call", Line: ln,
									})
								}
							}
						}
					case *ast.CompositeLit:
						ln := lineOf(x.Pos())
						switch tp := x.Type.(type) {
						case *ast.Ident:
							if !goBuiltins[tp.Name] && len(tp.Name) >= 2 {
								k := fmt.Sprintf("type|%s|%d", tp.Name, ln)
								if !seenRef[k] {
									seenRef[k] = true
									refs = append(refs, rawRef{
										Enclosing: enclosing, TargetName: tp.Name,
										Kind: "type_ref", Line: ln,
									})
								}
							}
						case *ast.SelectorExpr:
							k := fmt.Sprintf("type|%s|%d", tp.Sel.Name, ln)
							if !seenRef[k] {
								seenRef[k] = true
								refs = append(refs, rawRef{
									Enclosing: enclosing, TargetName: tp.Sel.Name,
									Qualifier: trunc(exprString(tp.X), 40),
									Kind:      "type_ref", Line: ln,
								})
							}
						}
					}
					return true
				})
			}
		}
	}
	return syms, edges, refs
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.StarExpr:
		return "*" + exprString(x.X)
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	case *ast.ArrayType:
		return "[]" + exprString(x.Elt)
	case *ast.MapType:
		return "map[" + exprString(x.Key) + "]" + exprString(x.Value)
	case *ast.IndexExpr:
		return exprString(x.X) + "[" + exprString(x.Index) + "]"
	default:
		return "any"
	}
}

// --- TypeScript / JavaScript extractor ---

func resolveTSImport(fromPath, spec string, tracked map[string]bool) string {
	var bases []string
	stripExt := func(s string) string {
		for _, ext := range []string{".js", ".mjs", ".cjs"} {
			if strings.HasSuffix(s, ext) {
				return strings.TrimSuffix(s, ext)
			}
		}
		return s
	}
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") {
		joined := path.Clean(path.Join(path.Dir(fromPath), stripExt(spec)))
		bases = append(bases, joined)
	} else if strings.HasPrefix(spec, "@/") {
		sub := stripExt(strings.TrimPrefix(spec, "@/"))
		top := strings.Split(fromPath, "/")[0]
		bases = append(bases, top+"/src/"+sub, "src/"+sub)
	} else {
		return ""
	}
	suffixes := []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", "/index.ts", "/index.tsx", "/index.js"}
	for _, b := range bases {
		for _, suf := range suffixes {
			if tracked[b+suf] {
				return b + suf
			}
		}
	}
	return ""
}

func extractTS(relPath, content string, tracked map[string]bool) ([]rawSymbol, []rawEdge, []rawRef) {
	var syms []rawSymbol
	var edges []rawEdge
	var refs []rawRef

	for _, m := range tsImportRe.FindAllStringSubmatch(content, -1) {
		clause, spec := strings.TrimSpace(m[1]), m[2]
		target := resolveTSImport(relPath, spec, tracked)
		if target != "" && target != relPath {
			edges = append(edges, rawEdge{TargetPath: target, Kind: "imports"})
			if nm := tsNamedImpRe.FindStringSubmatch(clause); nm != nil {
				for _, part := range strings.Split(nm[1], ",") {
					part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "type "))
					if part == "" {
						continue
					}
					orig := strings.TrimSpace(strings.Split(part, " as ")[0])
					if orig != "" {
						refs = append(refs, rawRef{
							Enclosing: "", TargetName: orig, Qualifier: target, Kind: "import_sym", Line: 1,
						})
					}
				}
			}
		}
	}

	lines := strings.Split(content, "\n")
	currentClass := ""
	currentFn := ""
	braceDepth := 0
	classStartDepth := -1
	classSymIdx := -1
	fnStartDepth := -1
	fnSymIdx := -1

	for i, raw := range lines {
		ln := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") {
			continue
		}
		opens := strings.Count(trimmed, "{")
		closes := strings.Count(trimmed, "}")
		isDeclLine := false

		if m := tsClassRe.FindStringSubmatch(trimmed); m != nil {
			isDeclLine = true
			exp := 0
			if strings.TrimSpace(m[1]) != "" {
				exp = 1
			}
			name := m[4]
			syms = append(syms, rawSymbol{Name: name, Kind: "class", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
			if m[5] != "" {
				edges = append(edges, rawEdge{TargetPath: relPath, SourceSymbol: name, TargetSymbol: strings.TrimSpace(m[5]), Kind: "extends"})
			}
			if m[6] != "" {
				for _, iface := range strings.Split(m[6], ",") {
					iface = strings.TrimSpace(iface)
					if iface != "" {
						edges = append(edges, rawEdge{TargetPath: relPath, SourceSymbol: name, TargetSymbol: iface, Kind: "implements"})
					}
				}
			}
			currentClass = name
			classStartDepth = braceDepth
			classSymIdx = len(syms) - 1
		} else if m := tsIfaceRe.FindStringSubmatch(trimmed); m != nil {
			isDeclLine = true
			exp := 0
			if strings.TrimSpace(m[1]) != "" {
				exp = 1
			}
			name := m[2]
			syms = append(syms, rawSymbol{Name: name, Kind: "interface", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
			if m[3] != "" {
				for _, base := range strings.Split(m[3], ",") {
					base = strings.TrimSpace(base)
					if base != "" {
						edges = append(edges, rawEdge{TargetPath: relPath, SourceSymbol: name, TargetSymbol: base, Kind: "extends"})
					}
				}
			}
		} else if m := tsTypeRe.FindStringSubmatch(trimmed); m != nil {
			isDeclLine = true
			exp := 0
			if strings.TrimSpace(m[1]) != "" {
				exp = 1
			}
			syms = append(syms, rawSymbol{Name: m[2], Kind: "type", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
		} else if m := tsFuncRe.FindStringSubmatch(trimmed); m != nil {
			isDeclLine = true
			exp := 0
			if strings.TrimSpace(m[1]) != "" {
				exp = 1
			}
			syms = append(syms, rawSymbol{Name: m[4], Kind: "function", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
			currentFn = m[4]
			fnStartDepth = braceDepth
			fnSymIdx = len(syms) - 1
		} else if m := tsExportVarRe.FindStringSubmatch(trimmed); m != nil {
			isDeclLine = true
			kind := "const"
			if strings.Contains(trimmed, "=>") {
				kind = "function"
				currentFn = m[1]
				fnStartDepth = braceDepth
			} else if opens > closes {
				currentClass = m[1]
				classStartDepth = braceDepth
			}
			syms = append(syms, rawSymbol{Name: m[1], Kind: kind, Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: 1})
			if kind == "function" {
				fnSymIdx = len(syms) - 1
			} else if opens > closes {
				classSymIdx = len(syms) - 1
			}
		} else if braceDepth == 0 && tsLocalFnRe.MatchString(trimmed) {
			if m := tsLocalFnRe.FindStringSubmatch(trimmed); m != nil && !tsNoiseCalls[m[1]] {
				isDeclLine = true
				syms = append(syms, rawSymbol{Name: m[1], Kind: "function", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: 0})
				currentFn = m[1]
				fnStartDepth = braceDepth
				fnSymIdx = len(syms) - 1
			}
		} else if currentClass != "" && braceDepth == classStartDepth+1 {
			if m := tsMethodRe.FindStringSubmatch(trimmed); m != nil && !tsNoiseCalls[m[1]] {
				isDeclLine = true
				syms = append(syms, rawSymbol{Name: m[1], Kind: "method", ParentName: currentClass, Signature: trunc(trimmed, 140), StartLine: ln, EndLine: ln, Exported: 1})
				currentFn = currentClass + "." + m[1]
				fnStartDepth = braceDepth
				fnSymIdx = len(syms) - 1
			} else if m := tsObjMethodRe.FindStringSubmatch(trimmed); m != nil && !tsNoiseCalls[m[1]] {
				isDeclLine = true
				syms = append(syms, rawSymbol{Name: m[1], Kind: "method", ParentName: currentClass, Signature: trunc(trimmed, 140), StartLine: ln, EndLine: ln, Exported: 1})
				currentFn = currentClass + "." + m[1]
				fnStartDepth = braceDepth
				fnSymIdx = len(syms) - 1
			}
		}

		// Extract call / constructor references from non-import lines
		if !isDeclLine && !strings.HasPrefix(trimmed, "import ") {
			enclosing := currentFn
			if enclosing == "" {
				enclosing = currentClass
			}
			for _, cm := range tsCallRe.FindAllStringSubmatch(trimmed, -1) {
				if cm[1] != "" && !tsNoiseCalls[cm[1]] {
					refs = append(refs, rawRef{Enclosing: enclosing, TargetName: cm[1], Kind: "type_ref", Line: ln})
				} else if cm[3] != "" && len(cm[3]) >= 2 && !tsNoiseCalls[cm[3]] {
					refs = append(refs, rawRef{Enclosing: enclosing, TargetName: cm[3], Qualifier: cm[2], Kind: "call", Line: ln})
				}
			}
		}

		braceDepth += opens - closes
		if braceDepth < 0 {
			braceDepth = 0
		}
		if currentFn != "" && braceDepth <= fnStartDepth {
			if fnSymIdx >= 0 && fnSymIdx < len(syms) {
				syms[fnSymIdx].EndLine = ln
			}
			currentFn = ""
			fnStartDepth = -1
			fnSymIdx = -1
		}
		if currentClass != "" && braceDepth <= classStartDepth {
			if classSymIdx >= 0 && classSymIdx < len(syms) {
				syms[classSymIdx].EndLine = ln
			}
			currentClass = ""
			classStartDepth = -1
			classSymIdx = -1
		}
	}
	if fnSymIdx >= 0 && fnSymIdx < len(syms) {
		syms[fnSymIdx].EndLine = len(lines)
	}
	if classSymIdx >= 0 && classSymIdx < len(syms) {
		syms[classSymIdx].EndLine = len(lines)
	}
	return syms, edges, refs
}

// --- Python extractor ---

func extractPython(relPath, content string, tracked map[string]bool) ([]rawSymbol, []rawEdge, []rawRef) {
	var syms []rawSymbol
	var edges []rawEdge
	var refs []rawRef
	lines := strings.Split(content, "\n")
	topDir := strings.Split(relPath, "/")[0]
	curClass := ""
	curIndent := -1
	classSymIdx := -1
	curFn := ""
	fnIndent := -1
	fnSymIdx := -1
	lastCodeLine := 1

	for i, raw := range lines {
		ln := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if curFn != "" && indent <= fnIndent {
			if fnSymIdx >= 0 && fnSymIdx < len(syms) {
				syms[fnSymIdx].EndLine = lastCodeLine
			}
			curFn = ""
			fnIndent = -1
			fnSymIdx = -1
		}
		if curClass != "" && indent <= curIndent {
			if classSymIdx >= 0 && classSymIdx < len(syms) {
				syms[classSymIdx].EndLine = lastCodeLine
			}
			curClass = ""
			curIndent = -1
			classSymIdx = -1
		}
		lastCodeLine = ln
		if m := pyFromImpRe.FindStringSubmatch(trimmed); m != nil {
			mod := strings.ReplaceAll(strings.TrimLeft(m[1], "."), ".", "/")
			cands := []string{
				path.Clean(path.Join(path.Dir(relPath), mod+".py")),
				path.Clean(topDir + "/" + mod + ".py"),
				path.Clean(topDir + "/src/" + mod + ".py"),
				path.Clean(mod + ".py"),
			}
			resolved := ""
			for _, c := range cands {
				if tracked[c] && c != relPath {
					edges = append(edges, rawEdge{TargetPath: c, Kind: "imports"})
					resolved = c
					break
				}
			}
			for _, part := range strings.Split(strings.Trim(m[2], "() "), ",") {
				orig := strings.TrimSpace(strings.Split(strings.TrimSpace(part), " as ")[0])
				if orig != "" && orig != "*" {
					refs = append(refs, rawRef{
						Enclosing: "", TargetName: orig, Qualifier: resolved, Kind: "import_sym", Line: ln,
					})
				}
			}
			continue
		}
		if m := pyClassRe.FindStringSubmatch(trimmed); m != nil {
			name := m[1]
			exp := 1
			if strings.HasPrefix(name, "_") {
				exp = 0
			}
			syms = append(syms, rawSymbol{Name: name, Kind: "class", Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
			if m[2] != "" {
				for _, b := range strings.Split(m[2], ",") {
					b = strings.TrimSpace(b)
					if b != "" {
						edges = append(edges, rawEdge{TargetPath: relPath, SourceSymbol: name, TargetSymbol: b, Kind: "extends"})
					}
				}
			}
			curClass = name
			curIndent = indent
			classSymIdx = len(syms) - 1
			continue
		}
		if m := pyDefRe.FindStringSubmatch(trimmed); m != nil {
			name := m[1]
			exp := 1
			if strings.HasPrefix(name, "_") {
				exp = 0
			}
			kind := "function"
			enc := name
			if curClass != "" {
				kind = "method"
				enc = curClass + "." + name
			}
			syms = append(syms, rawSymbol{Name: name, Kind: kind, ParentName: curClass, Signature: trunc(trimmed, 160), StartLine: ln, EndLine: ln, Exported: exp})
			curFn = enc
			fnIndent = indent
			fnSymIdx = len(syms) - 1
			continue
		}
		if curClass != "" && curFn == "" && indent > curIndent {
			if m := pyFieldRe.FindStringSubmatch(trimmed); m != nil && !strings.HasPrefix(trimmed, "self.") {
				syms = append(syms, rawSymbol{Name: m[1], Kind: "field", ParentName: curClass, Signature: trunc(trimmed, 140), StartLine: ln, EndLine: ln, Exported: 1})
			}
		}
		// Extract call references inside functions/methods
		if curFn != "" {
			for _, cm := range pyCallRe.FindAllStringSubmatch(trimmed, -1) {
				if cm[2] != "" && len(cm[2]) >= 2 && !pyNoiseCalls[cm[2]] {
					refs = append(refs, rawRef{Enclosing: curFn, TargetName: cm[2], Qualifier: cm[1], Kind: "call", Line: ln})
				}
			}
		}
	}
	if fnSymIdx >= 0 && fnSymIdx < len(syms) {
		syms[fnSymIdx].EndLine = lastCodeLine
	}
	if classSymIdx >= 0 && classSymIdx < len(syms) {
		syms[classSymIdx].EndLine = lastCodeLine
	}
	return syms, edges, refs
}

// --- Markdown extractor ---

func extractMarkdown(content string) []rawSymbol {
	var syms []rawSymbol
	for i, line := range strings.Split(content, "\n") {
		if m := mdHeadingRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			syms = append(syms, rawSymbol{
				Name: trunc(strings.TrimSpace(m[2]), 120), Kind: "section",
				Signature: trunc(m[1]+" "+strings.TrimSpace(m[2]), 160),
				StartLine: i + 1, EndLine: i + 1, Exported: 1,
			})
		}
	}
	return syms
}

func trunc(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
