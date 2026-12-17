package gitcli

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

var _ core.MergePort = (*Adapter)(nil)

func (a *Adapter) mergeScope(ctx context.Context, repo core.RepositoryIdentity, s, t core.CommitID) (string, error) {
	if err := validatePair(repo, s, t); err != nil {
		return "", err
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return "", err
	}
	if err = a.branchSafety(ctx); err != nil {
		return "", err
	}
	for _, oid := range []core.CommitID{s, t} {
		if err = a.commitObject(ctx, common, oid); err != nil {
			return "", err
		}
	}
	return common, nil
}

func (a *Adapter) IsAncestor(ctx context.Context, repo core.RepositoryIdentity, s, t core.CommitID) (bool, error) {
	common, err := a.mergeScope(ctx, repo, s, t)
	if err != nil {
		return false, err
	}
	// Read the actual positive path first. merge-base may eagerly read parents
	// older than S, which are not necessary to prove S is included by T.
	yes, err := a.positiveCommitPath(ctx, common, repo.ObjectFormat, s, t)
	if err != nil {
		return false, err
	}
	if !yes {
		yes, err = a.ancestorQuery(ctx, common, s, t)
		if err != nil {
			return false, err
		}
	}
	if _, err = a.branchRepository(ctx, repo); err != nil {
		return false, err
	}
	if err = ctx.Err(); err != nil {
		return false, contextError(err)
	}
	return yes, nil
}

func (a *Adapter) ancestorQuery(ctx context.Context, common string, s, t core.CommitID) (bool, error) {
	r, err := a.branchCommand(ctx, common, "ancestry_query", "-c", "core.commitGraph=false", "merge-base", "--is-ancestor", string(s), string(t))
	yes := err == nil
	if err != nil && !completedExit(err, r, 1) {
		return false, a.branchCommandError(err, r, "ancestry_query", core.ObjectUnavailable)
	}
	if len(r.Stdout) != 0 || !r.Started || r.ExitCode == nil || (yes && *r.ExitCode != 0) {
		return false, parseError("ancestry_query")
	}
	if len(r.Stderr) != 0 {
		return false, baError(core.GitExecution, "ancestry_query", "ancestry query reported diagnostics")
	}
	a.feature("ancestry_query", core.Supported)
	a.feature("commit_graph_disable", core.Supported)
	if err = ctx.Err(); err != nil {
		return false, contextError(err)
	}
	return yes, nil
}

// positiveCommitPath respects shallow boundaries and stops at S rather than
// requiring all of S's older history. Each edge comes from a hash-checked raw
// commit, never from commit-graph. Resource failures remain explicit errors.
func (a *Adapter) positiveCommitPath(ctx context.Context, common, format string, s, t core.CommitID) (bool, error) {
	if s == t {
		return true, nil
	}
	path, err := a.historyPath(ctx, common, "shallow")
	if err != nil {
		return false, err
	}
	raw, err := readLimited(path, a.outputLimit)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, metadataError(err)
	}
	boundaries := map[string]bool{}
	if len(raw) > 0 {
		if raw[len(raw)-1] != '\n' {
			return false, parseError("shallow_detection")
		}
		for _, line := range strings.Split(string(raw[:len(raw)-1]), "\n") {
			if _, err := parseOID(line, format); err != nil {
				return false, parseError("shallow_detection")
			}
			boundaries[line] = true
		}
	}
	pending := []string{string(t)}
	seen := map[string]bool{string(t): true}
	missing := false
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return false, contextError(err)
		}
		var ids []string
		for len(pending) > 0 && len(ids) < 32 {
			id := pending[0]
			pending = pending[1:]
			if id == string(s) {
				return true, nil
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			continue
		}
		r, err := a.rawCommitBatch(ctx, common, "ancestor_batch", ids)
		if err != nil {
			return false, err
		}
		parents, batchMissing, err := pathParentsFromBatch(r.Stdout, ids, format)
		if err != nil {
			return false, err
		}
		missing = missing || batchMissing
		for _, id := range ids {
			if boundaries[id] {
				continue
			}
			for _, parent := range parents[id] {
				if err := ctx.Err(); err != nil {
					return false, contextError(err)
				}
				if parent == string(s) {
					return true, nil
				}
				if seen[parent] {
					continue
				}
				if len(seen) >= 10000 {
					return false, baError(core.OutputLimit, "ancestry_path", "commit proof exceeds 10000 distinct commits")
				}
				seen[parent] = true
				pending = append(pending, parent)
			}
		}
	}
	if missing {
		return false, baError(core.ObjectUnavailable, "ancestry_path", "a required path commit is missing and no positive proof was found")
	}
	return false, nil
}

