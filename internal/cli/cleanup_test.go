package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestCleanupExecuteArguments(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"cleanup", "execute", id, "--confirm", strings.Repeat("b", 32), "--json"}, 3},
		{[]string{"cleanup", "execute", id, "--force", "--json"}, 2},
		{[]string{"cleanup", "execute", "../bad", "--json"}, 2},
		{[]string{"cleanup", "execute", "--json"}, 2},
		{[]string{"cleanup", "execute", id, "--dry-run", "--dry-run", "--json"}, 2},
		{[]string{"restore", id, "--confirm", strings.Repeat("b", 32), "--json"}, 3},
		{[]string{"restore", id, "--force", "--json"}, 2},
		{[]string{"restore", id, "--rebuild-branch", "--rebuild-branch", "--json"}, 2},
	} {
		var out, diag bytes.Buffer
		called := false
		code := run(context.Background(), tt.args, &out, &diag, func() (core.WorktreePort, error) { called = true; return nil, nil })
		if code != tt.code || called || !json.Valid(out.Bytes()) {
			t.Fatal(tt, code, called, out.String(), diag.String())
		}
	}
}
