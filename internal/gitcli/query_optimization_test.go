package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestCommonRepositoryFactsOutput(t *testing.T) {
	for _, stage := range []string{"discover_common", "worktree_scope"} {
		for _, tt := range []struct {
			name, output, wantFormat, wantError string
			wantBare                            bool
		}{
			{name: "normal", output: "false\nsha1\n", wantFormat: "sha1"},
			{name: "bare_sha256", output: "true\nsha256\n", wantFormat: "sha256", wantBare: true},
			{name: "empty", wantError: core.OutputParse},
			{name: "missing_format", output: "false\n", wantError: core.OutputParse},
			{name: "missing_terminator", output: "false\nsha1", wantError: core.OutputParse},
			{name: "extra_line", output: "false\nsha1\nextra\n", wantError: core.OutputParse},
			{name: "bad_bool", output: "FALSE\nsha1\n", wantError: core.OutputParse},
			{name: "bad_format", output: "false\nsha512\n", wantError: core.OutputParse},
			{name: "crlf", output: "false\r\nsha1\r\n", wantError: core.OutputParse},
			{name: "nul", output: "false\nsha1\x00\n", wantError: core.OutputParse},
			{name: "option_echo", output: "false\n--show-object-format\n", wantError: core.UnsupportedCapability},
		} {
			t.Run(stage+"/"+tt.name, func(t *testing.T) {
				common := filepath.Join(t.TempDir(), "metadata with spaces 空间")
				a := &Adapter{features: map[string]core.CapabilityState{"bare_detection": core.Unverified, "show_object_format": core.Unverified}}
				calls := 0
				a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
					calls++
					if in.kind != stage || !reflect.DeepEqual(in.args, []string{"--no-pager", "--git-dir=" + common, "rev-parse", "--is-bare-repository", "--show-object-format"}) {
						t.Fatalf("unexpected combined invocation: %+v", in)
					}
					code := 0
					return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte(tt.output)}, nil
				}
				bare, format, err := a.commonRepositoryFacts(context.Background(), common, common, stage)
				if tt.wantError != "" {
					assertKind(t, err, tt.wantError)
					for _, key := range []string{"bare_detection", "show_object_format"} {
						if a.features[key] != core.Unverified {
							t.Fatal("incomplete combined output changed a single capability", key, a.features)
						}
					}
				} else {
					if err != nil || bare != tt.wantBare || format != tt.wantFormat {
						t.Fatal(bare, format, err)
					}
					for _, key := range []string{"bare_detection", "show_object_format"} {
						if a.features[key] != core.Supported {
							t.Fatal("valid combined output did not verify both facts", key)
						}
					}
				}
				if calls != 1 {
					t.Fatal("combined facts unexpectedly retried", calls)
				}
			})
		}
	}
}

func TestCommonRepositoryFactsFailurePriority(t *testing.T) {
	for _, initial := range []core.CapabilityState{core.Unverified, core.Supported} {
		for _, kind := range []string{core.GitExecution, core.GitUnavailable, core.Timeout, core.Canceled, core.OutputLimit, core.PermissionDenied} {
			t.Run(string(initial)+"/"+kind, func(t *testing.T) {
				a := &Adapter{features: map[string]core.CapabilityState{"bare_detection": initial, "show_object_format": initial}}
				a.run = func(_ context.Context, _ invocation) (core.GitCommandResult, error) {
					result, err := commandFailure(kind, 129)
					// Even plausible partial output cannot overrule a Runner failure.
					result.Stdout = []byte("false\nsha1\n")
					return result, err
				}
				_, _, err := a.commonRepositoryFacts(context.Background(), "", "", "discover_common")
				want := kind
				if kind == core.GitExecution {
					want = core.UnsupportedCapability
				}
				assertKind(t, err, want)
				if a.features["bare_detection"] != initial || a.features["show_object_format"] != initial {
					t.Fatal("combined failure was attributed to an individual capability", a.features)
				}
			})
		}
	}
	for _, code := range []int{1, 128} {
		a := &Adapter{features: map[string]core.CapabilityState{}}
		a.run = func(_ context.Context, _ invocation) (core.GitCommandResult, error) {
			return commandFailure(core.GitExecution, code)
		}
		_, _, err := a.commonRepositoryFacts(context.Background(), "", "", "worktree_scope")
		assertKind(t, err, core.GitExecution)
	}
}