// Missing sibling objects are deferred only while looking for an independent
// positive path. No negative result can succeed with a missing object. Every
// readable item still passes framing, hash and canonical-parent validation.
func pathParentsFromBatch(raw []byte, ids []string, format string) (map[string][]string, bool, error) {
	parents := make(map[string][]string, len(ids))
	missing := false
	for _, id := range ids {
		line, rest, ok := bytes.Cut(raw, []byte{'\n'})
		if !ok {
			return nil, false, parseError("commit_batch")
		}
		if string(line) == id+" missing" {
			missing = true
			raw = rest
			continue
		}
		parts := strings.Split(string(line), " ")
		if len(parts) != 3 || parts[0] != id || parts[1] != "commit" {
			return nil, false, parseError("commit_batch")
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 || size >= len(rest) {
			return nil, false, parseError("commit_batch")
		}
		used := len(raw) - len(rest) + size + 1
		parsed, err := parentsFromBatch(raw[:used], []string{id}, format)
		if err != nil {
			return nil, false, err
		}
		parents[id] = parsed[id]
		raw = rest[size+1:]
	}
	if len(raw) != 0 {
		return nil, false, parseError("commit_batch")
	}
	return parents, missing, nil
}

func (a *Adapter) rawCommitBatch(ctx context.Context, common, kind string, ids []string) (core.GitCommandResult, error) {
	for _, id := range ids {
		if strings.IndexAny(id, "\n\r\x00 ") >= 0 {
			return core.GitCommandResult{}, parseError(kind)
		}
	}
	r, err := a.run(ctx, invocation{executable: a.executable, directory: a.directory, kind: kind, env: a.env,
		args:  []string{"--no-pager", "--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + common, "-c", "core.commitGraph=false", "-c", "advice.graftFileDeprecated=false", "cat-file", "--batch"},
		input: []byte(strings.Join(ids, "\n") + "\n"), timeout: a.commandTimeout, outputLimit: a.outputLimit})
	if err != nil {
		return r, a.branchCommandError(err, r, kind, core.ObjectUnavailable)
	}
	if len(r.Stderr) != 0 {
		return r, baError(core.GitExecution, kind, "raw commit read reported diagnostics")
	}
	return r, nil
}

func parentsFromBatch(raw []byte, ids []string, format string) (map[string][]string, error) {
	original := raw
	graph := make(map[string][]string, len(ids))
	for _, id := range ids {
		line, rest, ok := bytes.Cut(raw, []byte{'\n'})
		if !ok {
			return nil, parseError("commit_batch")
		}
		parts := strings.Split(string(line), " ")
		if len(parts) == 2 && parts[0] == id && parts[1] == "missing" {
			return nil, baError(core.ObjectUnavailable, "commit_batch", "required path commit missing")
		}
		if len(parts) != 3 || parts[0] != id || parts[1] != "commit" {
			return nil, parseError("commit_batch")
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 || size >= len(rest) {
			return nil, parseError("commit_batch")
		}
		head, _, ok := bytes.Cut(rest[:size], []byte("\n\n"))
		if !ok {
			return nil, parseError("commit_batch")
		}
		graph[id] = nil
		for _, line := range strings.Split(string(head), "\n") {
			if strings.HasPrefix(line, "parent ") {
				graph[id] = append(graph[id], strings.TrimPrefix(line, "parent "))
			}
		}
		raw = rest[size+1:]
	}
	if err := verifyCommitBatch(original, ids, graph, format); err != nil {
		return nil, err
	}
	return graph, nil
}

// CheckCommitClosure disables the commit-graph cache, enumerates the reachable
// graph, then verifies every raw commit in one bounded, no-filter batch read.
// It does not fsck unrelated objects, trees or blobs.
func (a *Adapter) CheckCommitClosure(ctx context.Context, repo core.RepositoryIdentity, s, t core.CommitID) error {
	common, err := a.mergeScope(ctx, repo, s, t)
	if err != nil {
		return err
	}
	h, err := a.historyObservation(ctx, repo, common, s, t)
	if err != nil {
		return err
	}
	if h.Shallow || h.ReplaceRefsPresent || h.GraftsPresent {
		return baError(core.StateChanged, "commit_closure", "unrestricted history is required")
	}
	r, err := a.branchCommand(ctx, common, "commit_closure", "-c", "core.commitGraph=false", "rev-list", "--parents", string(s), string(t), "--")
	if err != nil {
		return a.branchCommandError(err, r, "commit_closure", core.ObjectUnavailable)
	}
	if len(r.Stderr) != 0 {
		return baError(core.GitExecution, "commit_closure", "closure enumeration reported diagnostics")
	}
	graph, err := parseCommitGraph(r.Stdout, repo.ObjectFormat, s, t)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(graph))
	for id := range graph {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	r, err = a.rawCommitBatch(ctx, common, "commit_batch", ids)
	if err != nil {
		return err
	}
	if err = verifyCommitBatch(r.Stdout, ids, graph, repo.ObjectFormat); err != nil {
		return err
	}
	last, err := a.historyObservation(ctx, repo, common, s, t)
	if err != nil {
		return err
	}
	if h.ObservationKey != last.ObservationKey {
		return baError(core.StateChanged, "commit_closure", "history changed during closure read")
	}
	if _, err = a.branchRepository(ctx, repo); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return contextError(err)
	}
	a.feature("commit_closure", core.Supported)
	return nil
}

func parseCommitGraph(raw []byte, format string, s, t core.CommitID) (map[string][]string, error) {
	fail := func() (map[string][]string, error) { return nil, parseError("commit_closure") }
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return fail()
	}
	graph := make(map[string][]string)
	for _, line := range strings.Split(string(raw[:len(raw)-1]), "\n") {
		parts := strings.Split(line, " ")
		for _, oid := range parts {
			if _, err := parseOID(oid, format); err != nil {
				return fail()
			}
		}
		if _, exists := graph[parts[0]]; exists {
			return fail()
		}
		graph[parts[0]] = append([]string(nil), parts[1:]...)
	}
	for _, id := range []string{string(s), string(t)} {
		if _, ok := graph[id]; !ok {
			return fail()
		}
	}
	seen := make(map[string]bool)
	queue := []string{string(s), string(t)}
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		parents, ok := graph[id]
		if !ok {
			return nil, baError(core.ObjectUnavailable, "commit_closure", "a required parent was not enumerated")
		}
		queue = append(queue, parents...)
	}
	if len(seen) != len(graph) {
		return fail()
	}
	return graph, nil
}

