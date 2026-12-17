package gitcli

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

var _ core.BranchPort = (*Adapter)(nil)

var branchFeatures = []string{"check_ref_format", "ref_end_of_options", "symbolic_ref_read", "cat_file_type", "no_replace_objects", "shallow_detection", "git_path_absolute", "replace_refs_read", "rev_list_left_right_count"}

func (a *Adapter) ResolveCommit(ctx context.Context, repo core.RepositoryIdentity, scope core.WorktreeRecord, input core.RefInput) (core.ResolvedCommit, error) {
	fail := func(err error) (core.ResolvedCommit, error) { return core.ResolvedCommit{}, err }
	ref := ""
	var oid core.CommitID
	switch input.Kind {
	case core.LocalBranch:
		ref = input.Value
		if !strings.HasPrefix(ref, "refs/") {
			ref = "refs/heads/" + ref
		}
		if input.Value == "" || strings.HasPrefix(input.Value, "-") || !validBranchRef(ref) {
			return fail(baError(core.InvalidArgument, "ref_input", "a valid local branch is required"))
		}
	case core.FullCommit:
		var err error
		oid, err = parseOID(strings.ToLower(input.Value), repo.ObjectFormat)
		if err != nil {
			return fail(baError(core.InvalidArgument, "ref_input", "a complete nonzero commit ID is required"))
		}
	case core.WorktreeHead:
		if input.Value != "HEAD" {
			return fail(baError(core.InvalidArgument, "ref_input", "only the selected HEAD is accepted"))
		}
	default:
		return fail(baError(core.InvalidArgument, "ref_input", "unsupported reference kind"))
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return fail(err)
	}
	currentID := directoryIdentity(scope.Path.Absolute)
	if scope.DirectoryIdentity.State == "AVAILABLE" && currentID.State == "AVAILABLE" && scope.DirectoryIdentity.Scheme == currentID.Scheme && scope.DirectoryIdentity != currentID {
		return fail(baError(core.StateChanged, "ref_scope", "worktree directory identity changed"))
	}
	if scope.MetadataState != "COMPLETE" || scope.GitDir.AbsoluteState != "AVAILABLE" || !filepath.IsAbs(scope.GitDir.Absolute) ||
		scope.DirectoryIdentity.State != "AVAILABLE" || currentID != scope.DirectoryIdentity || !sameEntity(scope.CommonGitDir.Absolute, common) {
		return fail(baError(core.WorktreeRegistration, "ref_scope", "a verified worktree scope is required"))
	}
	copy := scope
	if err := a.checkAssociation(ctx, repo, &copy, sameEntity(scope.GitDir.Absolute, common)); err != nil {
		return fail(err)
	}
	if err := a.branchSafety(ctx); err != nil {
		return fail(err)
	}
	if input.Kind == core.WorktreeHead {
		raw, err := readLimited(filepath.Join(scope.GitDir.Absolute, "HEAD"), a.outputLimit)
		if err != nil {
			return fail(metadataError(err))
		}
		value := strings.TrimSuffix(string(raw), "\n")
		if strings.HasPrefix(value, "ref: ") {
			ref = strings.TrimPrefix(value, "ref: ")
			if !validBranchRef(ref) {
				return fail(parseError("branch_head"))
			}
		} else {
			oid, err = parseOID(value, repo.ObjectFormat)
			if err != nil {
				return fail(parseError("branch_head"))
			}
		}
	}
	if ref != "" {
		if err := a.branchRef(ctx, common, ref); err != nil {
			return fail(err)
		}
		r, err := a.branchCommand(ctx, common, "ref_end_of_options", "rev-parse", "--verify", "--end-of-options", ref)
		if err != nil {
			return fail(a.branchCommandError(err, r, "ref_end_of_options", core.RefUnresolved))
		}
		value, err := singleValue(r.Stdout)
		if err != nil {
			return fail(err)
		}
		oid, err = parseOID(value, repo.ObjectFormat)
		if err != nil {
			return fail(parseError("ref_oid"))
		}
		a.feature("ref_end_of_options", core.Supported)
	}
	if err := a.commitObject(ctx, common, oid); err != nil {
		return fail(err)
	}
	if input.Kind == core.WorktreeHead && (scope.Head.Kind != "COMMIT" || scope.Head.Commit != oid || scope.Head.BranchRef != ref) {
		return fail(baError(core.StateChanged, "branch_head", "HEAD changed after worktree inspection"))
	}
	if _, err := a.branchRepository(ctx, repo); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(contextError(err))
	}
	return core.ResolvedCommit{Input: input, CanonicalRef: ref, Commit: oid}, nil
}

