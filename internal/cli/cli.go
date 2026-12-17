// Package cli owns arguments and human-readable output.
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
)

const scopeNotice = "File state was not scanned; cleanup eligibility was not evaluated. 文件状态未扫描；清理资格未评估。"

// Run wires the CLI to the adapter; public exit categories are documented in CLI_CONTRACT.md.
func Run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return run(ctx, args, stdout, stderr, func() (core.WorktreePort, error) { return gitcli.New(gitcli.Options{}) })
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, factory func() (core.WorktreePort, error)) int {
	if newCommand(args) {
		return runStructured(ctx, args, stdout, stderr, factory)
	}
	if len(args) > 0 && args[0] == "verify" {
		return runVerify(ctx, args[1:], stdout, stderr, factory)
	}
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, "Worktree Guardian — local CLI\nUsage: wtg list [--repo <path>] [--json]\n       wtg inspect <worktree-path> [--repo <path>] [--json]\n       wtg verify --worktree <path> --target <local-branch> [--repo <path>] [--json]\n       wtg verify --worktree <path> --target-commit <full-oid> [--repo <path>] [--json]\n       wtg cleanup preview --worktree <path> --target <local-branch> [--repo <path>] [--json]\n       wtg cleanup execute <id> (--dry-run | --confirm <id>) [--repo <path>] [--json]\n       wtg operation <id> [--repo <path>] [--json]\n       wtg restore <id> --confirm <id> [--rebuild-branch] [--repo <path>] [--json]")
		fmt.Fprintln(stdout, scopeNotice)
		fmt.Fprintln(stdout, "       wtg finish preview --worktree <path> --target <local-branch> [--merge-mode ff-only|merge-commit] [--repo <path>] [--json]")
		fmt.Fprintln(stdout, "       wtg finish execute <id> --confirm <id> [--repo <path>] [--json]")
		return 0
	}
	command := args[0]
	if command != "list" && command != "inspect" {
		fmt.Fprintln(stderr, "Unsupported command or option:", display(command))
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository entry path (defaults to current directory)")
	flags.Usage = func() {
		fmt.Fprintf(stdout, "Usage: wtg %s ", command)
		if command == "inspect" {
			fmt.Fprint(stdout, "<worktree-path> ")
		}
		fmt.Fprintln(stdout, "[--repo <path>]")
		fmt.Fprintln(stdout, scopeNotice)
	}
	// The supported --repo option may appear before or after the positional path.
	// Pass only known flag names to flag; untrusted names are escaped in errors.
	var options, paths []string
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			paths = append(paths, args[i+1:]...)
			i = len(args)
		case arg == "--repo":
			if i+1 == len(args) {
				fmt.Fprintln(stderr, "--repo requires a path")
				return 2
			}
			i++
			options = append(options, "--repo", args[i])
		case strings.HasPrefix(arg, "--repo="):
			options = append(options, arg)
		case arg == "--help" || arg == "-h":
			flags.Usage()
			return 0
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintln(stderr, "Unsupported option:", display(arg))
			return 2
		default:
			paths = append(paths, arg)
		}
	}
	if err := flags.Parse(options); err != nil {
		return 2
	}
	if *repo == "" || strings.IndexByte(*repo, 0) >= 0 || command == "list" && len(paths) != 0 || command == "inspect" && len(paths) != 1 {
		fmt.Fprintln(stderr, "Invalid arguments; use --help for command usage.")
		return 2
	}
	port, err := factory()
	if err != nil {
		fmt.Fprintln(stderr, display(err.Error()))
		return exitFor(safety.Code(err))
	}
	manager := core.NewWorktreeManager(port)
	var result core.WorktreeList
	if command == "list" {
		result, err = manager.List(ctx, *repo)
	} else {
		result, err = manager.Inspect(ctx, *repo, paths[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, display(err.Error()))
		return exitFor(safety.Code(err))
	}
	fmt.Fprintln(stdout, scopeNotice)
	if command == "list" {
		fmt.Fprintln(stdout, "List observes registrations and local associations; full Ref/object inspection was not performed. Use inspect for full metadata verification.")
	}
	fmt.Fprintf(stdout, "Common Git directory: %s\n", display(result.Repository.CommonGitDir.Absolute))
	for _, record := range result.Records {
		printWorktree(stdout, record, command == "inspect")
	}
	for _, diagnostic := range result.Diagnostics {
		fmt.Fprintf(stderr, "%s (%s)\n", display(diagnostic.Kind), display(diagnostic.Message))
	}
	for _, record := range result.Records {
		for _, diagnostic := range record.Diagnostics {
			fmt.Fprintf(stderr, "%s: %s (%s)\n", display(record.RegisteredPath), display(diagnostic.Kind), display(diagnostic.Message))
		}
	}
	return 0
}
