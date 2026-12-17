package gitcli

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestCommitBatchParser(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			n := 40
			if format == "sha256" {
				n = 64
			}
			body := []byte("tree " + strings.Repeat("1", n) + "\nauthor Fixture <f@example.invalid> 1 +0000\ncommitter Fixture <f@example.invalid> 1 +0000\n\nmessage\n")
			obj := append([]byte(fmt.Sprintf("commit %d\x00", len(body))), body...)
			id := ""
			if format == "sha1" {
				sum := sha1.Sum(obj)
				id = hex.EncodeToString(sum[:])
			} else {
				sum := sha256.Sum256(obj)
				id = hex.EncodeToString(sum[:])
			}
			valid := []byte(fmt.Sprintf("%s commit %d\n%s\n", id, len(body), body))
			ids := []string{id}
			graph := map[string][]string{id: nil}
			if err := verifyCommitBatch(valid, ids, graph, format); err != nil {
				t.Fatal(err)
			}
			if parsed, err := parentsFromBatch(valid, ids, format); err != nil || len(parsed) != 1 || len(parsed[id]) != 0 {
				t.Fatal(parsed, err)
			}
			for _, tc := range []struct {
				name string
				raw  []byte
				kind string
			}{
				{"no header", nil, core.OutputParse}, {"missing", []byte(id + " missing\n"), core.ObjectUnavailable},
				{"wrong id", bytes.Replace(valid, []byte(id), []byte(strings.Repeat("2", n)), 1), core.OutputParse},
				{"non commit", bytes.Replace(valid, []byte(" commit "), []byte(" blob "), 1), core.OutputParse},
				{"negative size", []byte(id + " commit -1\n"), core.OutputParse}, {"size syntax", []byte(id + " commit nope\n"), core.OutputParse},
				{"size overflow", []byte(id + " commit 999999999999999999999999\n"), core.OutputParse},
				{"truncated body", valid[:len(valid)-2], core.OutputParse}, {"trailing bytes", append(append([]byte(nil), valid...), 'x'), core.OutputParse},
				{"hash mismatch", bytes.Replace(valid, []byte("message"), []byte("changed"), 1), core.ObjectUnavailable},
			} {
				t.Run(tc.name, func(t *testing.T) { assertKind(t, verifyCommitBatch(tc.raw, ids, graph, format), tc.kind) })
				t.Run("parent path "+tc.name, func(t *testing.T) { _, err := parentsFromBatch(tc.raw, ids, format); assertKind(t, err, tc.kind) })
			}
			assertKind(t, verifyCommitBatch(valid, ids, map[string][]string{id: {strings.Repeat("3", n)}}, format), core.ObjectUnavailable)
		})
	}
}

func TestProcessBatchInputBoundaries(t *testing.T) {
	for _, input := range [][]byte{nil, []byte("one\ntwo\n"), []byte("space Unicode 空间\x00raw bytes")} {
		in := testInvocation(t, "stdin")
		in.input = input
		r, err := runProcess(context.Background(), in)
		if err != nil || !bytes.Equal(r.Stdout, input) {
			t.Fatal(r, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	in := testInvocation(t, "stdin")
	in.input = bytes.Repeat([]byte("x"), 1<<20)
	_, err := runProcess(ctx, in)
	assertKind(t, err, core.Canceled)
	in = testInvocation(t, "sleep")
	in.input = []byte("input must not prevent timeout")
	in.timeout = 100 * time.Millisecond
	_, err = runProcess(context.Background(), in)
	assertKind(t, err, core.Timeout)
}
