package gitcli

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

var _ core.FileStatePort = (*Adapter)(nil)

func digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func (a *Adapter) stateCommand(ctx context.Context, w core.WorktreeRecord, kind string, args ...string) (core.GitCommandResult, error) {
	prefix := []string{"--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + w.GitDir.Absolute, "--work-tree=" + w.Path.Absolute, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.quotePath=false"}
	r, err := a.command(ctx, w.Path.Absolute, kind, append(prefix, args...)...)
	if err != nil {
		return r, err
	}
	if len(r.Stderr) != 0 {
		return r, baError(core.GitExecution, kind, "file-state query reported diagnostics")
	}
	return r, nil
}

// InspectFiles reads actual bytes twice, independent of the index stat cache.
// It does not refresh the index, run filters, follow links, or grant permission.
func (a *Adapter) InspectFiles(parent context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.FileState, error) {
	ctx, cancel := context.WithTimeout(parent, DefaultDiscoverTimeout)
	defer cancel()
	fail := func(err error) (core.FileState, error) { return core.FileState{}, err }
	if err := localfs.CheckAncestors(w.Path.Absolute); err != nil {
		return fail(scanPathError(err))
	}
	firstHead, err := a.ResolveCommit(ctx, repo, w, core.RefInput{Kind: core.WorktreeHead, Value: "HEAD"})
	if err != nil {
		return fail(err)
	}
	if firstHead.Commit != w.Head.Commit || firstHead.CanonicalRef != w.Head.BranchRef {
		return fail(baError(core.StateChanged, "files", "source endpoint changed"))
	}
	r, err := a.stateCommand(ctx, w, "index_path", "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return fail(err)
	}
	index, err := singleValue(r.Stdout)
	if err != nil {
		return fail(err)
	}
	if !filepath.IsAbs(index) {
		return fail(parseError("index_path"))
	}
	first, err := a.fileObservation(ctx, repo, w, index)
	if err != nil {
		return fail(err)
	}
	last, err := a.fileObservation(ctx, repo, w, index)
	if err != nil {
		return fail(err)
	}
	if !reflect.DeepEqual(first, last) {
		return fail(baError(core.StateChanged, "files", "file, index, configuration or dependency evidence changed"))
	}
	finalHead, err := a.ResolveCommit(ctx, repo, w, core.RefInput{Kind: core.WorktreeHead, Value: "HEAD"})
	if err != nil {
		return fail(err)
	}
	if firstHead != finalHead {
		return fail(baError(core.StateChanged, "files", "source endpoint changed"))
	}
	if err := ctx.Err(); err != nil {
		return fail(contextError(err))
	}
	return first, nil
}

func scanPathError(err error) error {
	if localfs.AccessDenied(err) {
		return &core.GitError{Kind: core.PermissionDenied, Stage: "files", Message: "file is inaccessible or locked", Cause: err}
	}
	if errors.Is(err, localfs.ErrUnsupported) {
		return baError(core.UnsupportedCapability, "files", "links and reparse paths are not supported for file-state validation")
	}
	return metadataError(err)
}

