package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func (a *Adapter) Discover(parent context.Context, startPath string) (core.DiscoveryResult, error) {
	ctx, cancel := context.WithTimeout(parent, a.discoverTimeout)
	defer cancel()
	fail := func(err error) (core.DiscoveryResult, error) { return core.DiscoveryResult{}, err }
	entry := pathEvidence(startPath, a.directory)
	if entry.AbsoluteState != "AVAILABLE" {
		return fail(&core.GitError{Kind: core.InvalidArgument, Stage: "entry", Message: "valid directory path is required"})
	}
	info, err := os.Stat(entry.Absolute)
	if err != nil || !info.IsDir() {
		kind := core.PathUnavailable
		if errors.Is(err, os.ErrPermission) {
			kind = core.PermissionDenied
		}
		return fail(&core.GitError{Kind: kind, Stage: "entry", Message: "entry directory is unavailable", Cause: err})
	}
	if _, err = a.Capabilities(ctx); err != nil {
		return fail(err)
	}
	dir := entry.Absolute
	gitdir, err := a.absoluteQuery(ctx, dir, "absolute_git_dir", "--absolute-git-dir")
	if err != nil {
		var ge *core.GitError
		if errors.As(err, &ge) && ge.Kind == core.GitExecution {
			return fail(a.discoveryFailure(ctx, dir, err))
		}
		return fail(err)
	}
	a.feature("rev_parse", core.Supported)
	common, err := a.absoluteQuery(ctx, dir, "path_format_absolute", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return fail(err)
	}
	bare, err := a.bareQuery(ctx, dir, nil)
	if err != nil {
		return fail(err)
	}
	if bare {
		return fail(&core.GitError{Kind: core.UnsupportedBare, Stage: "discover", Message: "direct bare administrative entry is unsupported"})
	}
	top, err := a.absoluteQuery(ctx, dir, "rev_parse", "--show-toplevel")
	if err != nil {
		return fail(err)
	}
	commonBare, format, err := a.commonRepositoryFacts(ctx, dir, common, "discover_common")
	if err != nil {
		return fail(err)
	}
	// Only successful syntax proofs live in this Discover call. All mutable
	// HEAD, Ref, object and association evidence is still read on both passes.
	validatedRefs := make(map[string]bool)
	head, headBytes, err := a.headWithRefValidation(ctx, dir, gitdir, format, validatedRefs)
	if err != nil {
		return fail(err)
	}
	commonKind := "NORMAL"
	if commonBare {
		commonKind = "BARE_COMMON"
	}
	identity := core.RepositoryIdentity{EntryPath: entry, CommonGitDir: pathEvidence(common, dir),
		CommonDirIdentity: directoryIdentity(common), CommonRepositoryKind: commonKind, ObjectFormat: format, ObservedAt: time.Now().UTC()}
	current := true
	record := core.WorktreeRecord{RecordKind: "WORKTREE", Path: pathEvidence(top, dir),
		GitDir: pathEvidence(gitdir, dir), CommonGitDir: identity.CommonGitDir, Registration: "NOT_CHECKED",
		Head: head, IsCurrent: &current, DirectoryIdentity: directoryIdentity(top), MetadataState: "PARTIAL",
		GitEntry:      entryEvidence(filepath.Join(top, ".git"), a.outputLimit),
		AdminBacklink: core.GitEntry{ReadState: "NOT_CHECKED", Target: core.PathEvidence{AbsoluteState: "NOT_CHECKED", ResolveState: "NOT_CHECKED"}},
		Diagnostics:   append([]core.Diagnostic(nil), a.diagnostics...)}
	record.Diagnostics = append(record.Diagnostics, core.Diagnostic{Kind: "NOT_EVALUATED", Stage: "discovery", Message: "registration, file state and cleanup eligibility were not evaluated"})
	if record.GitEntry.ReadState == "OUTPUT_LIMIT" {
		return fail(&core.GitError{Kind: core.OutputLimit, Stage: "git_entry", Message: "Git entry metadata exceeds resource limit"})
	}
	if record.GitEntry.ReadState == "UNREADABLE" {
		record.Diagnostics = append(record.Diagnostics, core.Diagnostic{Kind: "METADATA_UNREADABLE", Stage: "git_entry", Message: "Git entry identity was not fully read"})
	}
	// Re-observe scope and HEAD to reject changes visible during the read.
	pathsEqual, err := a.recheckDiscoveryPaths(ctx, dir, gitdir, top, common)
	if err != nil {
		return fail(err)
	}
	finalState, finalHead, err := a.headWithRefValidation(ctx, dir, gitdir, format, validatedRefs)
	if err != nil {
		return fail(metadataError(err))
	}
	finalID := directoryIdentity(common)
	if !pathsEqual || !bytes.Equal(headBytes, finalHead) || finalState != head ||
		identity.CommonDirIdentity.State == "AVAILABLE" && finalID != identity.CommonDirIdentity {
		return fail(&core.GitError{Kind: core.StateChanged, Stage: "discover", Message: "repository changed during observation"})
	}
	if err = ctx.Err(); err != nil {
		return fail(contextError(err))
	}
	return core.DiscoveryResult{Repository: identity, Current: record}, nil
}

