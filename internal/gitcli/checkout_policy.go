package gitcli

import (
	"bytes"
	"context"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

// checkoutTransformations reports facts about conversions a normal checkout
// could apply. It only queries built-in config/check-attr and never runs a filter.
func (a *Adapter) checkoutTransformations(ctx context.Context, common string, commit core.CommitID, entries []core.TreeEntry) ([]string, error) {
	r, err := a.branchCommand(ctx, common, "checkout_config", "config", "--null", "--list", "--includes")
	if err != nil {
		return nil, err
	}
	prefix := []string{"--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + common, "-c", "core.fsmonitor=false"}
	return a.checkoutTransformationsAt(ctx, common, prefix, r.Stdout, commit, entries)
}

func (a *Adapter) checkoutTransformationsAt(ctx context.Context, directory string, prefix []string, rawConfig []byte, commit core.CommitID, entries []core.TreeEntry) ([]string, error) {
	config, err := parseScanConfig(rawConfig)
	if err != nil {
		return nil, err
	}
	limitations := []string{}
	for key, value := range config {
		key = strings.ToLower(key)
		value = strings.ToLower(value)
		if strings.HasPrefix(key, "filter.") {
			limitations = append(limitations, "FILTER_CONFIGURATION")
		}
		if strings.HasPrefix(key, "includeif.") || key == "extensions.worktreeconfig" && value != "false" && value != "0" {
			limitations = append(limitations, "CONDITIONAL_CHECKOUT_CONFIGURATION")
		}
		if key == "core.autocrlf" && value != "false" && value != "0" && value != "input" {
			limitations = append(limitations, "CHECKOUT_EOL_CONFIGURATION")
		}
		if key == "core.eol" && value != "lf" && value != "native" && value != "" {
			limitations = append(limitations, "CHECKOUT_EOL_CONFIGURATION")
		}
	}
	var input bytes.Buffer
	wanted := map[string]bool{}
	for _, entry := range entries {
		if entry.Kind == "blob" {
			input.WriteString(entry.Path)
			input.WriteByte(0)
			wanted[entry.Path] = true
		}
	}
	if len(wanted) == 0 {
		return unique(limitations), nil
	}
	args := append([]string{"--no-pager"}, prefix...)
	args = append(args, "check-attr", "--source="+string(commit), "-z", "--stdin", "text", "crlf", "eol", "working-tree-encoding", "ident", "filter")
	r, err := a.run(ctx, invocation{executable: a.executable, directory: directory, kind: "checkout_attributes", args: args, input: input.Bytes(), env: a.env, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	if err != nil {
		return nil, err
	}
	if len(r.Stderr) != 0 {
		return nil, baError(core.GitExecution, "checkout_attributes", "attribute query reported diagnostics")
	}
	if len(r.Stdout) == 0 || r.Stdout[len(r.Stdout)-1] != 0 {
		return nil, parseError("checkout_attributes")
	}
	fields := bytes.Split(r.Stdout[:len(r.Stdout)-1], []byte{0})
	if len(fields) != len(wanted)*18 {
		return nil, parseError("checkout_attributes")
	}
	seen := map[string]bool{}
	allowed := map[string]bool{"text": true, "crlf": true, "eol": true, "working-tree-encoding": true, "ident": true, "filter": true}
	for i := 0; i < len(fields); i += 3 {
		path, attr, value := string(fields[i]), string(fields[i+1]), string(fields[i+2])
		key := path + "\x00" + attr
		if !wanted[path] || !allowed[attr] || seen[key] {
			return nil, parseError("checkout_attributes")
		}
		seen[key] = true
		if value != "unspecified" && value != "unset" {
			limitations = append(limitations, "CHECKOUT_ATTRIBUTE:"+path+":"+attr)
		}
	}
	// Named queries encode both disabled attrs and literal values such as
	// ident=unset as "unset". --all reveals explicit presence; conservatively
	// reject explicit transformation attrs rather than confuse those cases.
	allArgs := append([]string(nil), args[:len(args)-6]...)
	allArgs = append(allArgs, "--all")
	r, err = a.run(ctx, invocation{executable: a.executable, directory: directory, kind: "checkout_attributes_explicit", args: allArgs, input: input.Bytes(), env: a.env, timeout: a.commandTimeout, outputLimit: a.outputLimit})
	if err != nil {
		return nil, err
	}
	if len(r.Stderr) != 0 {
		return nil, baError(core.GitExecution, "checkout_attributes_explicit", "attribute query reported diagnostics")
	}
	if len(r.Stdout) > 0 {
		if r.Stdout[len(r.Stdout)-1] != 0 {
			return nil, parseError("checkout_attributes_explicit")
		}
		triples := bytes.Split(r.Stdout[:len(r.Stdout)-1], []byte{0})
		if len(triples)%3 != 0 {
			return nil, parseError("checkout_attributes_explicit")
		}
		explicit := map[string]bool{}
		for i := 0; i < len(triples); i += 3 {
			path, attr := string(triples[i]), string(triples[i+1])
			key := path + "\x00" + attr
			if !wanted[path] || attr == "" || explicit[key] {
				return nil, parseError("checkout_attributes_explicit")
			}
			explicit[key] = true
			if allowed[attr] {
				limitations = append(limitations, "CHECKOUT_ATTRIBUTE:"+path+":"+attr)
			}
		}
	}
	return unique(limitations), nil
}
