package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

var _ core.WorktreePort = (*Adapter)(nil)

func uncheckedPath() core.PathEvidence {
	return core.PathEvidence{AbsoluteState: "NOT_CHECKED", ResolveState: "NOT_CHECKED"}
}

// parseWorktrees consumes the -z protocol only; values are never split on LF.
// No filesystem observation is mixed into parsing or capability detection.
func parseWorktrees(raw []byte, format string) ([]core.WorktreeRecord, error) {
	fail := func() ([]core.WorktreeRecord, error) { return nil, parseError("worktree_porcelain_z") }
	if len(raw) < 2 || !bytes.HasSuffix(raw, []byte{0, 0}) {
		return fail()
	}
	fields := bytes.Split(raw[:len(raw)-1], []byte{0})
	var records []core.WorktreeRecord
	var record core.WorktreeRecord
	var seen map[string]bool
	paths := make(map[string]bool)
	for _, field := range fields {
		if len(field) == 0 {
			if seen == nil || !seen["HEAD"] || seen["branch"] && seen["detached"] || (!seen["branch"] && !seen["detached"] && record.Head.Kind != "UNREADABLE") || seen["bare"] {
				return fail()
			}
			if record.Head.Kind == "UNREADABLE" {
				record.Diagnostics = append(record.Diagnostics, core.Diagnostic{Kind: "HEAD_UNVERIFIED", Stage: "worktree_porcelain_z", Message: "Git reported a zero HEAD; local inspection is required"})
			}
			records = append(records, record)
			seen = nil
			continue
		}
		key, value, hasValue := strings.Cut(string(field), " ")
		if seen == nil {
			if key != "worktree" || !hasValue || value == "" || !filepath.IsAbs(value) || !supportedPath(value) {
				return fail()
			}
			path := filepath.Clean(value)
			if paths[path] {
				return fail()
			}
			paths[path] = true
			seen = make(map[string]bool)
			no := false
			record = core.WorktreeRecord{RecordKind: "WORKTREE", RegisteredPath: value,
				Path:   core.PathEvidence{Raw: value, Absolute: path, AbsoluteState: "AVAILABLE", ResolveState: "NOT_CHECKED"},
				GitDir: uncheckedPath(), CommonGitDir: uncheckedPath(),
				GitEntry:      core.GitEntry{ReadState: "NOT_CHECKED", Target: uncheckedPath()},
				AdminBacklink: core.GitEntry{ReadState: "NOT_CHECKED", Target: uncheckedPath()},
				Registration:  core.RegistrationRegistered, MetadataState: "PARTIAL", Locked: &no,
				DirectoryIdentity: core.DirectoryIdentity{State: "UNAVAILABLE"}}
			otherNo := false
			record.Prunable = &otherNo
		}
		if seen[key] {
			return fail()
		}
		seen[key] = true
		switch key {
		case "worktree":
			if value != record.RegisteredPath {
				return fail()
			}
		case "HEAD":
			if !hasValue {
				return fail()
			}
			length := 40
			if format == "sha256" {
				length = 64
			}
			if value == strings.Repeat("0", length) {
				record.Head.Kind = "UNREADABLE"
			} else {
				oid, err := parseOID(value, format)
				if err != nil {
					return fail()
				}
				record.Head.Kind, record.Head.Commit = "COMMIT", oid
			}
		case "branch":
			if !hasValue || !validBranchRef(value) {
				return fail()
			}
			record.Head.BranchRef = value
		case "detached":
			if hasValue {
				return fail()
			}
			record.Head.Detached = true
		case "bare":
			// BARE_COMMON is gated before this parser; never invent a Main.
			return fail()
		case "locked", "prunable":
			yes := true
			if key == "locked" {
				record.Locked, record.LockReason = &yes, value
			} else {
				record.Prunable, record.PrunableReason = &yes, value
				record.Registration = core.RegistrationPrunable
			}
		default:
			record.Diagnostics = append(record.Diagnostics, core.Diagnostic{Kind: "UNKNOWN_ATTRIBUTE", Stage: "worktree_porcelain_z", Message: string(field)})
		}
	}
	if seen != nil || len(records) == 0 {
		return fail()
	}
	return records, nil
}