// The first pass reads each path individually. Batch the second pass only
// when three separate lines can unambiguously represent the expected paths.
func (a *Adapter) recheckDiscoveryPaths(ctx context.Context, dir, gitdir, top, common string) (bool, error) {
	expected := gitdir + "\n" + top + "\n" + common + "\n"
	if strings.Count(expected, "\n") == 3 && !strings.ContainsRune(expected, '\r') && len(expected) <= a.outputLimit {
		const stage = "discover_paths"
		r, err := a.command(ctx, dir, stage, "rev-parse", "--absolute-git-dir", "--show-toplevel", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			if completedExit(err, r, 129) {
				return false, &core.GitError{Kind: core.UnsupportedCapability, Stage: stage, Message: "combined path query is not supported", Result: &r, Cause: err}
			}
			return false, err
		}
		if bytesHaveOptionEcho(r.Stdout) {
			return false, &core.GitError{Kind: core.UnsupportedCapability, Stage: stage, Message: "combined path query was not recognized", Result: &r}
		}
		lines := strings.Split(string(r.Stdout), "\n")
		if len(lines) != 4 || lines[3] != "" {
			return false, parseError(stage)
		}
		for _, path := range lines[:3] {
			if !filepath.IsAbs(path) || !supportedPath(path) {
				return false, parseError(stage)
			}
		}
		return string(r.Stdout) == expected, nil
	}

	// Each original command preserves embedded line breaks and keeps its own
	// output bound when the single batch would exceed that bound.
	finalGitdir, err := a.absoluteQuery(ctx, dir, "absolute_git_dir", "--absolute-git-dir")
	if err != nil {
		return false, err
	}
	finalTop, err := a.absoluteQuery(ctx, dir, "rev_parse", "--show-toplevel")
	if err != nil {
		return false, err
	}
	finalCommon, err := a.absoluteQuery(ctx, dir, "path_format_absolute", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	return finalGitdir == gitdir && finalTop == top && finalCommon == common, nil
}

func (a *Adapter) unsupported(key string) error {
	a.feature(key, core.Unsupported)
	return &core.GitError{Kind: core.UnsupportedCapability, Stage: key, Message: "required Git behavior was not verified"}
}
func (a *Adapter) absoluteQuery(ctx context.Context, dir, key string, args ...string) (string, error) {
	r, err := a.command(ctx, dir, key, append([]string{"rev-parse"}, args...)...)
	if err != nil {
		var ge *core.GitError
		if errors.As(err, &ge) && ge.Kind == core.GitExecution && r.ExitCode != nil && *r.ExitCode == 129 {
			return "", a.unsupported(key)
		}
		return "", err
	}
	value, err := singleValue(r.Stdout)
	if err != nil {
		return "", err
	}
	if !supportedPath(value) {
		return "", parseError(key)
	}
	if !filepath.IsAbs(value) || strings.HasPrefix(value, "--") {
		return "", a.unsupported(key)
	}
	a.feature(key, core.Supported)
	return value, nil
}
func (a *Adapter) bareQuery(ctx context.Context, dir string, prefix []string) (bool, error) {
	args := append(append([]string{}, prefix...), "rev-parse", "--is-bare-repository")
	r, err := a.command(ctx, dir, "bare_detection", args...)
	if err != nil {
		var ge *core.GitError
		if errors.As(err, &ge) && ge.Kind == core.GitExecution && r.ExitCode != nil && *r.ExitCode == 129 {
			return false, a.unsupported("bare_detection")
		}
		return false, err
	}
	value, err := singleValue(r.Stdout)
	if err != nil {
		return false, err
	}
	bare, err := parseBool(value)
	if err != nil {
		return false, a.unsupported("bare_detection")
	}
	a.feature("bare_detection", core.Supported)
	return bare, nil
}

// commonRepositoryFacts combines only two fixed scalar values. Paths retain
// their separate single-value protocol, including embedded line breaks.
func (a *Adapter) commonRepositoryFacts(ctx context.Context, dir, common, stage string) (bool, string, error) {
	r, err := a.command(ctx, dir, stage, "--git-dir="+common, "rev-parse", "--is-bare-repository", "--show-object-format")
	if err != nil {
		if completedExit(err, r, 129) {
			// A combined failure does not identify either individual option.
			return false, "", &core.GitError{Kind: core.UnsupportedCapability, Stage: stage, Message: "combined repository query is not supported; no individual capability was inferred", Result: &r, Cause: err}
		}
		return false, "", err
	}
	if bytesHaveOptionEcho(r.Stdout) {
		return false, "", &core.GitError{Kind: core.UnsupportedCapability, Stage: stage, Message: "combined repository query was not recognized; no individual capability was inferred", Result: &r}
	}
	values := strings.Split(string(r.Stdout), "\n")
	if len(values) != 3 || values[2] != "" {
		return false, "", parseError(stage)
	}
	bare, err := parseBool(values[0])
	if err != nil || values[1] != "sha1" && values[1] != "sha256" {
		return false, "", parseError(stage)
	}
	a.feature("bare_detection", core.Supported)
	a.feature("show_object_format", core.Supported)
	return bare, values[1], nil
}

func (a *Adapter) head(ctx context.Context, dir, gitdir, format string) (core.HeadState, []byte, error) {
	return a.headWithRefValidation(ctx, dir, gitdir, format, nil)
}

func (a *Adapter) headWithRefValidation(ctx context.Context, dir, gitdir, format string, validatedRefs map[string]bool) (core.HeadState, []byte, error) {
	raw, err := readLimited(filepath.Join(gitdir, "HEAD"), a.outputLimit)
	if err != nil {
		return core.HeadState{}, nil, metadataError(err)
	}
	value := strings.TrimSuffix(string(raw), "\n")
	state := core.HeadState{Kind: "COMMIT"}
	var oid string
	if strings.HasPrefix(value, "ref: ") {
		ref, err := a.headReferenceWithValidation(ctx, dir, value, validatedRefs)
		if err != nil {
			return state, nil, err
		}
		state.BranchRef = ref
		// --exists distinguishes an absent reference (2) from a lookup failure
		// (1), without reading the target object. Do not treat arbitrary errors
		// or skipped broken refs in a list as an unborn branch.
		exists, err := a.command(ctx, dir, "ref_exists", "show-ref", "--exists", ref)
		if err != nil {
			var ge *core.GitError
			if errors.As(err, &ge) && ge.Kind == core.GitExecution && exists.ExitCode != nil {
				if *exists.ExitCode == 2 {
					a.feature("ref_exists", core.Supported)
					state.Kind = "UNBORN"
					return state, raw, nil
				}
				if *exists.ExitCode == 129 {
					return state, nil, a.unsupported("ref_exists")
				}
				if *exists.ExitCode == 1 {
					return state, nil, classifyCommandError(err, exists, core.RefUnresolved, "ref_exists", "HEAD reference could not be resolved")
				}
			}
			return state, nil, err
		}
		a.feature("ref_exists", core.Supported)
		r, err := a.command(ctx, dir, "head_ref", "rev-parse", "--verify", "--end-of-options", ref)
		if err != nil {
			return state, nil, classifyCommandError(err, r, core.RefUnresolved, "head_ref", "HEAD reference could not be resolved")
		}
		oid, err = singleValue(r.Stdout)
		if err != nil {
			return state, nil, err
		}
	} else {
		state.Detached = true
		oid = value
	}
	commit, err := parseOID(oid, format)
	if err != nil {
		return state, nil, parseError("head_oid")
	}
	// The global option is probed explicitly; accepting an unknown environment
	// variable alone is not evidence that lazy fetch is disabled.
	a.mu.Lock()
	flagVerified := a.features["no_lazy_fetch"] == core.Supported
	a.mu.Unlock()
	if !flagVerified {
		probe, err := a.command(ctx, dir, "no_lazy_fetch", "--no-lazy-fetch", "--version")
		if err != nil {
			var ge *core.GitError
			if errors.As(err, &ge) && ge.Kind == core.GitExecution {
				return state, nil, a.unsupported("no_lazy_fetch")
			}
			return state, nil, err
		}
		version, err := singleValue(probe.Stdout)
		if err != nil || !strings.HasPrefix(version, "git version ") {
			return state, nil, a.unsupported("no_lazy_fetch")
		}
		a.feature("no_lazy_fetch", core.Supported)
	}
	object, err := a.command(ctx, dir, "head_object", "--no-lazy-fetch", "cat-file", "-t", string(commit))
	if err != nil {
		return state, nil, classifyCommandError(err, object, core.ObjectUnavailable, "head_object", "HEAD object is not locally readable")
	}
	kind, err := singleValue(object.Stdout)
	if err != nil || kind != "commit" {
		return state, nil, parseError("head_object")
	}
	state.Commit = commit
	return state, raw, nil
}

func (a *Adapter) headReference(ctx context.Context, dir, value string) (string, error) {
	return a.headReferenceWithValidation(ctx, dir, value, nil)
}

func (a *Adapter) headReferenceWithValidation(ctx context.Context, dir, value string, validatedRefs map[string]bool) (string, error) {
	ref := strings.TrimPrefix(value, "ref: ")
	if !strings.HasPrefix(ref, "refs/heads/") || strings.ContainsAny(ref, "\x00\r\n") {
		return "", parseError("head")
	}
	if validatedRefs[ref] {
		return ref, nil
	}
	checked, err := a.command(ctx, dir, "head_ref", "check-ref-format", ref)
	if err != nil {
		return "", classifyCommandError(err, checked, core.OutputParse, "head_ref", "HEAD contains an invalid reference name")
	}
	if len(checked.Stdout) != 0 {
		return "", parseError("head_ref")
	}
	if validatedRefs != nil {
		validatedRefs[ref] = true
	}
	return ref, nil
}

// Git can reject a malformed HEAD before reporting its Gitdir. Diagnose only
// that failure path; a marker never substitutes for successful Git discovery.
func (a *Adapter) discoveryFailure(ctx context.Context, dir string, original error) error {
	marker, err := findGitMarker(dir, os.Lstat)
	if err != nil {
		return metadataError(err)
	}
	if marker == "" {
		return &core.GitError{Kind: core.NotRepository, Stage: "discover", Message: "no Git repository discovered", Cause: original}
	}
	info, err := os.Lstat(marker)
	if err != nil {
		return metadataError(err)
	}
	gitdir := marker
	if info.Mode().IsRegular() {
		raw, err := readLimited(marker, a.outputLimit)
		if err != nil {
			return metadataError(err)
		}
		if !strings.HasPrefix(string(raw), "gitdir: ") {
			return original
		}
		target := pathEvidence(strings.TrimSuffix(string(raw[len("gitdir: "):]), "\n"), filepath.Dir(marker))
		if target.AbsoluteState != "AVAILABLE" {
			return original
		}
		gitdir = target.Absolute
	} else if !info.IsDir() {
		return original
	}
	raw, err := readLimited(filepath.Join(gitdir, "HEAD"), a.outputLimit)
	if err != nil {
		return metadataError(err)
	}
	value := strings.TrimSuffix(string(raw), "\n")
	if strings.HasPrefix(value, "ref: ") {
		if _, err = a.headReference(ctx, dir, value); err != nil {
			return err
		}
	} else {
		// The object format is not known on this failed discovery path. Either
		// supported full OID shape is possible; it proves no object availability.
		_, sha1Err := parseOID(value, "sha1")
		_, sha256Err := parseOID(value, "sha256")
		if sha1Err != nil && sha256Err != nil {
			return parseError("head_oid")
		}
	}
	return original
}

// Only a completed, nonzero Git command supplies evidence for a more specific
// category. Preserve process, resource and access failures and their causes.
func classifyCommandError(err error, result core.GitCommandResult, kind, stage, message string) error {
	var ge *core.GitError
	if errors.As(err, &ge) && ge.Kind == core.GitExecution && result.Started && result.ExitCode != nil && *result.ExitCode != 0 {
		return &core.GitError{Kind: kind, Stage: stage, Message: message, Result: &result, Cause: err}
	}
	return err
}

func findGitMarker(dir string, lstat func(string) (os.FileInfo, error)) (string, error) {
	for {
		marker := filepath.Join(dir, ".git")
		if _, err := lstat(marker); err == nil {
			return marker, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}
func metadataError(err error) error {
	var ge *core.GitError
	if errors.As(err, &ge) {
		return ge
	}
	kind := core.GitExecution
	if errors.Is(err, os.ErrPermission) {
		kind = core.PermissionDenied
	}
	return &core.GitError{Kind: kind, Stage: "metadata", Message: "Git metadata is unreadable", Cause: err}
}
func contextError(err error) error {
	kind := core.Canceled
	if errors.Is(err, context.DeadlineExceeded) {
		kind = core.Timeout
	}
	return &core.GitError{Kind: kind, Stage: "discover", Message: "discovery did not finish within its context", Cause: err}
}
