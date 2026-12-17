package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestFinishTargetTransformationsUseTargetContext(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	target := r.AddLinkedWorktree(t, "target", "target")
	cfg := filepath.Join(r.Base, "target.config")
	r.AssertOwned(t, cfg)
	if err := os.WriteFile(cfg, []byte("[core]\n\tautocrlf = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "config", "includeIf.onbranch:target.path", cfg)
	adapter := wmAdapter(t, r)
	ctx := context.Background()
	repo, err := adapter.Discover(ctx, r.Root)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := adapter.InspectCheckoutObjects(ctx, repo.Repository, repo.Current.Head.Commit)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(objects.Transformations, "CHECKOUT_EOL_CONFIGURATION") {
		t.Fatalf("main picked up Target-only configuration: %v", objects.Transformations)
	}
	tree, err := core.NewWorktreeManager(adapter).Inspect(ctx, r.Root, target)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := adapter.InspectTargetTransformations(ctx, repo.Repository, tree.Records[0], objects)
	if err != nil || !slices.Contains(limits, "CHECKOUT_EOL_CONFIGURATION") {
		t.Fatalf("Target-only conversion not detected: %v, %v", limits, err)
	}
}