func (a *Adapter) fileObservation(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, indexPath string) (core.FileState, error) {
	fail := func(err error) (core.FileState, error) { return core.FileState{}, err }
	f := core.FileState{Head: w.Head.Commit, RootIdentity: directoryIdentity(w.Path.Absolute), ParentIdentity: directoryIdentity(filepath.Dir(w.Path.Absolute))}
	if f.RootIdentity != w.DirectoryIdentity || f.RootIdentity.State != "AVAILABLE" || f.ParentIdentity.State != "AVAILABLE" {
		return fail(baError(core.StateChanged, "files", "required directory identity is unavailable or changed"))
	}
	objects, err := a.InspectCheckoutObjects(ctx, repo, w.Head.Commit)
	if err != nil {
		return fail(err)
	}
	f.Checkout = objects
	for _, value := range objects.Transformations {
		f.Unsupported = append(f.Unsupported, value)
	}
	for _, path := range []string{w.Path.Absolute, filepath.Join(w.Path.Absolute, ".git")} {
		named, err := localfs.NamedStreams(path)
		if err != nil {
			return fail(baError(core.UnsupportedCapability, "file_streams", "native stream enumeration failed"))
		}
		if named {
			f.Unsupported = append(f.Unsupported, "ALTERNATE_DATA_STREAM:"+filepath.Base(path))
		}
	}
	indexBefore, err := a.metadataDigest(indexPath)
	if err != nil {
		return fail(err)
	}
	f.IndexDigest = indexBefore
	cfg, err := a.stateCommand(ctx, w, "scan_config", "config", "--null", "--list", "--includes")
	if err != nil {
		return fail(err)
	}
	config, err := parseScanConfig(cfg.Stdout)
	if err != nil {
		return fail(err)
	}
	f.ConfigDigest = digest(cfg.Stdout)
	for key, value := range config {
		lower := strings.ToLower(key)
		switch {
		case strings.HasPrefix(lower, "filter."):
			f.Unsupported = append(f.Unsupported, "FILTER_CONFIGURATION")
		case strings.HasPrefix(lower, "submodule."):
			f.Submodules = append(f.Submodules, "CONFIGURATION")
		case (lower == "core.sparsecheckout" || lower == "index.sparse") && value != "false" && value != "0":
			f.HiddenIndex = append(f.HiddenIndex, "SPARSE_CONFIGURATION")
		}
	}
	r, err := a.stateCommand(ctx, w, "index_entries", "ls-files", "--stage", "-z")
	if err != nil {
		return fail(err)
	}
	entries, stages, err := parseIndexEntries(r.Stdout, repo.ObjectFormat)
	if err != nil {
		return fail(err)
	}
	f.Staged = append(f.Staged, stages...)
	r, err = a.stateCommand(ctx, w, "index_flags", "ls-files", "-v", "-z")
	if err != nil {
		return fail(err)
	}
	f.HiddenIndex, err = parseIndexFlags(r.Stdout, f.HiddenIndex)
	if err != nil {
		return fail(err)
	}
	if err = validateFlagPaths(r.Stdout, entries, stages); err != nil {
		return fail(err)
	}
	head := map[string]core.TreeEntry{}
	dirs := map[string]bool{}
	for _, e := range objects.Entries {
		if e.Kind == "tree" {
			dirs[e.Path] = true
			continue
		}
		head[e.Path] = e
		if e.Mode == "160000" {
			f.Submodules = append(f.Submodules, e.Path)
		}
		if e.Mode == "120000" {
			f.Unsupported = append(f.Unsupported, "SYMLINK:"+e.Path)
		}
	}
	for path, e := range head {
		current, ok := entries[path]
		if !ok || current.Mode != e.Mode || current.OID != e.OID {
			f.Staged = append(f.Staged, path)
		}
	}
	for path, e := range entries {
		if _, ok := head[path]; !ok {
			f.Staged = append(f.Staged, path)
		}
		if e.Mode == "160000" {
			f.Submodules = append(f.Submodules, path)
		}
	}
	for _, query := range []struct {
		kind    string
		ignored bool
	}{{"untracked_files", false}, {"ignored_files", true}} {
		args := []string{"ls-files", "--others", "--exclude-standard", "-z"}
		if query.ignored {
			args = append(args, "--ignored")
		}
		r, err = a.stateCommand(ctx, w, query.kind, args...)
		if err != nil {
			return fail(err)
		}
		paths, err := parsePathList(r.Stdout)
		if err != nil {
			return fail(err)
		}
		if query.ignored {
			f.Ignored = paths
		} else {
			f.Untracked = paths
		}
	}
	files, extraDirs, unsupported, err := scanInventory(ctx, w.Path.Absolute, repo.ObjectFormat, dirs)
	if err != nil {
		return fail(err)
	}
	f.Files = files
	for _, dir := range extraDirs {
		f.Unsupported = append(f.Unsupported, "EXTRA_DIRECTORY:"+dir)
	}
	f.Unsupported = append(f.Unsupported, unsupported...)
	actual := map[string]core.FileFingerprint{}
	for _, file := range files {
		if file.Kind == "FILE" {
			actual[file.Path] = file
		}
		if file.Path == ".gitmodules" {
			f.Submodules = append(f.Submodules, ".gitmodules")
		}
	}
	for path, e := range head {
		if e.Mode == "160000" || e.Mode == "120000" {
			continue
		}
		file, ok := actual[path]
		if !ok || file.BlobID != e.OID || runtime.GOOS != "windows" && config["core.filemode"] != "false" && ((file.Mode&0111 != 0) != (e.Mode == "100755")) {
			f.ContentMismatch = append(f.ContentMismatch, path)
		}
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_LOG", "BISECT_START", "index.lock", "HEAD.lock", "locked"} {
		info, err := os.Lstat(filepath.Join(w.GitDir.Absolute, name))
		if err != nil && !os.IsNotExist(err) {
			return fail(metadataError(err))
		}
		if err == nil {
			f.ActiveOperations = append(f.ActiveOperations, name)
			if localfs.Unsupported(info) {
				f.Unsupported = append(f.Unsupported, "METADATA_LINK:"+name)
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(w.GitDir.Absolute, "info", "sparse-checkout")); err == nil {
		f.HiddenIndex = append(f.HiddenIndex, "SPARSE_FILE")
	} else if !os.IsNotExist(err) {
		return fail(metadataError(err))
	}
	deps := []string{filepath.Join(repo.CommonGitDir.Absolute, "info", "exclude"), filepath.Join(repo.CommonGitDir.Absolute, "info", "attributes")}
	for _, key := range []string{"core.excludesfile", "core.attributesfile"} {
		r, err = a.stateCommand(ctx, w, "scan_dependency", "config", "--null", "--path", "--get", key)
		if err != nil {
			if completedExit(err, r, 1) {
				continue
			}
			return fail(err)
		}
		if len(r.Stdout) == 0 || r.Stdout[len(r.Stdout)-1] != 0 || bytes.Count(r.Stdout, []byte{0}) != 1 {
			return fail(parseError("scan_dependency"))
		}
		path := string(r.Stdout[:len(r.Stdout)-1])
		if !filepath.IsAbs(path) {
			path = filepath.Join(w.Path.Absolute, path)
		}
		deps = append(deps, path)
	}
	deps = append(deps, a.defaultIgnoreDependencies()...)
	sort.Strings(deps)
	var evidence bytes.Buffer
	for _, path := range unique(deps) {
		value, err := a.metadataDigest(path)
		if err != nil {
			return fail(err)
		}
		evidenceField(&evidence, []byte(path))
		evidenceField(&evidence, []byte(value))
	}
	f.DependencyDigest = digest(evidence.Bytes())
	indexAfter, err := a.metadataDigest(indexPath)
	if err != nil {
		return fail(err)
	}
	finalCfg, err := a.stateCommand(ctx, w, "scan_config", "config", "--null", "--list", "--includes")
	if err != nil {
		return fail(err)
	}
	if indexBefore != indexAfter || !bytes.Equal(cfg.Stdout, finalCfg.Stdout) || directoryIdentity(w.Path.Absolute) != f.RootIdentity {
		return fail(baError(core.StateChanged, "files", "index, configuration or root changed during scan"))
	}
	f.Staged = unique(f.Staged)
	f.ContentMismatch = unique(f.ContentMismatch)
	f.Untracked = unique(f.Untracked)
	f.Ignored = unique(f.Ignored)
	f.HiddenIndex = unique(f.HiddenIndex)
	f.Submodules = unique(f.Submodules)
	f.ActiveOperations = unique(f.ActiveOperations)
	f.Unsupported = unique(f.Unsupported)
	f.Complete = len(f.Unsupported) == 0
	return f, nil
}

func parseScanConfig(raw []byte) (map[string]string, error) {
	result := map[string]string{}
	if len(raw) == 0 {
		return result, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, parseError("scan_config")
	}
	for _, entry := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
		key, value, ok := bytes.Cut(entry, []byte{'\n'})
		if !ok {
			key, value = entry, []byte("true")
		}
		if len(key) == 0 {
			return nil, parseError("scan_config")
		}
		result[string(key)] = string(value)
	}
	return result, nil
}

func parseIndexEntries(raw []byte, format string) (map[string]core.TreeEntry, []string, error) {
	entries := map[string]core.TreeEntry{}
	var staged []string
	if len(raw) == 0 {
		return entries, staged, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, nil, parseError("index_entries")
	}
	seen := map[string]bool{}
	for _, record := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
		meta, path, ok := bytes.Cut(record, []byte{'\t'})
		if !ok || !safeGitPath(string(path)) {
			return nil, nil, parseError("index_entries")
		}
		parts := strings.Split(string(meta), " ")
		if len(parts) != 3 || len(parts[2]) != 1 || parts[2][0] < '0' || parts[2][0] > '3' {
			return nil, nil, parseError("index_entries")
		}
		if _, err := parseOID(parts[1], format); err != nil && parts[1] != strings.Repeat("0", map[string]int{"sha1": 40, "sha256": 64}[format]) {
			return nil, nil, parseError("index_entries")
		}
		switch parts[0] {
		case "100644", "100755", "120000", "160000":
		default:
			return nil, nil, parseError("index_entries")
		}
		key := string(path) + ":" + parts[2]
		if seen[key] {
			return nil, nil, parseError("index_entries")
		}
		seen[key] = true
		if parts[2] != "0" {
			staged = append(staged, string(path))
			continue
		}
		entries[string(path)] = core.TreeEntry{Path: string(path), Mode: parts[0], OID: core.CommitID(parts[1])}
	}
	return entries, staged, nil
}

