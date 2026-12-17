package fixtures

import (
	"os"
	"path/filepath"
	"testing"
)

type MergeHistory struct {
	Repo           *Repo
	Source, Target string
}

// NewMergeHistory uses real Git operations, not a mocked relationship table.
func NewMergeHistory(t testing.TB, kind string) MergeHistory {
	t.Helper()
	r := NewRepo(t, Options{})
	base := r.OID(t, "HEAD")
	r.Run(t, "switch", "-c", "source")
	file := filepath.Join(r.Root, "feature.txt")
	r.AssertOwned(t, file)
	if err := os.WriteFile(file, []byte("feature\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "add", "feature.txt")
	r.Run(t, "-c", "commit.gpgsign=false", "commit", "-m", "feature")
	source := r.OID(t, "HEAD")
	r.Run(t, "switch", "main")
	switch kind {
	case "equal", "ff":
		r.Run(t, "merge", "--ff-only", "source")
	case "ancestor":
		r.Run(t, "merge", "--ff-only", "source")
		r.CommitEmpty(t, "after")
	case "reverse":
	case "diverged":
		r.CommitEmpty(t, "main diverged")
	case "merge":
		r.CommitEmpty(t, "main diverged")
		r.Run(t, "-c", "commit.gpgsign=false", "merge", "--no-ff", "source", "-m", "merge feature")
	case "squash":
		r.Run(t, "merge", "--squash", "source")
		r.Run(t, "-c", "commit.gpgsign=false", "commit", "-m", "squashed")
	case "revert":
		r.Run(t, "merge", "--ff-only", "source")
		r.Run(t, "-c", "commit.gpgsign=false", "revert", "--no-edit", source)
	case "rebase old", "rebase new":
		r.CommitEmpty(t, "main diverged")
		r.Run(t, "switch", "source")
		r.Run(t, "rebase", "main")
		if kind == "rebase old" {
			r.Run(t, "branch", "old-source", source)
		} else {
			source = r.OID(t, "HEAD")
		}
		r.Run(t, "switch", "main")
		r.Run(t, "merge", "--ff-only", "source")
	case "unrelated":
		r.Run(t, "switch", "--orphan", "other-root")
		r.CommitEmpty(t, "different root")
		r.Run(t, "branch", "target", "HEAD")
	case "cherry-pick":
		r.CommitEmpty(t, "main diverged")
		r.Run(t, "-c", "commit.gpgsign=false", "cherry-pick", source)
	default:
		t.Fatalf("unknown merge fixture %q", kind)
	}
	if kind != "unrelated" {
		r.Run(t, "branch", "target", "HEAD")
	}
	if kind == "rebase old" {
		r.Run(t, "switch", "old-source")
	} else {
		r.Run(t, "switch", "source")
	}
	if kind == "reverse" && r.OID(t, "target") != base {
		t.Fatal("reverse baseline moved")
	}
	return MergeHistory{Repo: r, Source: source, Target: r.OID(t, "target")}
}