func TestCommonRepositoryFactsCapabilitiesCopy(t *testing.T) {
	a := &Adapter{features: map[string]core.CapabilityState{"bare_detection": core.Unverified, "show_object_format": core.Unverified}}
	a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
		code := 0
		output := "false\nsha1\n"
		if in.kind == "version" {
			output = "git version fixture\n"
		}
		return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte(output)}, nil
	}
	before, err := a.Capabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.commonRepositoryFacts(context.Background(), "", "", "discover_common"); err != nil {
		t.Fatal(err)
	}
	if before.Features["show_object_format"] != core.Unverified {
		t.Fatal("existing capability snapshot changed")
	}
	after, err := a.Capabilities(context.Background())
	if err != nil || after.Features["show_object_format"] != core.Supported {
		t.Fatal(after, err)
	}
	after.Features["show_object_format"] = core.Unsupported
	again, err := a.Capabilities(context.Background())
	if err != nil || again.Features["show_object_format"] != core.Supported {
		t.Fatal("snapshot escaped by alias", again, err)
	}
}

func TestDiscoveryFinalPathQueryKeepsUnambiguousEvidence(t *testing.T) {
	root := t.TempDir()
	gitdir, top, common := filepath.Join(root, "admin"), filepath.Join(root, "worktree"), filepath.Join(root, "common")
	for _, tc := range []struct {
		name, suffix, malformed string
		limit                   int
		wantKinds               []string
		wantError               string
	}{
		{name: "ordinary", wantKinds: []string{"discover_paths"}},
		{name: "ambiguous output", malformed: "\nextra", wantKinds: []string{"discover_paths"}, wantError: core.OutputParse},
		{name: "newline path", suffix: "\nname", wantKinds: []string{"absolute_git_dir", "rev_parse", "path_format_absolute"}},
		{name: "output limit", limit: len(gitdir) + len(top) + len(common) + 2, wantKinds: []string{"absolute_git_dir", "rev_parse", "path_format_absolute"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limit := tc.limit
			if limit == 0 {
				limit = DefaultOutputLimit
			}
			path := gitdir + tc.suffix
			var kinds []string
			a := &Adapter{outputLimit: limit, features: map[string]core.CapabilityState{}}
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				kinds = append(kinds, in.kind)
				var output string
				switch in.kind {
				case "discover_paths":
					want := []string{"--no-pager", "rev-parse", "--absolute-git-dir", "--show-toplevel", "--path-format=absolute", "--git-common-dir"}
					if !reflect.DeepEqual(in.args, want) {
						t.Fatalf("path evidence query was incomplete: %v", in.args)
					}
					output = path + "\n" + top + "\n" + common + tc.malformed + "\n"
				case "absolute_git_dir":
					output = path + "\n"
				case "rev_parse":
					output = top + "\n"
				case "path_format_absolute":
					output = common + "\n"
				default:
					t.Fatalf("unexpected query: %s", in.kind)
				}
				return core.GitCommandResult{Stdout: []byte(output)}, nil
			}
			equal, err := a.recheckDiscoveryPaths(t.Context(), root, path, top, common)
			if tc.wantError == "" {
				if err != nil || !equal {
					t.Fatalf("path evidence was lost: %v, %v", equal, err)
				}
			} else {
				assertKind(t, err, tc.wantError)
				if equal {
					t.Fatal("ambiguous evidence was accepted")
				}
			}
			if !reflect.DeepEqual(kinds, tc.wantKinds) {
				t.Fatalf("unexpected path observation sequence: %v", kinds)
			}
		})
	}
}

