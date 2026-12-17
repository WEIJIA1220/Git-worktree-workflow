package safety

import (
	"context"
	"reflect"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestMetadataFenceUnchanged(t *testing.T) {
	r, e, path := previewFixture(t)
	s, err := e.Observe(context.Background(), r.Root, path, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err = e.MetadataFence(context.Background(), s); err != nil {
		inspected, inspectErr := core.NewWorktreeManager(e.Port).Inspect(context.Background(), path, path)
		if inspectErr == nil && len(inspected.Records) == 1 {
			w := inspected.Records[0]
			w.IsCurrent = nil
			w.Path.Raw = w.Path.Absolute
			w.GitDir.Raw = w.GitDir.Absolute
			w.CommonGitDir.Raw = w.CommonGitDir.Absolute
			a, b := reflect.ValueOf(s.Worktree), reflect.ValueOf(w)
			for i := 0; i < a.NumField(); i++ {
				if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
					t.Logf("changed worktree field %s: before=%+v after=%+v", a.Type().Field(i).Name, a.Field(i).Interface(), b.Field(i).Interface())
				}
			}
		}
		listed, listErr := core.NewWorktreeManager(e.Port).List(context.Background(), path)
		t.Log("expected checkouts", s.SourceCheckouts, s.TargetCheckouts, "listed", listed.Records, "listing error", listErr)
		t.Fatal("unchanged metadata fence refused", err)
	}
}
