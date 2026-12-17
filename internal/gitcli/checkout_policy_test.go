package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestCheckoutTransformationsAreFacts(t *testing.T) {
	for _, attribute := range []string{"text eol=crlf", "ident", "working-tree-encoding=UTF-16LE", "filter=custom", "crlf", "-text", "ident=unset", "working-tree-encoding=unset", "ident=unspecified"} {
		t.Run(attribute, func(t *testing.T) {
			r := fixtures.NewRepo(t, fixtures.Options{})
			r.Run(t, "config", "core.autocrlf", "false")
			if err := os.WriteFile(filepath.Join(r.Root, "file.txt"), []byte("$Id$\n"), 0600); err != nil {
				t.Fatal(err)
			}
			r.Run(t, "add", "file.txt")
			r.CommitEmpty(t, "file baseline")
			blob := r.OID(t, "HEAD:file.txt")
			// Write attributes straight to the object/index, never execute a transform or filter.
			attributePath := filepath.Join(r.Base, "raw-attributes")
			if err := os.WriteFile(attributePath, []byte("file.txt "+attribute+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			attrs := strings.TrimSpace(string(r.Run(t, "hash-object", "--no-filters", "-w", "--", attributePath)))
			r.Run(t, "update-index", "--add", "--cacheinfo", "100644,"+attrs+",.gitattributes")
			r.CommitEmpty(t, "attributes")
			a := wmAdapter(t, r)
			d, err := a.Discover(context.Background(), r.Root)
			if err != nil {
				t.Fatal(err)
			}
			facts, err := a.InspectCheckoutObjects(context.Background(), d.Repository, d.Current.Head.Commit)
			if err != nil {
				t.Fatal(err)
			}
			if len(facts.Transformations) == 0 {
				t.Fatal("active transform missed", attribute)
			}
			if r.OID(t, "HEAD:file.txt") != blob {
				t.Fatal("query changed blob")
			}
		})
	}
}

func TestCheckoutAutocrlfAndMalformedAttributeOutput(t *testing.T) {
	r, a, repo, head, _ := checkoutFixture(t, "sha1")
	r.Run(t, "config", "core.autocrlf", "true")
	facts, err := a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
	if err != nil || len(facts.Transformations) == 0 {
		t.Fatal(facts.Transformations, err)
	}
	original := a.run
	a.run = func(ctx context.Context, i invocation) (core.GitCommandResult, error) {
		r, err := original(ctx, i)
		if i.kind == "checkout_attributes" && err == nil {
			r.Stdout = []byte("tracked\x00text\x00unspecified\x00")
		}
		return r, err
	}
	_, err = a.InspectCheckoutObjects(context.Background(), repo, core.CommitID(head))
	assertKind(t, err, core.OutputParse)
}