func TestDiscoverLocalRefValidationDoesNotCacheFacts(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	original := a.run
	counts := map[string]int{}
	validations := 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		counts[in.kind]++
		if len(in.args) > 1 && in.args[1] == "check-ref-format" {
			validations++
		}
		return original(ctx, in)
	}
	for iteration := 0; iteration < 2; iteration++ {
		counts = map[string]int{}
		validations = 0
		if _, err := a.Discover(context.Background(), r.Root); err != nil {
			t.Fatal(err)
		}
		if validations != 1 || counts["ref_exists"] != 2 || counts["head_object"] != 2 || counts["head_ref"] != 3 {
			t.Fatal("syntax proof reuse hid a live HEAD/ref/object read", iteration, validations, counts)
		}
		if counts["version"] != 1 || counts["discover_common"] != 1 || counts["bare_detection"] != 1 {
			t.Fatal("query scope or version freshness changed", iteration, counts)
		}
	}
}

func TestDiscoverChangedRefIsRevalidated(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	r.Run(t, "branch", "other", "HEAD")
	a := wmAdapter(t, r)
	original := a.run
	validations, objects := 0, 0
	headPath := filepath.Join(r.Root, ".git", "HEAD")
	r.AssertOwned(t, headPath)
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if len(in.args) > 1 && in.args[1] == "check-ref-format" {
			validations++
		}
		result, err := original(ctx, in)
		if in.kind == "head_object" && err == nil {
			objects++
			if objects == 1 {
				if err := os.WriteFile(headPath, []byte("ref: refs/heads/other\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return result, err
	}
	_, err := a.Discover(context.Background(), r.Root)
	assertKind(t, err, core.StateChanged)
	if validations != 2 || objects != 2 {
		t.Fatal("changed HEAD skipped validation or object read", validations, objects)
	}
}

func TestDiscoverRefValidationCachesSuccessOnly(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	original := a.run
	checks := 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if len(in.args) > 1 && in.args[1] == "check-ref-format" {
			checks++
		}
		return original(ctx, in)
	}
	validated := map[string]bool{}
	gitdir := filepath.Join(r.Root, ".git")
	if _, _, err := a.headWithRefValidation(context.Background(), r.Root, gitdir, "sha1", validated); err != nil {
		t.Fatal(err)
	}
	headPath := filepath.Join(gitdir, "HEAD")
	r.AssertOwned(t, headPath)
	if err := os.WriteFile(headPath, []byte("ref: refs/heads/bad..name\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, _, err := a.headWithRefValidation(context.Background(), r.Root, gitdir, "sha1", validated)
		assertKind(t, err, core.OutputParse)
	}
	if checks != 3 || validated["refs/heads/bad..name"] {
		t.Fatal("failed or different ref reused successful validation", checks, validated)
	}
}

func TestDiscoverRefValidationPreservesRunnerFailures(t *testing.T) {
	for _, kind := range []string{core.Timeout, core.Canceled, core.OutputLimit, core.PermissionDenied, core.GitUnavailable} {
		t.Run(kind, func(t *testing.T) {
			gitdir := t.TempDir()
			if err := os.WriteFile(filepath.Join(gitdir, "HEAD"), []byte("ref: refs/heads/main\n"), 0600); err != nil {
				t.Fatal(err)
			}
			a := &Adapter{outputLimit: 1 << 20, features: map[string]core.CapabilityState{"no_lazy_fetch": core.Supported}}
			checks, exists, objects := 0, 0, 0
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				code := 0
				result := core.GitCommandResult{Started: true, ExitCode: &code}
				switch {
				case len(in.args) > 1 && in.args[1] == "check-ref-format":
					checks++
					if checks == 1 {
						return commandFailure(kind, 129)
					}
				case in.kind == "ref_exists":
					exists++
				case in.kind == "head_ref":
					result.Stdout = []byte(strings.Repeat("a", 40) + "\n")
				case in.kind == "head_object":
					objects++
					result.Stdout = []byte("commit\n")
				default:
					t.Fatalf("unexpected HEAD command: %+v", in)
				}
				return result, nil
			}
			validated := map[string]bool{}
			_, _, err := a.headWithRefValidation(context.Background(), gitdir, gitdir, "sha1", validated)
			assertKind(t, err, kind)
			if validated["refs/heads/main"] {
				t.Fatal("failed validation was cached")
			}
			for i := 0; i < 2; i++ {
				if _, _, err := a.headWithRefValidation(context.Background(), gitdir, gitdir, "sha1", validated); err != nil {
					t.Fatal(err)
				}
			}
			if checks != 2 || exists != 2 || objects != 2 {
				t.Fatal("success proof reuse skipped mutable facts", checks, exists, objects)
			}
		})
	}
}

func TestCommonFactsDiscoveryLayouts(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options fixtures.Options
		linked  bool
	}{
		{name: "main"},
		{name: "linked", linked: true},
		{name: "separate", options: fixtures.Options{SeparateGitDir: true}},
		{name: "sha256", options: fixtures.Options{ObjectFormat: "sha256"}},
		{name: "bare_common_worktree_config", options: fixtures.Options{Bare: true}, linked: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fixtures.NewRepo(t, tt.options)
			entry := r.Root
			if tt.linked {
				entry = r.AddLinkedWorktree(t, "feature", "linked 空间")
			}
			if tt.options.Bare {
				r.Run(t, "config", "extensions.worktreeConfig", "true")
				r.Run(t, "config", "--worktree", "core.bare", "true")
				r.Run(t, "-C", entry, "config", "--worktree", "core.bare", "false")
				if strings.TrimSpace(string(r.Run(t, "-C", entry, "rev-parse", "--is-bare-repository"))) != "false" ||
					strings.TrimSpace(string(r.Run(t, "--git-dir="+r.Root, "rev-parse", "--is-bare-repository"))) != "true" {
					t.Fatal("fixture did not separate entry and common bare facts")
				}
			}
			a := wmAdapter(t, r)
			result, err := a.Discover(context.Background(), entry)
			if err != nil {
				t.Fatal(err)
			}
			wantFormat, wantKind := "sha1", "NORMAL"
			if tt.options.ObjectFormat != "" {
				wantFormat = tt.options.ObjectFormat
			}
			if tt.options.Bare {
				wantKind = "BARE_COMMON"
			}
			if result.Repository.ObjectFormat != wantFormat || result.Repository.CommonRepositoryKind != wantKind {
				t.Fatal("common facts lost layout evidence", result.Repository)
			}
			if tt.options.Bare {
				_, err := a.ListWorktrees(context.Background(), result.Repository)
				assertKind(t, err, core.UnsupportedLayout)
				_, err = a.Discover(context.Background(), r.Root)
				assertKind(t, err, core.UnsupportedBare)
			} else {
				if _, err := a.ListWorktrees(context.Background(), result.Repository); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestDiscoverDirectBareRejectsBeforeCombinedFacts(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{Bare: true, NoInitialCommit: true})
	a := wmAdapter(t, r)
	original := a.run
	bareCalls := 0
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		if in.kind == "discover_common" || in.kind == "rev_parse" {
			t.Fatalf("direct bare reached common facts or top-level query: %+v", in)
		}
		if in.kind == "bare_detection" {
			bareCalls++
		}
		return original(ctx, in)
	}
	_, err := a.Discover(context.Background(), r.Root)
	assertKind(t, err, core.UnsupportedBare)
	if bareCalls != 1 {
		t.Fatal("direct bare did not use the entry bare check", bareCalls)
	}
}

func TestKnownBareCommonPreservesScopeFailure(t *testing.T) {
	common := t.TempDir()
	repo := core.RepositoryIdentity{
		CommonGitDir:         core.PathEvidence{Absolute: common, AbsoluteState: "AVAILABLE"},
		CommonDirIdentity:    directoryIdentity(common),
		CommonRepositoryKind: "BARE_COMMON",
		ObjectFormat:         "sha1",
	}
	for _, kind := range []string{core.GitExecution, core.GitUnavailable, core.Timeout, core.Canceled, core.OutputLimit, core.PermissionDenied} {
		t.Run(kind, func(t *testing.T) {
			a := &Adapter{features: map[string]core.CapabilityState{}}
			calls := 0
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				calls++
				if in.kind != "bare_detection" || !reflect.DeepEqual(in.args, []string{"--no-pager", "--git-dir=" + common, "rev-parse", "--is-bare-repository"}) {
					t.Fatalf("known bare-common used combined or unrelated query: %+v", in)
				}
				return commandFailure(kind, 128)
			}
			scope, err := a.repositoryScope(context.Background(), repo)
			assertKind(t, err, kind)
			if scope != "" || calls != 1 {
				t.Fatal("scope failure returned success or retried", scope, calls)
			}
		})
	}
}

func TestRefValidationRejectsUnexpectedSuccessOutput(t *testing.T) {
	a := &Adapter{}
	checks := 0
	a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
		checks++
		if !reflect.DeepEqual(in.args, []string{"--no-pager", "check-ref-format", "refs/heads/main"}) {
			t.Fatalf("unexpected ref validation query: %+v", in)
		}
		code := 0
		return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte("unexpected\n")}, nil
	}
	validated := map[string]bool{}
	for i := 0; i < 2; i++ {
		ref, err := a.headReferenceWithValidation(context.Background(), "", "ref: refs/heads/main", validated)
		assertKind(t, err, core.OutputParse)
		if ref != "" || len(validated) != 0 {
			t.Fatal("malformed success output created a syntax proof", ref, validated)
		}
	}
	if checks != 2 {
		t.Fatal("failed output was cached", checks)
	}
}

