package main

import (
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/cli"
	"os"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