func parseIndexFlags(raw []byte, hidden []string) ([]string, error) {
	if len(raw) == 0 {
		return hidden, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, parseError("index_flags")
	}
	for _, record := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
		if len(record) < 3 || record[1] != ' ' || !safeGitPath(string(record[2:])) {
			return nil, parseError("index_flags")
		}
		tag := record[0]
		if !strings.ContainsRune("HSMRCK?hsmrck", rune(tag)) {
			return nil, parseError("index_flags")
		}
		if tag >= 'a' && tag <= 'z' || tag == 'S' {
			hidden = append(hidden, string(record[2:]))
		}
	}
	return hidden, nil
}

func parsePathList(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, parseError("file_paths")
	}
	var paths []string
	for _, path := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
		if !safeGitPath(string(path)) {
			return nil, parseError("file_paths")
		}
		paths = append(paths, string(path))
	}
	return unique(paths), nil
}

func unique(values []string) []string {
	sort.Strings(values)
	result := make([]string, 0, len(values))
	for _, v := range values {
		if len(result) == 0 || result[len(result)-1] != v {
			result = append(result, v)
		}
	}
	return result
}

func (a *Adapter) metadataDigest(path string) (string, error) {
	if err := localfs.CheckAncestors(path); err != nil {
		return "", scanPathError(err)
	}
	before, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "MISSING", nil
	}
	if err != nil {
		return "", metadataError(err)
	}
	if !before.Mode().IsRegular() || localfs.Unsupported(before) {
		return "", baError(core.UnsupportedCapability, "metadata", "metadata dependency is not a regular local file")
	}
	raw, err := readLimited(path, a.outputLimit)
	if os.IsNotExist(err) {
		return "MISSING", nil
	}
	if err != nil {
		return "", metadataError(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", metadataError(err)
	}
	if !info.Mode().IsRegular() || !os.SameFile(before, info) || before.Size() != info.Size() || !before.ModTime().Equal(info.ModTime()) {
		return "", baError(core.UnsupportedCapability, "metadata", "metadata dependency is not a regular file")
	}
	return digest(append([]byte(fmt.Sprintf("%d:%d:", info.Size(), info.ModTime().UnixNano())), raw...)), nil
}