func verifyCommitBatch(raw []byte, ids []string, graph map[string][]string, format string) error {
	for _, id := range ids {
		line, rest, ok := bytes.Cut(raw, []byte{'\n'})
		if !ok {
			return parseError("commit_batch")
		}
		parts := strings.Split(string(line), " ")
		if len(parts) == 2 && parts[0] == id && parts[1] == "missing" {
			return baError(core.ObjectUnavailable, "commit_batch", "a required commit is missing")
		}
		if len(parts) != 3 || parts[0] != id || parts[1] != "commit" {
			return parseError("commit_batch")
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 || size >= len(rest) || rest[size] != '\n' {
			return parseError("commit_batch")
		}
		body := rest[:size]
		raw = rest[size+1:]
		object := append([]byte(fmt.Sprintf("commit %d\x00", size)), body...)
		var digest string
		if format == "sha1" {
			sum := sha1.Sum(object)
			digest = hex.EncodeToString(sum[:])
		} else {
			sum := sha256.Sum256(object)
			digest = hex.EncodeToString(sum[:])
		}
		if digest != id {
			return baError(core.ObjectUnavailable, "commit_batch", "commit content does not match its object ID")
		}
		parents, err := canonicalCommitParents(body, format)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(parents, graph[id]) {
			return baError(core.ObjectUnavailable, "commit_batch", "raw parents differ from enumerated history")
		}
	}
	if len(raw) != 0 {
		return parseError("commit_batch")
	}
	return nil
}

// Git's parent segment is the consecutive parent lines immediately after tree.
// Reject misplaced graph headers instead of interpreting ignored extra headers
// as parent edges. Noncanonical objects fail closed.
func canonicalCommitParents(body []byte, format string) ([]string, error) {
	fail := func() ([]string, error) { return nil, parseError("commit_batch") }
	head, _, ok := bytes.Cut(body, []byte("\n\n"))
	if !ok {
		return fail()
	}
	lines := strings.Split(string(head), "\n")
	if len(lines) < 3 {
		return fail()
	}
	tree, ok := strings.CutPrefix(lines[0], "tree ")
	if !ok {
		return fail()
	}
	if _, err := parseOID(tree, format); err != nil {
		return fail()
	}
	i := 1
	var parents []string
	for i < len(lines) && strings.HasPrefix(lines[i], "parent ") {
		p := strings.TrimPrefix(lines[i], "parent ")
		if _, err := parseOID(p, format); err != nil {
			return fail()
		}
		parents = append(parents, p)
		i++
	}
	if i+1 >= len(lines) || !strings.HasPrefix(lines[i], "author ") || !strings.HasPrefix(lines[i+1], "committer ") {
		return fail()
	}
	for _, line := range lines[i+2:] {
		if strings.HasPrefix(line, " ") {
			continue
		}
		name, _, ok := strings.Cut(line, " ")
		if !ok || name == "parent" || name == "tree" || name == "author" || name == "committer" {
			return fail()
		}
	}
	return parents, nil
}
