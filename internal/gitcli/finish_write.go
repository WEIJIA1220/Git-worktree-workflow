package gitcli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

func (a *Adapter) InspectFinishPolicy(ctx context.Context, w core.WorktreeRecord) (core.FinishPolicy, error) {
	return a.inspectFinishPolicy(ctx, w, false)
}

func (a *Adapter) inspectFinishPolicy(ctx context.Context, w core.WorktreeRecord, commit bool) (core.FinishPolicy, error) {
	const stage = "finish_policy"
	facts := core.FinishPolicy{}
	for _, path := range []string{w.Path.Absolute, w.GitDir.Absolute} {
		if err := localfs.CheckAncestors(path); err != nil {
			return facts, scanPathError(err)
		}
	}
	facts.GitDirIdentity = directoryIdentity(w.GitDir.Absolute)
	if facts.GitDirIdentity.State != "AVAILABLE" || w.DirectoryIdentity.State != "AVAILABLE" ||
		directoryIdentity(w.Path.Absolute) != w.DirectoryIdentity {
		return facts, baError(core.StateChanged, stage, "Target directory identity changed")
	}
	r, err := a.stateCommand(ctx, w, stage, "config", "--null", "--list", "--includes")
	if err != nil {
		return facts, err
	}
	config, err := parseScanConfig(r.Stdout)
	if err != nil {
		return facts, err
	}
	facts.ConfigDigest = digest(r.Stdout)
	ref := strings.TrimPrefix(w.Head.BranchRef, "refs/heads/")
	for key, value := range config {
		lower := strings.ToLower(key)
		switch {
		case lower == "core.hookspath":
			facts.Reasons = append(facts.Reasons, "TARGET_CUSTOM_HOOKS")
		case key == "branch."+ref+".mergeoptions":
			facts.Reasons = append(facts.Reasons, "TARGET_BRANCH_MERGE_OPTIONS")
		case lower == "merge.ff" || lower == "merge.verifysignatures" || lower == "commit.gpgsign" ||
			commit && (lower == "merge.renormalize" || lower == "submodule.recurse"):
			if lower == "merge.ff" && strings.EqualFold(value, "only") && (!commit || value == "only") {
				if commit {
					facts.Reasons = append(facts.Reasons, "TARGET_MERGE_CONFIGURATION")
				}
				continue
			}
			option, err := a.stateCommand(ctx, w, stage, "config", "--type=bool", "--get", key)
			if err != nil {
				return facts, err
			}
			value, err = singleValue(option.Stdout)
			if err != nil {
				return facts, parseError(stage)
			}
			enabled, err := parseBool(value)
			if err != nil {
				return facts, parseError(stage)
			}
			if lower == "merge.ff" && !commit && !enabled || lower != "merge.ff" && enabled {
				facts.Reasons = append(facts.Reasons, "TARGET_MERGE_CONFIGURATION")
			}
		case strings.HasPrefix(lower, "filter.") || strings.HasPrefix(lower, "merge.") && (strings.HasSuffix(lower, ".driver") || lower == "merge.default"):
			facts.Reasons = append(facts.Reasons, "TARGET_MERGE_DRIVER_OR_FILTER")
		}
	}
	if _, custom := config["core.hookspath"]; !custom {
		r, err := a.stateCommand(ctx, w, stage, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
		if err != nil {
			return facts, err
		}
		facts.HooksPath, err = singleValue(r.Stdout)
		if err != nil || !filepath.IsAbs(facts.HooksPath) || !supportedPath(facts.HooksPath) {
			return facts, parseError(stage)
		}
		if err := localfs.CheckAncestors(facts.HooksPath); err != nil {
			return facts, scanPathError(err)
		}
		entries, err := os.ReadDir(facts.HooksPath)
		if err != nil && !os.IsNotExist(err) {
			return facts, metadataError(err)
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				return facts, metadataError(err)
			}
			if !strings.HasSuffix(entry.Name(), ".sample") || !info.Mode().IsRegular() || localfs.Unsupported(info) {
				facts.Reasons = append(facts.Reasons, "TARGET_ACTIVE_HOOKS")
				break
			}
		}
	}
	for _, name := range []string{"MERGE_RR", "MERGE_AUTOSTASH"} {
		_, err := os.Lstat(filepath.Join(w.GitDir.Absolute, name))
		if err == nil {
			facts.Reasons = append(facts.Reasons, "TARGET_ACTIVE_GIT_OPERATION")
		} else if !os.IsNotExist(err) {
			return facts, metadataError(err)
		}
	}
	facts.Reasons = unique(facts.Reasons)
	return facts, ctx.Err()
}

