package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestHelpAndUnsupported(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"-h"}} {
		var out, diag bytes.Buffer
		if Run(args, &out, &diag) != 0 || !strings.Contains(out.String(), "not evaluated") || diag.Len() != 0 {
			t.Fatal("invalid help behavior", out.String(), diag.String())
		}
	}
	// JSON is supported from P0.2 and tested with real fixtures in json_test.go.
	for _, args := range [][]string{{"list", "--json", "--unknown"}, {"inspect"}, {"cleanup"}, {"--json"}, {"--unknown"}} {
		var out, diag bytes.Buffer
		if Run(args, &out, &diag) == 0 || diag.Len() == 0 {
			t.Fatal("unsupported interface accepted", args)
		}
	}
}