func TestNormalScopeCombinedErrorPriority(t *testing.T) {
	common := t.TempDir()
	repo := core.RepositoryIdentity{CommonGitDir: core.PathEvidence{Absolute: common, AbsoluteState: "AVAILABLE"}, CommonDirIdentity: directoryIdentity(common), CommonRepositoryKind: "NORMAL", ObjectFormat: "sha1"}
	for _, tt := range []struct{ name, output, failure, want string }{
		{"damaged format", "true\ninvalid\n", "", core.OutputParse},
		{"valid bare", "true\nsha1\n", "", core.UnsupportedLayout},
		{"runner failure", "true\nsha1\n", core.GitExecution, core.GitExecution},
		{"timeout", "true\ninvalid\n", core.Timeout, core.Timeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := &Adapter{features: map[string]core.CapabilityState{"bare_detection": core.Unverified, "show_object_format": core.Unverified}}
			calls := 0
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				calls++
				if in.kind != "worktree_scope" {
					t.Fatal("unexpected command", in)
				}
				code := 0
				result := core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte(tt.output)}
				if tt.failure != "" {
					failed, err := commandFailure(tt.failure, 128)
					failed.Stdout = result.Stdout
					return failed, err
				}
				return result, nil
			}
			scope, err := a.repositoryScope(context.Background(), repo)
			assertKind(t, err, tt.want)
			var ge *core.GitError
			if tt.failure == "" && (!errors.As(err, &ge) || ge.Stage != "worktree_scope") {
				t.Fatal("scope parse/layout stage lost", err)
			}
			if scope != "" || calls != 1 {
				t.Fatal("failed scope returned evidence or retried", scope, calls)
			}
			wantState := core.Unverified
			if tt.name == "valid bare" {
				wantState = core.Supported
			}
			if a.features["bare_detection"] != wantState || a.features["show_object_format"] != wantState {
				t.Fatal("incomplete output upgraded facts", a.features)
			}
		})
	}
}

