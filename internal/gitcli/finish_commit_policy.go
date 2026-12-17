package gitcli

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func (a *Adapter) InspectFinishCommitPolicy(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, source, base core.CommitID) (core.FinishCommitPolicy, error) {
	const stage = "finish_commit_policy"
	result := core.FinishCommitPolicy{Base: base}
	if err := validatePair(repo, source, base); err != nil {
		return result, err
	}
	policy, err := a.inspectFinishPolicy(ctx, w, true)
	if err != nil {
		return result, err
	}
	result.FinishPolicy = policy
	r, err := a.stateCommand(ctx, w, stage, "config", "--null", "--list", "--includes")
	if err != nil {
		return result, err
	}
	if digest(r.Stdout) != policy.ConfigDigest {
		return result, baError(core.StateChanged, stage, "Target config changed during inspection")
	}
	config, err := parseScanConfig(r.Stdout)
	if err != nil {
		return result, err
	}
	ident := config["user.name"] + " <" + config["user.email"] + ">"
	if !validFinishIdentityValue(config["user.name"]) || !validFinishIdentityValue(config["user.email"]) {
		result.Reasons = append(result.Reasons, "TARGET_COMMIT_IDENTITY")
	} else {
		env := a.finishCommitEnv()
		for _, variable := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
			r, err := a.finishCommitCommand(ctx, w, stage, env, nil, "-c", "user.useConfigOnly=true", "var", variable)
			if err != nil {
				return result, err
			}
			value, err := finishGitIdentity(r.Stdout)
			if err != nil {
				return result, err
			}
			if value != ident {
				result.Reasons = append(result.Reasons, "TARGET_COMMIT_IDENTITY")
			}
		}
	}
	// A verified policy blocker is sufficient to reject. In particular, do not
	// read attributes in a context already rejected for hooks or configuration.
	if len(result.Reasons) == 0 {
		evidence, reasons, err := a.finishMergeAttributes(ctx, repo, w, source, base)
		if err != nil {
			return result, err
		}
		result.Evidence = digest([]byte(ident + "\x00" + evidence))
		result.Reasons = append(result.Reasons, reasons...)
	}
	result.Reasons = unique(result.Reasons)
	return result, ctx.Err()
}

