package gitcli

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

func objectID(kind string, body []byte, format string) core.CommitID {
	raw := append([]byte(fmt.Sprintf("%s %d\x00", kind, len(body))), body...)
	if format == "sha1" {
		sum := sha1.Sum(raw)
		return core.CommitID(hex.EncodeToString(sum[:]))
	}
	sum := sha256.Sum256(raw)
	return core.CommitID(hex.EncodeToString(sum[:]))
}

// InspectCheckoutObjects validates just the fixed commit's file tree, not all
// repository history. Backup reachability and object readability are separate.
func (a *Adapter) InspectCheckoutObjects(ctx context.Context, repo core.RepositoryIdentity, commit core.CommitID) (core.CheckoutObjects, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultDiscoverTimeout)
	defer cancel()
	fail := func(err error) (core.CheckoutObjects, error) { return core.CheckoutObjects{}, err }
	if err := validatePair(repo, commit, commit); err != nil {
		return fail(err)
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return fail(err)
	}
	if err = a.branchSafety(ctx); err != nil {
		return fail(err)
	}
	r, err := a.branchCommand(ctx, common, "checkout_commit", "cat-file", "commit", string(commit))
	if err != nil {
		return fail(a.branchCommandError(err, r, "checkout_commit", core.ObjectUnavailable))
	}
	if objectID("commit", r.Stdout, repo.ObjectFormat) != commit {
		return fail(baError(core.ObjectUnavailable, "checkout_commit", "commit content hash mismatch"))
	}
	if _, err = canonicalCommitParents(r.Stdout, repo.ObjectFormat); err != nil {
		return fail(err)
	}
	line, _, _ := bytes.Cut(r.Stdout, []byte{'\n'})
	tree := core.CommitID(strings.TrimPrefix(string(line), "tree "))
	facts := core.CheckoutObjects{Commit: commit, RootTree: tree, StorageKind: "LOCAL"}
	objectsPath := filepath.Join(common, "objects")
	if e := localfs.CheckAncestors(objectsPath); e != nil {
		return fail(scanPathError(e))
	}
	if info, e := os.Lstat(objectsPath); e != nil {
		return fail(metadataError(e))
	} else if !info.IsDir() || localfs.Unsupported(info) {
		facts.StorageKind = "EXTERNAL"
	}
	storageKind, storageErr := objectStorageKind(ctx, objectsPath)
	if storageErr != nil {
		return fail(storageErr)
	}
	if storageKind != "LOCAL" {
		facts.StorageKind = "EXTERNAL"
	}
	for _, name := range []string{"alternates", "http-alternates"} {
		if _, e := a.metadataDigest(filepath.Join(objectsPath, "info", name)); e != nil {
			return fail(e)
		}
		raw, e := readLimited(filepath.Join(objectsPath, "info", name), a.outputLimit)
		if e != nil && !os.IsNotExist(e) {
			return fail(metadataError(e))
		}
		if len(raw) != 0 {
			facts.StorageKind = "EXTERNAL"
		}
	}
	r, err = a.branchCommand(ctx, common, "checkout_tree", "ls-tree", "-r", "-t", "-z", "--full-tree", string(commit))
	if err != nil {
		return fail(a.branchCommandError(err, r, "checkout_tree", core.ObjectUnavailable))
	}
	facts.Entries, err = parseTreeEntries(r.Stdout, repo.ObjectFormat)
	if err != nil {
		return fail(err)
	}
	wanted := map[string]string{string(tree): "tree"}
	for _, entry := range facts.Entries {
		if entry.Kind == "commit" {
			continue
		}
		if old, ok := wanted[string(entry.OID)]; ok && old != entry.Kind {
			return fail(parseError("checkout_tree"))
		}
		wanted[string(entry.OID)] = entry.Kind
	}
	facts.Objects, err = a.validateObjects(ctx, common, repo.ObjectFormat, wanted)
	if err != nil {
		return fail(err)
	}
	facts.Transformations, err = a.checkoutTransformations(ctx, common, commit, facts.Entries)
	if err != nil {
		return fail(err)
	}
	if _, err = a.branchRepository(ctx, repo); err != nil {
		return fail(err)
	}
	if err = ctx.Err(); err != nil {
		return fail(contextError(err))
	}
	facts.Checked = true
	return facts, nil
}

func parseTreeEntries(raw []byte, format string) ([]core.TreeEntry, error) {
	if len(raw) == 0 {
		return []core.TreeEntry{}, nil
	}
	if raw[len(raw)-1] != 0 {
		return nil, parseError("checkout_tree")
	}
	var entries []core.TreeEntry
	seen := map[string]bool{}
	for _, record := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
		meta, path, ok := bytes.Cut(record, []byte{'\t'})
		if !ok || !safeGitPath(string(path)) {
			return nil, parseError("checkout_tree")
		}
		parts := strings.Split(string(meta), " ")
		if len(parts) != 3 {
			return nil, parseError("checkout_tree")
		}
		kind := ""
		switch parts[0] {
		case "040000":
			kind = "tree"
		case "100644", "100755", "120000":
			kind = "blob"
		case "160000":
			kind = "commit"
		default:
			return nil, parseError("checkout_tree")
		}
		if parts[1] != kind {
			return nil, parseError("checkout_tree")
		}
		oid, err := parseOID(parts[2], format)
		if err != nil {
			return nil, parseError("checkout_tree")
		}
		key := string(path)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return nil, parseError("checkout_tree")
		}
		seen[key] = true
		entries = append(entries, core.TreeEntry{Path: string(path), Mode: parts[0], Kind: kind, OID: oid})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func safeGitPath(path string) bool {
	if path == "" || !utf8.ValidString(path) || strings.IndexByte(path, 0) >= 0 || strings.HasPrefix(path, "/") || filepath.IsAbs(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return false
		}
		if runtime.GOOS == "windows" && (strings.ContainsAny(part, "\\:<>\"|?*") || strings.TrimRight(part, " .") != part) {
			return false
		}
		if runtime.GOOS == "windows" {
			for _, c := range part {
				if c < 32 {
					return false
				}
			}
			stem, _, _ := strings.Cut(strings.ToUpper(part), ".")
			if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || stem == "GIT~1" {
				return false
			}
			if (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && strings.Contains("123456789¹²³", strings.TrimPrefix(strings.TrimPrefix(stem, "COM"), "LPT")) && len([]rune(stem)) == 4 {
				return false
			}
		}
	}
	return true
}

