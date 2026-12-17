package gitcli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

// InspectHistory reads limitations only. It never proves a parent closure.
func (a *Adapter) InspectHistory(ctx context.Context, repo core.RepositoryIdentity, source, target core.CommitID) (core.HistoryFacts, error) {
	if err := validatePair(repo, source, target); err != nil {
		return core.HistoryFacts{}, err
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return core.HistoryFacts{}, err
	}
	if err := a.branchSafety(ctx); err != nil {
		return core.HistoryFacts{}, err
	}
	first, err := a.historyObservation(ctx, repo, common, source, target)
	if err != nil {
		return core.HistoryFacts{}, err
	}
	last, err := a.historyObservation(ctx, repo, common, source, target)
	if err != nil {
		return core.HistoryFacts{}, err
	}
	if first.ObservationKey != last.ObservationKey {
		return core.HistoryFacts{}, baError(core.StateChanged, "history", "history metadata changed during observation")
	}
	if _, err := a.branchRepository(ctx, repo); err != nil {
		return core.HistoryFacts{}, err
	}
	if err := ctx.Err(); err != nil {
		return core.HistoryFacts{}, contextError(err)
	}
	return first, nil
}

func (a *Adapter) historyObservation(ctx context.Context, repo core.RepositoryIdentity, common string, source, target core.CommitID) (core.HistoryFacts, error) {
	h := core.HistoryFacts{Source: source, Target: target, CommitClosure: "NOT_CHECKED"}
	r, err := a.branchCommand(ctx, common, "shallow_detection", "rev-parse", "--is-shallow-repository")
	if err != nil {
		return h, a.branchCommandError(err, r, "shallow_detection", core.GitExecution)
	}
	value, err := singleValue(r.Stdout)
	if err != nil {
		return h, err
	}
	h.Shallow, err = parseBool(value)
	if err != nil {
		return h, parseError("shallow_detection")
	}
	a.feature("shallow_detection", core.Supported)
	var evidence bytes.Buffer
	// Length prefixes retain the distinction between paths, existence and bytes.
	for _, value := range []string{common, repo.CommonDirIdentity.Scheme, repo.CommonDirIdentity.Volume, repo.CommonDirIdentity.FileID, repo.CommonRepositoryKind, repo.ObjectFormat, string(source), string(target), strconv.FormatBool(h.Shallow)} {
		evidenceField(&evidence, []byte(value))
	}
	for _, name := range []string{"shallow", "info/grafts"} {
		path, err := a.historyPath(ctx, common, name)
		if err != nil {
			return h, err
		}
		raw, err := readLimited(path, a.outputLimit)
		exists := err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return h, metadataError(err)
		}
		evidenceField(&evidence, []byte(path))
		evidenceField(&evidence, []byte(strconv.FormatBool(exists)))
		evidenceField(&evidence, raw)
		if name == "info/grafts" && exists {
			for _, line := range bytes.Split(raw, []byte{'\n'}) {
				line = bytes.TrimSpace(line)
				if len(line) != 0 && line[0] != '#' {
					h.GraftsPresent = true
				}
			}
		}
	}
	r, err = a.branchCommand(ctx, common, "replace_refs_read", "for-each-ref", "--sort=refname", "--format=%(refname)%00%(objectname)%00", "refs/replace/")
	if err != nil {
		return h, a.branchCommandError(err, r, "replace_refs_read", core.GitExecution)
	}
	// Git may warn and skip a broken Ref while still exiting zero. Never turn
	// such an incomplete enumeration into evidence that no replacement exists.
	if len(r.Stderr) != 0 {
		return h, baError(core.GitExecution, "replace_refs_read", "replacement enumeration reported diagnostics and may be incomplete")
	}
	if err := validateReplaceRefs(r.Stdout, repo.ObjectFormat); err != nil {
		return h, err
	}
	a.feature("replace_refs_read", core.Supported)
	h.ReplaceRefsPresent = len(r.Stdout) != 0
	evidenceField(&evidence, r.Stdout)
	if h.Shallow {
		h.Limitations = append(h.Limitations, core.Diagnostic{Kind: "SHALLOW_HISTORY", Stage: "history", Message: "shallow boundaries limit history queries"})
	}
	if h.ReplaceRefsPresent || h.GraftsPresent {
		h.Limitations = append(h.Limitations, core.Diagnostic{Kind: "SPECIAL_HISTORY", Stage: "history", Message: "replace refs or user grafts are present"})
	}
	sum := sha256.Sum256(evidence.Bytes())
	h.Checked, h.ObservationKey = true, hex.EncodeToString(sum[:])
	return h, nil
}

func evidenceField(b *bytes.Buffer, data []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(data)))
	b.Write(size[:])
	b.Write(data)
}