func TestCapabilitiesNeverCachesVersion(t *testing.T) {
	a := &Adapter{features: map[string]core.CapabilityState{}}
	calls := 0
	expected := &core.GitError{Kind: core.GitUnavailable, Stage: "version"}
	a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
		calls++
		if !reflect.DeepEqual(in.args, []string{"--no-pager", "--version"}) {
			t.Fatal("unexpected version command", in)
		}
		if calls == 3 {
			return core.GitCommandResult{}, expected
		}
		version := "git version first\n"
		if calls == 2 {
			version = "git version second\n"
		}
		return core.GitCommandResult{Stdout: []byte(version)}, nil
	}
	for _, want := range []string{"git version first", "git version second"} {
		result, err := a.Capabilities(context.Background())
		if err != nil || result.Version != want {
			t.Fatal("version was reused", result, err)
		}
	}
	result, err := a.Capabilities(context.Background())
	if !errors.Is(err, expected) || result.Version != "" || calls != 3 {
		t.Fatal("old capability success hid version error", result, calls, err)
	}
}

func TestBranchSafetyCacheKeepsObjectFlags(t *testing.T) {
	for _, failure := range []string{"", core.GitExecution, core.Timeout} {
		for _, exit := range []int{128, 129} {
			t.Run(failure+strconv.Itoa(exit), func(t *testing.T) {
				a := &Adapter{features: map[string]core.CapabilityState{}}
				probes, objects := 0, 0
				a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
					if in.kind == "no_lazy_fetch" || in.kind == "no_replace_objects" {
						probes++
						return core.GitCommandResult{Stdout: []byte("git version fixture\n")}, nil
					}
					objects++
					if !reflect.DeepEqual(in.args, []string{"--no-pager", "--no-lazy-fetch", "--no-replace-objects", "--git-dir=common", "-c", "advice.graftFileDeprecated=false", "cat-file", "-t", strings.Repeat("1", 40)}) {
						t.Fatal("cached capability dropped object safety flags", in)
					}
					if objects == 2 && failure != "" {
						return commandFailure(failure, exit)
					}
					return core.GitCommandResult{Stdout: []byte("commit\n")}, nil
				}
				for iteration := 0; iteration < 2; iteration++ {
					if err := a.branchSafety(context.Background()); err != nil {
						t.Fatal(err)
					}
					err := a.commitObject(context.Background(), "common", core.CommitID(strings.Repeat("1", 40)))
					if iteration == 1 && failure != "" {
						want := failure
						if failure == core.GitExecution {
							want = core.ObjectUnavailable
							if exit == 129 {
								want = core.UnsupportedCapability
							}
						}
						assertKind(t, err, want)
					} else if err != nil {
						t.Fatal(err)
					}
				}
				if probes != 2 || objects != 2 {
					t.Fatal("capability cached version or retried object without flags", probes, objects)
				}
			})
		}
	}
}