func (a *Adapter) objectBatch(ctx context.Context, common, kind string, ids []string, check bool) (core.GitCommandResult, error) {
	input := []byte(strings.Join(ids, "\n") + "\n")
	if len(input) > a.outputLimit {
		return core.GitCommandResult{}, baError(core.OutputLimit, kind, "object input exceeds limit")
	}
	flag := "--batch"
	if check {
		flag = "--batch-check"
	}
	r, err := a.run(ctx, invocation{executable: a.executable, directory: a.directory, kind: kind, env: a.env, args: []string{"--no-pager", "--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + common, "-c", "core.commitGraph=false", "-c", "advice.graftFileDeprecated=false", "cat-file", flag}, input: input, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	if err != nil {
		return r, a.branchCommandError(err, r, kind, core.ObjectUnavailable)
	}
	if len(r.Stderr) != 0 {
		return r, baError(core.ObjectUnavailable, kind, "required object readability could not be established")
	}
	return r, nil
}

func (a *Adapter) validateObjects(ctx context.Context, common, format string, wanted map[string]string) ([]core.ObjectFact, error) {
	ids := make([]string, 0, len(wanted))
	for id := range wanted {
		if _, err := parseOID(id, format); err != nil {
			return nil, parseError("checkout_objects")
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil, parseError("checkout_objects")
	}
	r, err := a.objectBatch(ctx, common, "object_sizes", ids, true)
	if err != nil {
		return nil, err
	}
	lines := bytes.Split(r.Stdout, []byte{'\n'})
	if len(lines) != len(ids)+1 || len(lines[len(lines)-1]) != 0 {
		return nil, parseError("object_sizes")
	}
	facts := make([]core.ObjectFact, 0, len(ids))
	for i, id := range ids {
		parts := strings.Split(string(lines[i]), " ")
		if len(parts) == 2 && parts[0] == id && parts[1] == "missing" {
			return nil, baError(core.ObjectUnavailable, "object_sizes", "a checkout object is missing")
		}
		if len(parts) != 3 || parts[0] != id || parts[1] != wanted[id] {
			return nil, parseError("object_sizes")
		}
		size, err := strconv.ParseUint(parts[2], 10, 64)
		if err != nil {
			return nil, parseError("object_sizes")
		}
		if size > uint64(a.outputLimit) || size+uint64(len(id)+64) > uint64(a.outputLimit) {
			return nil, baError(core.OutputLimit, "checkout_objects", "one checkout object exceeds the validation limit")
		}
		facts = append(facts, core.ObjectFact{OID: core.CommitID(id), Kind: parts[1], Size: size})
	}
	for start := 0; start < len(facts); {
		end, used := start, uint64(0)
		for end < len(facts) {
			size := facts[end].Size + uint64(len(facts[end].OID)+64)
			if used+size > uint64(a.outputLimit) {
				break
			}
			used += size
			end++
		}
		if end == start {
			return nil, parseError("checkout_objects")
		}
		r, err = a.objectBatch(ctx, common, "checkout_objects", ids[start:end], false)
		if err != nil {
			return nil, err
		}
		if err = validateObjectBatch(r.Stdout, facts[start:end], format); err != nil {
			return nil, err
		}
		start = end
	}
	return facts, nil
}

func validateObjectBatch(raw []byte, facts []core.ObjectFact, format string) error {
	for _, fact := range facts {
		line, rest, ok := bytes.Cut(raw, []byte{'\n'})
		if !ok {
			return parseError("checkout_objects")
		}
		parts := strings.Split(string(line), " ")
		if len(parts) == 2 && parts[0] == string(fact.OID) && parts[1] == "missing" {
			return baError(core.ObjectUnavailable, "checkout_objects", "a required object disappeared")
		}
		if len(parts) != 3 || parts[0] != string(fact.OID) || parts[1] != fact.Kind {
			return parseError("checkout_objects")
		}
		size, err := strconv.ParseUint(parts[2], 10, 64)
		if err != nil || size != fact.Size || size >= uint64(len(rest)) || rest[int(size)] != '\n' {
			return parseError("checkout_objects")
		}
		if objectID(fact.Kind, rest[:int(size)], format) != fact.OID {
			return baError(core.ObjectUnavailable, "checkout_objects", "checkout object content hash mismatch")
		}
		raw = rest[int(size)+1:]
	}
	if len(raw) != 0 {
		return parseError("checkout_objects")
	}
	return nil
}