func (a *Adapter) defaultIgnoreDependencies() []string {
	values := map[string]string{}
	for _, e := range a.env {
		key, value, _ := strings.Cut(e, "=")
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
		values[key] = value
	}
	var homes []string
	for _, key := range []string{"HOME", "USERPROFILE"} {
		if values[key] != "" {
			homes = append(homes, values[key])
		}
	}
	if len(homes) == 0 {
		if home, err := os.UserHomeDir(); err == nil {
			homes = append(homes, home)
		}
	}
	var roots []string
	if values["XDG_CONFIG_HOME"] != "" {
		roots = append(roots, filepath.Join(values["XDG_CONFIG_HOME"], "git"))
	}
	for _, home := range homes {
		roots = append(roots, filepath.Join(home, ".config", "git"))
	}
	var paths []string
	for _, root := range roots {
		for _, name := range []string{"ignore", "attributes"} {
			paths = append(paths, filepath.Join(root, name))
		}
	}
	return paths
}

func scanInventory(ctx context.Context, root, format string, knownDirs map[string]bool) ([]core.FileFingerprint, []string, []string, error) {
	var files []core.FileFingerprint
	var extra, unsupported []string
	var total int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !safeGitPath(rel) {
			return localfs.ErrUnsupported
		}
		if len(files) >= 100000 {
			return baError(core.OutputLimit, "file_inventory", "file inventory exceeds limit")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if localfs.Unsupported(info) {
			return localfs.ErrUnsupported
		}
		named, streamErr := localfs.NamedStreams(path)
		if streamErr != nil {
			return baError(core.UnsupportedCapability, "file_streams", "native stream enumeration failed")
		}
		if named {
			unsupported = append(unsupported, "ALTERNATE_DATA_STREAM:"+rel)
		}
		f := core.FileFingerprint{Path: rel, Kind: "OTHER", Size: info.Size(), ModifiedNS: info.ModTime().UnixNano(), Mode: uint32(info.Mode().Perm()), Identity: directoryIdentity(path)}
		if f.Identity.State != "AVAILABLE" {
			return localfs.ErrUnsupported
		}
		if localfs.Unsupported(info) {
			unsupported = append(unsupported, rel)
			files = append(files, f)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			f.Kind = "DIRECTORY"
			files = append(files, f)
			if !knownDirs[rel] {
				extra = append(extra, rel+"/")
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			unsupported = append(unsupported, rel)
			files = append(files, f)
			return nil
		}
		if info.Size() > 64<<20 || total+info.Size() > 256<<20 {
			return baError(core.OutputLimit, "file_inventory", "file content scan exceeds limit")
		}
		total += info.Size()
		var gh hash.Hash
		if format == "sha1" {
			gh = sha1.New()
		} else {
			gh = sha256.New()
		}
		fmt.Fprintf(gh, "blob %d\x00", info.Size())
		content := sha256.New()
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		count, readErr := io.Copy(io.MultiWriter(gh, content), &scanReader{ctx: ctx, r: file})
		after, statErr := file.Stat()
		closeErr := file.Close()
		if readErr != nil {
			return readErr
		}
		if statErr != nil {
			return statErr
		}
		if closeErr != nil {
			return closeErr
		}
		if count != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) || !os.SameFile(info, after) {
			return baError(core.StateChanged, "file_inventory", "file changed while being read")
		}
		f.Kind = "FILE"
		f.Digest = hex.EncodeToString(content.Sum(nil))
		f.BlobID = core.CommitID(hex.EncodeToString(gh.Sum(nil)))
		files = append(files, f)
		return nil
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, nil, nil, contextError(err)
		}
		var ge *core.GitError
		if errors.As(err, &ge) {
			return nil, nil, nil, err
		}
		return nil, nil, nil, scanPathError(err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, extra, unsupported, nil
}

type scanReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *scanReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > 65536 {
		p = p[:65536]
	}
	return r.r.Read(p)
}
