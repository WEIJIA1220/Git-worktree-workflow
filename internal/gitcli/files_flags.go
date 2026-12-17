package gitcli

import (
	"bytes"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func validateFlagPaths(raw []byte, entries map[string]core.TreeEntry, stages []string) error {
	expected := map[string]bool{}
	for path := range entries {
		expected[path] = true
	}
	for _, path := range stages {
		expected[path] = true
	}
	seen := map[string]bool{}
	if len(raw) > 0 {
		for _, record := range bytes.Split(raw[:len(raw)-1], []byte{0}) {
			path := string(record[2:])
			if !expected[path] {
				return parseError("index_flags")
			}
			// An unmerged path legitimately has one flag record for each stage.
			if seen[path] {
				unmerged := false
				for _, p := range stages {
					if p == path {
						unmerged = true
						break
					}
				}
				if !unmerged {
					return parseError("index_flags")
				}
			}
			seen[path] = true
		}
	}
	if len(seen) != len(expected) {
		return parseError("index_flags")
	}
	return nil
}
