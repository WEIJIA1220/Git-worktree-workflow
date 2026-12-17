package fixtures

import (
	"strings"
	"testing"
)

// CommitEmpty and OID build explicit histories without checkout side effects.
func (r *Repo) CommitEmpty(t testing.TB, message string) string {
	t.Helper()
	r.Run(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", message)
	return r.OID(t, "HEAD")
}
func (r *Repo) OID(t testing.TB, expression string) string {
	t.Helper()
	return strings.TrimSuffix(string(r.Run(t, "rev-parse", "--verify", expression)), "\n")
}