func (a *Adapter) verifyFinishMergeOptions(ctx context.Context, w core.WorktreeRecord, additional ...string) error {
	r, err := a.stateCommand(ctx, w, "finish_merge_options", "merge", "-h")
	if !completedExit(err, r, 129) {
		if err != nil {
			return err
		}
		return parseError("finish_merge_options")
	}
	help := append(append([]byte(nil), r.Stdout...), r.Stderr...)
	required := []string{"--ff-only", "--[no-]squash", "--[no-]stat", "--[no-]autostash",
		"--[no-]rerere-autoupdate", "--[no-]overwrite-ignore", "--[no-]edit", "--[no-]log", "--[no-]progress"}
	for _, option := range append(required, additional...) {
		if !bytes.Contains(help, []byte(option)) {
			return baError(core.UnsupportedCapability, "finish_merge_options", "required protected merge option unavailable")
		}
	}
	return nil
}

// FastForwardFinish executes the fixed merge in a previously authorized Target.
func (a *Adapter) FastForwardFinish(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, source core.CommitID, expected core.FinishPolicy) (core.GitCommandResult, error) {
	none := core.GitCommandResult{}
	if err := validatePair(repo, source, w.Head.Commit); err != nil {
		return none, err
	}
	if err := a.verifyFinishMergeOptions(ctx, w); err != nil {
		return none, err
	}
	hooks, err := prepareEmptyHooks(repo.CommonGitDir.Absolute)
	if err != nil {
		return none, err
	}
	facts, err := a.InspectFinishPolicy(ctx, w)
	if err != nil {
		return none, err
	}
	if len(facts.Reasons) > 0 || facts.GitDirIdentity != expected.GitDirIdentity ||
		facts.ConfigDigest != expected.ConfigDigest || facts.HooksPath != expected.HooksPath {
		return none, baError(core.StateChanged, "finish_merge", "Target write policy changed")
	}
	// Check HEAD after the policy reads so a change during those reads cannot authorize a merge.
	head, err := a.ResolveCommit(ctx, repo, w, core.RefInput{Kind: core.WorktreeHead, Value: "HEAD"})
	if err != nil {
		return none, err
	}
	if head.Commit != w.Head.Commit || head.CanonicalRef != w.Head.BranchRef {
		return none, baError(core.StateChanged, "finish_merge", "Target HEAD moved")
	}
	argv := []string{"--no-lazy-fetch", "--no-replace-objects",
		"--git-dir=" + w.GitDir.Absolute, "--work-tree=" + w.Path.Absolute,
		"-c", "core.hooksPath=" + hooks, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false",
		"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "core.commitGraph=false",
		"-c", "submodule.recurse=false", "-c", "protocol.allow=never", "-c", "rerere.enabled=false",
		"-c", "rerere.autoupdate=false", "-c", "merge.autoStash=false",
		"merge", "--ff-only", "--no-squash", "--no-stat", "--no-autostash", "--no-rerere-autoupdate",
		"--no-overwrite-ignore", "--no-edit", "--no-log", "--no-progress", "--", string(source)}
	if err := ctx.Err(); err != nil {
		return none, contextError(err)
	}
	env := append(append([]string(nil), a.env...), "GIT_ALLOW_PROTOCOL=", "GIT_MERGE_AUTOEDIT=no")
	return a.run(ctx, invocation{executable: a.executable, directory: w.Path.Absolute, kind: "finish_merge",
		args: append([]string{"--no-pager"}, argv...), env: env, timeout: a.commandTimeout, outputLimit: a.outputLimit})
}
