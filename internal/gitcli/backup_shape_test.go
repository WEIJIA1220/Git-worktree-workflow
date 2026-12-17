package gitcli

import (
	"context"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBackupDirectRefRequired(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a := wmAdapter(t, r)
	d, err := a.Discover(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"symbolic", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			id := strings.Repeat("c", 32)
			if kind == "dangling" {
				id = strings.Repeat("d", 32)
			}
			ref := "refs/wtg/backup/" + id
			target := "refs/heads/main"
			if kind == "dangling" {
				target = "refs/heads/missing"
			}
			r.Run(t, "symbolic-ref", ref, target)
			if _, err = a.ReadBackup(context.Background(), d.Repository, id); err == nil {
				t.Fatal("symbolic backup accepted")
			}
			if err = a.CreateBackup(context.Background(), d.Repository, id, d.Current.Head.Commit); err == nil {
				t.Fatal("existing symbolic ref overwritten")
			}
			if got := strings.TrimSuffix(string(r.Run(t, "symbolic-ref", ref)), "\n"); got != target {
				t.Fatal(got)
			}
		})
	}
}