func TestHeadSafetyCacheDoesNotCacheObject(t *testing.T) {
	for _, failure := range []string{"", core.GitExecution, core.Timeout} {
		t.Run(failure, func(t *testing.T) {
			dir := t.TempDir()
			oid := strings.Repeat("1", 40)
			if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(oid+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			a := &Adapter{outputLimit: 1 << 20, features: map[string]core.CapabilityState{}}
			probes, objects := 0, 0
			a.run = func(_ context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == "no_lazy_fetch" {
					probes++
					return core.GitCommandResult{Stdout: []byte("git version fixture\n")}, nil
				}
				objects++
				if !reflect.DeepEqual(in.args, []string{"--no-pager", "--no-lazy-fetch", "cat-file", "-t", oid}) {
					t.Fatal("HEAD object lookup dropped safety flag", in)
				}
				if objects == 2 && failure != "" {
					return commandFailure(failure, 128)
				}
				return core.GitCommandResult{Stdout: []byte("commit\n")}, nil
			}
			for iteration := 0; iteration < 2; iteration++ {
				state, _, err := a.head(context.Background(), dir, dir, "sha1")
				if iteration == 1 && failure != "" {
					want := failure
					if failure == core.GitExecution {
						want = core.ObjectUnavailable
					}
					assertKind(t, err, want)
					if state.Commit != "" {
						t.Fatal("failed object lookup reused an old OID", state)
					}
				} else if err != nil || state.Commit != core.CommitID(oid) {
					t.Fatal(state, err)
				}
			}
			if probes != 1 || objects != 2 {
				t.Fatal("object read cached or retried", probes, objects)
			}
		})
	}
}