func validBranchRef(ref string) bool {
	if !strings.HasPrefix(ref, "refs/heads/") || strings.ContainsAny(ref, " ~^:?*[\\\x7f") || strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.HasSuffix(ref, ".") {
		return false
	}
	for _, c := range ref {
		if c < 32 {
			return false
		}
	}
	for _, part := range strings.Split(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// repositoryScope accepts only the already discovered common directory and
// rechecks its entity, format and kind. It cannot authorize a write operation.
func (a *Adapter) repositoryScope(ctx context.Context, repo core.RepositoryIdentity) (string, error) {
	common := repo.CommonGitDir.Absolute
	if repo.CommonGitDir.AbsoluteState != "AVAILABLE" || !filepath.IsAbs(common) || !supportedPath(common) || strings.IndexByte(common, 0) >= 0 || (repo.ObjectFormat != "sha1" && repo.ObjectFormat != "sha256") {
		return "", &core.GitError{Kind: core.InvalidArgument, Stage: "worktree_scope", Message: "a discovered repository identity is required"}
	}
	current := repo
	current.CommonDirIdentity = directoryIdentity(common)
	if core.SameRepository(repo, current) == core.IdentityMatchMismatch {
		return "", &core.GitError{Kind: core.StateChanged, Stage: "worktree_scope", Message: "common directory identity changed"}
	}
	// Keep the existing error order for an already unsupported layout. The
	// combined query below optimizes the normal supported observation path.
	if repo.CommonRepositoryKind == "BARE_COMMON" {
		if _, err := a.bareQuery(ctx, a.directory, []string{"--git-dir=" + common}); err != nil {
			return "", err
		}
		return "", &core.GitError{Kind: core.UnsupportedLayout, Stage: "worktree_scope", Message: "bare-common worktree list/inspect representation awaits review; read-only discovery remains supported"}
	}
	bare, format, err := a.commonRepositoryFacts(ctx, a.directory, common, "worktree_scope")
	if err != nil {
		return "", err
	}
	if bare {
		return "", &core.GitError{Kind: core.UnsupportedLayout, Stage: "worktree_scope", Message: "bare-common worktree list/inspect representation awaits review; read-only discovery remains supported"}
	}
	if repo.CommonRepositoryKind != "NORMAL" {
		return "", &core.GitError{Kind: core.InvalidArgument, Stage: "worktree_scope", Message: "unknown common repository kind"}
	}
	if format != repo.ObjectFormat {
		return "", &core.GitError{Kind: core.StateChanged, Stage: "worktree_scope", Message: "object format changed"}
	}
	return common, nil
}

func (a *Adapter) ListWorktrees(parent context.Context, repo core.RepositoryIdentity) ([]core.WorktreeRecord, error) {
	ctx, cancel := context.WithTimeout(parent, a.discoverTimeout)
	defer cancel()
	common, err := a.repositoryScope(ctx, repo)
	if err != nil {
		return nil, err
	}
	r, err := a.command(ctx, a.directory, "worktree_porcelain_z", "--git-dir="+common, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		var ge *core.GitError
		if errors.As(err, &ge) && ge.Kind == core.GitExecution && r.ExitCode != nil && *r.ExitCode == 129 {
			return nil, a.unsupported("worktree_porcelain_z")
		}
		return nil, err
	}
	records, err := parseWorktrees(r.Stdout, repo.ObjectFormat)
	if err != nil {
		return nil, err
	}
	a.feature("worktree_porcelain_z", core.Supported)
	return records, nil
}

func registrationError(message string) error {
	return &core.GitError{Kind: core.WorktreeRegistration, Stage: "worktree_inspect", Message: message}
}

func registrationMismatch(record *core.WorktreeRecord, message string) error {
	record.Registration = core.RegistrationInconsistent
	return registrationError(message)
}

// A failed stat is missing evidence, not proof that two entities differ.
func associationError(record *core.WorktreeRecord, left, right, message string) error {
	l, le := os.Stat(left)
	r, re := os.Stat(right)
	if le == nil && re == nil && !os.SameFile(l, r) {
		return registrationMismatch(record, message)
	}
	return registrationError(message)
}

func (a *Adapter) InspectWorktree(parent context.Context, repo core.RepositoryIdentity, record core.WorktreeRecord) (core.WorktreeRecord, error) {
	ctx, cancel := context.WithTimeout(parent, a.discoverTimeout)
	defer cancel()
	fail := func(err error) (core.WorktreeRecord, error) {
		record.MetadataState = "PARTIAL"
		return record, err
	}
	registrations, err := a.ListWorktrees(ctx, repo)
	if err != nil {
		return fail(err)
	}
	var registered *core.WorktreeRecord
	for i := range registrations {
		if registrations[i].RegisteredPath == record.RegisteredPath {
			registered = &registrations[i]
			break
		}
	}
	if registered == nil {
		return fail(registrationError("worktree registration no longer exists"))
	}
	if !sameRegistration(*registered, record) {
		return fail(&core.GitError{Kind: core.StateChanged, Stage: "worktree_inspect", Message: "registration changed"})
	}
	record = *registered
	root := record.Path.Absolute
	// Git may report the metadata directory as the main registration for a
	// separate-git-dir layout. Map it only with the actual RD entry evidence.
	if sameEntity(root, repo.CommonGitDir.Absolute) {
		entry, e := a.Discover(ctx, repo.EntryPath.Absolute)
		if e != nil {
			return fail(e)
		}
		if core.SameRepository(repo, entry.Repository) != core.IdentityMatchMatch || !sameEntity(entry.Current.GitDir.Absolute, repo.CommonGitDir.Absolute) {
			return fail(registrationError("separate main worktree root is not recoverable from this entry; metadata path is not a worktree"))
		}
		root = entry.Current.Path.Absolute
	}
	record.Path = pathEvidence(root, a.directory)
	info, err := os.Stat(root)
	if err != nil {
		kind := core.PathUnavailable
		if errors.Is(err, os.ErrPermission) {
			kind = core.PermissionDenied
		}
		return fail(&core.GitError{Kind: kind, Stage: "worktree_inspect", Message: "registered worktree path is unavailable", Cause: err})
	}
	if !info.IsDir() {
		return fail(registrationMismatch(&record, "registered worktree path is not a directory"))
	}
	discovery, err := a.Discover(ctx, root)
	if err != nil {
		return fail(err)
	}
	if core.SameRepository(repo, discovery.Repository) != core.IdentityMatchMatch {
		return fail(registrationError("worktree common directory identity could not be matched"))
	}
	if !sameEntity(root, discovery.Current.Path.Absolute) {
		return fail(associationError(&record, root, discovery.Current.Path.Absolute, "registration path is not the discovered worktree root"))
	}
	observed := discovery.Current
	if record.Head.Kind == "UNREADABLE" {
		if observed.Head.Kind != "UNBORN" || observed.Head.BranchRef != record.Head.BranchRef {
			return fail(registrationMismatch(&record, "zero registration HEAD is not a verified unborn branch"))
		}
	} else if observed.Head != record.Head {
		return fail(registrationMismatch(&record, "registered and observed HEAD differ"))
	}
	record.Path, record.GitDir, record.CommonGitDir = observed.Path, observed.GitDir, observed.CommonGitDir
	record.GitEntry, record.DirectoryIdentity = observed.GitEntry, observed.DirectoryIdentity
	record.Head = observed.Head
	// The provisional zero-HEAD diagnostic has now been resolved by RD.
	if observed.Head.Kind == "UNBORN" {
		var diagnostics []core.Diagnostic
		for _, d := range record.Diagnostics {
			if d.Kind != "HEAD_UNVERIFIED" {
				diagnostics = append(diagnostics, d)
			}
		}
		record.Diagnostics = diagnostics
	}
	main := sameEntity(record.GitDir.Absolute, repo.CommonGitDir.Absolute)
	linked := !main
	if err := a.checkAssociation(ctx, repo, &record, main); err != nil {
		return fail(err)
	}
	record.IsMain, record.IsLinked = &main, &linked
	// Repeat discovery after association reads to detect a visible path/HEAD swap.
	final, err := a.Discover(ctx, root)
	if err != nil {
		return fail(err)
	}
	if core.SameRepository(discovery.Repository, final.Repository) != core.IdentityMatchMatch || observed.DirectoryIdentity != final.Current.DirectoryIdentity || observed.Head != final.Current.Head || !reflect.DeepEqual(observed.GitEntry, final.Current.GitEntry) || !sameEntity(observed.GitDir.Absolute, final.Current.GitDir.Absolute) {
		return fail(&core.GitError{Kind: core.StateChanged, Stage: "worktree_inspect", Message: "worktree changed during inspection"})
	}
	backlink := record.AdminBacklink
	if err := a.checkAssociation(ctx, repo, &record, main); err != nil {
		return fail(err)
	}
	if !reflect.DeepEqual(backlink, record.AdminBacklink) {
		return fail(&core.GitError{Kind: core.StateChanged, Stage: "worktree_inspect", Message: "administrative backlink changed during inspection"})
	}
	last, err := a.ListWorktrees(ctx, repo)
	if err != nil {
		return fail(err)
	}
	for _, item := range last {
		if item.RegisteredPath == record.RegisteredPath && sameRegistration(item, *registered) {
			record.MetadataState = "COMPLETE"
			return record, nil
		}
	}
	return fail(&core.GitError{Kind: core.StateChanged, Stage: "worktree_inspect", Message: "registration changed during inspection"})
}

func sameRegistration(a, b core.WorktreeRecord) bool {
	return a.RegisteredPath == b.RegisteredPath && a.Head == b.Head && reflect.DeepEqual(a.Locked, b.Locked) && reflect.DeepEqual(a.Prunable, b.Prunable) && a.LockReason == b.LockReason && a.PrunableReason == b.PrunableReason
}

func sameEntity(a, b string) bool {
	left, le := os.Stat(a)
	right, re := os.Stat(b)
	return le == nil && re == nil && os.SameFile(left, right)
}

func (a *Adapter) checkAssociation(ctx context.Context, repo core.RepositoryIdentity, record *core.WorktreeRecord, main bool) error {
	id := record.DirectoryIdentity
	if id.State != "AVAILABLE" || id.Scheme == "" || id.Volume == "" || id.FileID == "" {
		return registrationError("worktree directory identity is unavailable")
	}
	entry := record.GitEntry
	if entry.ReadState == "OUTPUT_LIMIT" {
		return &core.GitError{Kind: core.OutputLimit, Stage: "git_entry", Message: "Git entry metadata exceeds resource limit"}
	}
	if entry.Kind == "DIRECTORY" {
		if !main || !sameEntity(filepath.Join(record.Path.Absolute, ".git"), record.GitDir.Absolute) {
			return associationError(record, filepath.Join(record.Path.Absolute, ".git"), record.GitDir.Absolute, "directory Git entry does not match administrative directory")
		}
	} else if entry.Kind == "REGULAR_FILE" {
		if entry.ReadState != "READABLE" || entry.Target.AbsoluteState != "AVAILABLE" || !sameEntity(entry.Target.Absolute, record.GitDir.Absolute) {
			return associationError(record, entry.Target.Absolute, record.GitDir.Absolute, "Git entry does not point to discovered administrative directory")
		}
	} else {
		return registrationError("unsupported or unreadable Git entry type")
	}
	if main {
		record.AdminBacklink = core.GitEntry{ReadState: "NOT_APPLICABLE", Target: uncheckedPath()}
		return nil
	}
	// Relative layout is deliberately not interpreted until its own capability
	// matrix is approved. Never guess a path template or run worktree repair.
	commonRaw, err := readLimited(filepath.Join(record.GitDir.Absolute, "commondir"), a.outputLimit)
	if err != nil {
		return metadataError(err)
	}
	common := pathEvidence(strings.TrimSuffix(string(commonRaw), "\n"), record.GitDir.Absolute)
	if common.AbsoluteState != "AVAILABLE" || !sameEntity(common.Absolute, repo.CommonGitDir.Absolute) {
		return associationError(record, common.Absolute, repo.CommonGitDir.Absolute, "administrative commondir does not match repository")
	}
	backPath := filepath.Join(record.GitDir.Absolute, "gitdir")
	raw, err := readLimited(backPath, a.outputLimit)
	if err != nil {
		return metadataError(err)
	}
	back := strings.TrimSuffix(string(raw), "\n")
	record.AdminBacklink = core.GitEntry{Kind: "REGULAR_FILE", ReadState: "READABLE", Content: raw, Target: pathEvidence(back, record.GitDir.Absolute)}
	if !filepath.IsAbs(back) {
		return &core.GitError{Kind: core.UnsupportedLayout, Stage: "worktree_backlink", Message: "relative administrative backlink layout is not yet supported"}
	}
	if !sameEntity(record.AdminBacklink.Target.Absolute, filepath.Join(record.Path.Absolute, ".git")) {
		return associationError(record, record.AdminBacklink.Target.Absolute, filepath.Join(record.Path.Absolute, ".git"), "administrative backlink does not match worktree Git entry")
	}
	if err := ctx.Err(); err != nil {
		return contextError(err)
	}
	return nil
}
