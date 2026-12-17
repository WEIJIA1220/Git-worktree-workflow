package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
)

func runVerify(ctx context.Context, args []string, out, diag io.Writer, factory func() (core.WorktreePort, error)) int {
	values := map[string]string{"--repo": "."}
	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		key, value, inline := strings.Cut(args[i], "=")
		if key == "--help" || key == "-h" {
			fmt.Fprintln(out, "Usage: wtg verify --worktree <path> (--target <local-branch> | --target-commit <full-oid>) [--repo <path>]\n"+scopeNotice)
			return 0
		}
		if key != "--repo" && key != "--worktree" && key != "--target" && key != "--target-commit" {
			fmt.Fprintln(diag, "Unsupported option:", display(key))
			return 2
		}
		if seen[key] {
			fmt.Fprintln(diag, "Duplicate option:", display(key))
			return 2
		}
		seen[key] = true
		if !inline {
			i++
			if i == len(args) {
				fmt.Fprintln(diag, "Missing option value:", display(key))
				return 2
			}
			value = args[i]
		}
		if value == "" || strings.IndexByte(value, 0) >= 0 {
			fmt.Fprintln(diag, "Invalid option value:", display(key))
			return 2
		}
		values[key] = value
	}
	if !seen["--worktree"] || seen["--target"] == seen["--target-commit"] {
		fmt.Fprintln(diag, "A worktree and exactly one explicit target are required.")
		return 2
	}
	target := core.RefInput{Kind: core.LocalBranch, Value: values["--target"]}
	if seen["--target-commit"] {
		target = core.RefInput{Kind: core.FullCommit, Value: values["--target-commit"]}
	}
	port, err := factory()
	if err != nil {
		fmt.Fprintln(diag, display(err.Error()))
		return exitFor(safety.Code(err))
	}
	branches, ok := port.(interface {
		core.BranchPort
		core.MergePort
	})
	if !ok {
		fmt.Fprintln(diag, "Merge inspection capabilities are unavailable.")
		return 5
	}
	v := core.NewMergeVerifier(core.NewBranchAnalyzer(core.NewWorktreeManager(port), branches), branches)
	r, err := v.Verify(ctx, values["--repo"], values["--worktree"], target)
	if err != nil {
		fmt.Fprintln(diag, display(err.Error()))
		return exitFor(safety.Code(err))
	}
	fmt.Fprintf(out, "%s\nSource: %s\nTarget: %s\nHistory result: %s\nEvidence: %s\nContent retention: %s\nCommit closure: %s\n", scopeNotice, display(string(r.Analysis.Source.Commit)), display(string(r.Analysis.Target.Commit)), r.Status, r.Evidence, r.ContentRetention, r.CommitClosure)
	return 0
}