func (a *Adapter) historyPath(ctx context.Context, common, name string) (string, error) {
	r, err := a.branchCommand(ctx, common, "git_path_absolute", "rev-parse", "--path-format=absolute", "--git-path", name)
	if err != nil {
		return "", a.branchCommandError(err, r, "git_path_absolute", core.GitExecution)
	}
	path, err := singleValue(r.Stdout)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) || !supportedPath(path) || strings.HasPrefix(path, "--") {
		return "", a.unsupported("git_path_absolute")
	}
	a.feature("git_path_absolute", core.Supported)
	return path, nil
}

func validateReplaceRefs(raw []byte, format string) error {
	if len(raw) == 0 {
		return nil
	}
	if raw[len(raw)-1] != '\n' {
		return parseError("replace_refs_read")
	}
	previous := ""
	for _, line := range bytes.Split(raw[:len(raw)-1], []byte{'\n'}) {
		parts := bytes.Split(line, []byte{0})
		if len(parts) != 3 || len(parts[2]) != 0 {
			return parseError("replace_refs_read")
		}
		ref := string(parts[0])
		if !strings.HasPrefix(ref, "refs/replace/") || !validBranchRef("refs/heads/"+strings.TrimPrefix(ref, "refs/replace/")) || ref <= previous {
			return parseError("replace_refs_read")
		}
		if _, err := parseOID(string(parts[1]), format); err != nil {
			return parseError("replace_refs_read")
		}
		previous = ref
	}
	return nil
}

func (a *Adapter) AheadBehind(ctx context.Context, repo core.RepositoryIdentity, source, target core.CommitID) (core.CommitCounts, error) {
	fail := func(err error) (core.CommitCounts, error) { return core.CommitCounts{}, err }
	if err := validatePair(repo, source, target); err != nil {
		return fail(err)
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return fail(err)
	}
	if err := a.branchSafety(ctx); err != nil {
		return fail(err)
	}
	if err := a.commitObject(ctx, common, source); err != nil {
		return fail(err)
	}
	if source != target {
		if err := a.commitObject(ctx, common, target); err != nil {
			return fail(err)
		}
	}
	if source == target {
		if _, err := a.branchRepository(ctx, repo); err != nil {
			return fail(err)
		}
		if err := ctx.Err(); err != nil {
			return fail(contextError(err))
		}
		return core.CommitCounts{Known: true}, nil
	}
	history, err := a.historyObservation(ctx, repo, common, source, target)
	if err != nil {
		return fail(err)
	}
	counts := core.CommitCounts{Diagnostics: history.Limitations}
	if !history.Shallow && !history.ReplaceRefsPresent && !history.GraftsPresent {
		r, err := a.branchCommand(ctx, common, "rev_list_left_right_count", "-c", "core.commitGraph=false", "rev-list", "--left-right", "--count", string(source)+"..."+string(target))
		if err != nil {
			return fail(a.branchCommandError(err, r, "rev_list_left_right_count", core.GitExecution))
		}
		counts, err = parseCounts(r.Stdout)
		if err != nil {
			return fail(err)
		}
		a.feature("rev_list_left_right_count", core.Supported)
	}
	// Bracket the count directly rather than nesting two independently
	// double-read public InspectHistory calls. All evidence is still re-read.
	final, err := a.historyObservation(ctx, repo, common, source, target)
	if err != nil {
		return fail(err)
	}
	if history.ObservationKey != final.ObservationKey {
		return fail(baError(core.StateChanged, "counts", "history changed during counting"))
	}
	if _, err := a.branchRepository(ctx, repo); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(contextError(err))
	}
	return counts, nil
}

func validatePair(repo core.RepositoryIdentity, source, target core.CommitID) error {
	for _, oid := range []core.CommitID{source, target} {
		if _, err := parseOID(string(oid), repo.ObjectFormat); err != nil {
			return baError(core.InvalidArgument, "commit_pair", "complete nonzero endpoint IDs are required")
		}
	}
	return nil
}
func parseCounts(raw []byte) (core.CommitCounts, error) {
	fail := func() (core.CommitCounts, error) { return core.CommitCounts{}, parseError("rev_list_left_right_count") }
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return fail()
	}
	parts := bytes.Split(raw[:len(raw)-1], []byte{'\t'})
	if len(parts) != 2 {
		return fail()
	}
	var values [2]uint64
	for i, part := range parts {
		if len(part) == 0 {
			return fail()
		}
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return fail()
			}
		}
		value, err := strconv.ParseUint(string(part), 10, 64)
		if err != nil {
			return fail()
		}
		values[i] = value
	}
	return core.CommitCounts{Known: true, Ahead: values[0], Behind: values[1]}, nil
}