func (a *Adapter) branchRef(ctx context.Context, common, ref string) error {
	r, err := a.branchCommand(ctx, common, "check_ref_format", "check-ref-format", ref)
	if err != nil {
		if completedExit(err, r, 1) {
			return classifyCommandError(err, r, core.InvalidArgument, "check_ref_format", "invalid local branch format")
		}
		return a.branchCommandError(err, r, "check_ref_format", core.GitExecution)
	}
	if len(r.Stdout) != 0 {
		return parseError("check_ref_format")
	}
	a.feature("check_ref_format", core.Supported)
	r, err = a.branchCommand(ctx, common, "ref_exists", "show-ref", "--exists", ref)
	if err != nil {
		if completedExit(err, r, 2) {
			if len(r.Stdout) != 0 {
				return parseError("ref_exists")
			}
			a.feature("ref_exists", core.Supported)
			return classifyCommandError(err, r, core.RefUnresolved, "ref_exists", "local branch does not exist")
		}
		if completedExit(err, r, 1) {
			return classifyCommandError(err, r, core.RefUnresolved, "ref_exists", "local branch lookup failed")
		}
		return a.branchCommandError(err, r, "ref_exists", core.GitExecution)
	}
	if len(r.Stdout) != 0 {
		return parseError("ref_exists")
	}
	a.feature("ref_exists", core.Supported)
	r, err = a.branchCommand(ctx, common, "symbolic_ref_read", "symbolic-ref", "--quiet", "--no-recurse", ref)
	if completedExit(err, r, 1) {
		if len(r.Stdout) != 0 {
			return parseError("symbolic_ref_read")
		}
		a.feature("symbolic_ref_read", core.Supported)
		return nil
	}
	if err != nil {
		return a.branchCommandError(err, r, "symbolic_ref_read", core.GitExecution)
	}
	value, err := singleValue(r.Stdout)
	if err != nil || !strings.HasPrefix(value, "refs/") || strings.ContainsAny(value, "\x00\r\n") {
		return parseError("symbolic_ref_read")
	}
	a.feature("symbolic_ref_read", core.Supported)
	return baError(core.RefUnresolved, "symbolic_ref_read", "nested symbolic branches are not supported")
}

func (a *Adapter) commitObject(ctx context.Context, common string, oid core.CommitID) error {
	r, err := a.branchCommand(ctx, common, "cat_file_type", "cat-file", "-t", string(oid))
	if err != nil {
		return a.branchCommandError(err, r, "cat_file_type", core.ObjectUnavailable)
	}
	kind, err := singleValue(r.Stdout)
	if err != nil {
		return err
	}
	switch kind {
	case "commit":
		a.feature("cat_file_type", core.Supported)
		return nil
	case "tag", "tree", "blob":
		a.feature("cat_file_type", core.Supported)
		return baError(core.RefUnresolved, "cat_file_type", "the original object is not a commit")
	default:
		return parseError("cat_file_type")
	}
}