func validFinishIdentityValue(value string) bool {
	if strings.TrimSpace(value) != value || value == "" || strings.ContainsAny(value, "<>") {
		return false
	}
	for _, c := range value {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}

func finishGitIdentity(raw []byte) (string, error) {
	const stage = "finish_commit_identity"
	line, err := singleValue(raw)
	if err != nil || strings.ContainsAny(line, "\n\r") {
		return "", parseError(stage)
	}
	// Author/committer timestamps vary across invocations. Bind and compare
	// the configured identity and validate the remaining machine framing.
	ident, timestamp, found := strings.Cut(line, "> ")
	if !found || !strings.Contains(ident, " <") {
		return "", parseError(stage)
	}
	epoch, tz, found := strings.Cut(timestamp, " ")
	if !found || epoch == "" || strings.Trim(epoch, "0123456789") != "" ||
		len(tz) != 5 || (tz[0] != '+' && tz[0] != '-') || strings.Trim(tz[1:], "0123456789") != "" {
		return "", parseError(stage)
	}
	return ident + ">", nil
}

func (a *Adapter) finishCommitEnv() []string {
	env := make([]string, 0, len(a.env)+2)
	for _, entry := range a.env {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(name, "EMAIL") {
			env = append(env, entry)
		}
	}
	return append(env, "GIT_ALLOW_PROTOCOL=", "GIT_MERGE_AUTOEDIT=no")
}

func (a *Adapter) finishCommitCommand(ctx context.Context, w core.WorktreeRecord, kind string, env []string, input []byte, args ...string) (core.GitCommandResult, error) {
	prefix := []string{"--no-pager", "--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + w.GitDir.Absolute,
		"--work-tree=" + w.Path.Absolute, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}
	r, err := a.run(ctx, invocation{executable: a.executable, directory: w.Path.Absolute, kind: kind, args: append(prefix, args...),
		input: input, env: env, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	if err == nil && len(r.Stderr) != 0 {
		err = baError(core.GitExecution, kind, "Target policy query reported diagnostics")
	}
	return r, err
}

func (a *Adapter) finishMergeAttributes(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, source, base core.CommitID) (string, []string, error) {
	const stage = "finish_merge_attributes"
	paths := make(map[string]bool)
	for _, oid := range []core.CommitID{source, w.Head.Commit, base} {
		if _, err := parseOID(string(oid), repo.ObjectFormat); err != nil {
			return "", nil, parseError(stage)
		}
		r, err := a.finishCommitCommand(ctx, w, stage, a.finishCommitEnv(), nil, "ls-tree", "-r", "-z", "--full-tree", string(oid))
		if err != nil {
			return "", nil, err
		}
		entries, err := parseTreeEntries(r.Stdout, repo.ObjectFormat)
		if err != nil {
			return "", nil, err
		}
		for _, entry := range entries {
			if entry.Kind == "commit" {
				return "", []string{"TARGET_MERGE_SUBMODULE"}, nil
			}
			if entry.Kind != "blob" {
				return "", nil, parseError(stage)
			}
			paths[entry.Path] = true
		}
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	var input bytes.Buffer
	for _, path := range ordered {
		input.WriteString(path)
		input.WriteByte(0)
	}
	if input.Len() > a.outputLimit {
		return "", nil, baError(core.OutputLimit, stage, "attribute input exceeds limit")
	}
	if len(paths) == 0 {
		return digest(nil), nil, nil
	}
	var evidence strings.Builder
	blocked := false
	for _, tree := range []core.CommitID{"", source, w.Head.Commit, base} {
		args := []string{"check-attr", "-z", "--stdin"}
		if tree != "" {
			args = append(args, "--source="+string(tree))
		}
		var named map[string]string
		for _, option := range []string{"merge", "--all"} {
			r, err := a.finishCommitCommand(ctx, w, stage, a.finishCommitEnv(), input.Bytes(), append(args, option)...)
			if err != nil {
				return "", nil, err
			}
			seen, err := parseFinishMergeAttributes(r.Stdout, paths, option == "merge")
			if err != nil {
				return "", nil, err
			}
			evidence.WriteString(digest(r.Stdout))
			if option == "merge" {
				named = seen
				continue
			}
			for path, value := range named {
				explicit, ok := seen[path]
				if ok && explicit != value || !ok && value != "unspecified" {
					return "", nil, parseError(stage)
				}
				blocked = blocked || ok
			}
		}
	}
	if blocked {
		return digest([]byte(evidence.String())), []string{"TARGET_MERGE_ATTRIBUTE"}, nil
	}
	return digest([]byte(evidence.String())), nil, nil
}

func parseFinishMergeAttributes(raw []byte, paths map[string]bool, named bool) (map[string]string, error) {
	const stage = "finish_merge_attributes"
	merge := make(map[string]string)
	if !named && len(raw) == 0 {
		return merge, nil
	}
	if len(raw) == 0 || raw[len(raw)-1] != 0 {
		return nil, parseError(stage)
	}
	fields := bytes.Split(raw[:len(raw)-1], []byte{0})
	if len(fields)%3 != 0 {
		return nil, parseError(stage)
	}
	seen := make(map[string]bool)
	for i := 0; i < len(fields); i += 3 {
		path, attr, value := string(fields[i]), string(fields[i+1]), string(fields[i+2])
		key := path + "\x00" + attr
		if !paths[path] || attr == "" || seen[key] || (named && attr != "merge") {
			return nil, parseError(stage)
		}
		seen[key] = true
		if attr == "merge" {
			merge[path] = value
		}
	}
	if named && len(merge) != len(paths) {
		return nil, parseError(stage)
	}
	return merge, nil
}