func (a *Adapter) branchRepository(ctx context.Context, repo core.RepositoryIdentity) (string, error) {
	common := repo.CommonGitDir.Absolute
	if repo.CommonGitDir.AbsoluteState != "AVAILABLE" || !filepath.IsAbs(common) || !supportedPath(common) || strings.IndexByte(common, 0) >= 0 || (repo.ObjectFormat != "sha1" && repo.ObjectFormat != "sha256") {
		return "", baError(core.InvalidArgument, "branch_scope", "a discovered repository scope is required")
	}
	current := repo
	current.CommonDirIdentity = directoryIdentity(common)
	switch core.SameRepository(repo, current) {
	case core.IdentityMatchMismatch:
		return "", baError(core.StateChanged, "branch_scope", "repository identity changed")
	case core.IdentityMatchPartial:
		return "", baError(core.WorktreeRegistration, "branch_scope", "repository identity is incomplete")
	}
	// These two fixed values cannot contain paths or line breaks, so they may
	// share one strictly parsed query. Identity and live config are still read
	// at every boundary; no repository facts are cached.
	r, err := a.command(ctx, a.directory, "branch_scope", "--git-dir="+common, "rev-parse", "--is-bare-repository", "--show-object-format")
	if err != nil {
		if completedExit(err, r, 129) {
			return "", &core.GitError{Kind: core.UnsupportedCapability, Stage: "branch_scope", Message: "combined repository query is not supported; no individual capability was inferred", Result: &r, Cause: err}
		}
		return "", err
	}
	if bytesHaveOptionEcho(r.Stdout) {
		return "", baError(core.UnsupportedCapability, "branch_scope", "required repository query was not recognized")
	}
	values := strings.Split(string(r.Stdout), "\n")
	if len(values) != 3 || values[2] != "" {
		return "", parseError("branch_scope")
	}
	bare, err := parseBool(values[0])
	if err != nil {
		return "", parseError("branch_scope")
	}
	if values[1] != "sha1" && values[1] != "sha256" {
		return "", parseError("branch_scope")
	}
	if bare || repo.CommonRepositoryKind == "BARE_COMMON" {
		return "", baError(core.UnsupportedLayout, "branch_scope", "bare-common worktree analysis is not supported")
	}
	if values[1] != repo.ObjectFormat {
		return "", baError(core.StateChanged, "branch_scope", "repository object format changed")
	}
	if repo.CommonRepositoryKind != "NORMAL" {
		return "", baError(core.InvalidArgument, "branch_scope", "unsupported repository kind")
	}
	return common, nil
}

func bytesHaveOptionEcho(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "--") {
			return true
		}
	}
	return false
}

func (a *Adapter) branchCommand(ctx context.Context, common, kind string, args ...string) (core.GitCommandResult, error) {
	prefix := []string{"--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + common, "-c", "advice.graftFileDeprecated=false"}
	return a.command(ctx, a.directory, kind, append(prefix, args...)...)
}

func (a *Adapter) branchSafety(ctx context.Context) error {
	for _, item := range []struct{ key, flag string }{{"no_lazy_fetch", "--no-lazy-fetch"}, {"no_replace_objects", "--no-replace-objects"}} {
		a.mu.Lock()
		verified := a.features[item.key] == core.Supported
		a.mu.Unlock()
		if verified {
			continue
		}
		r, err := a.command(ctx, a.directory, item.key, item.flag, "--version")
		if err != nil {
			return a.branchCommandError(err, r, item.key, core.GitExecution)
		}
		value, err := singleValue(r.Stdout)
		if err != nil || !strings.HasPrefix(value, "git version ") {
			return parseError(item.key)
		}
		a.feature(item.key, core.Supported)
	}
	return nil
}

func completedExit(err error, r core.GitCommandResult, code int) bool {
	var ge *core.GitError
	return errors.As(err, &ge) && ge.Kind == core.GitExecution && r.Started && r.ExitCode != nil && *r.ExitCode == code && !r.TimedOut && !r.Canceled && !r.OutputLimit
}
func (a *Adapter) branchCommandError(err error, r core.GitCommandResult, key, kind string) error {
	if completedExit(err, r, 129) {
		return a.unsupported(key)
	}
	return classifyCommandError(err, r, kind, key, "Git branch query failed")
}
func baError(kind, stage, message string) error {
	return &core.GitError{Kind: kind, Stage: stage, Message: message}
}
