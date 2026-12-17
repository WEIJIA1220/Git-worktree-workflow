// Package gitcli implements the read-only Core port using the system Git.
package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

const (
	DefaultCommandTimeout  = 10 * time.Second
	DefaultDiscoverTimeout = 30 * time.Second
	DefaultOutputLimit     = 1 << 20
)

// Options configures the internal adapter, not a public CLI contract.
type Options struct {
	ExecutablePath, WorkingDirectory string
	Environment                      []string // nil snapshots the process environment
	StrictEnvironment                bool
	CommandTimeout, DiscoverTimeout  time.Duration
	OutputLimit                      int
}

type Adapter struct {
	executable, directory           string
	env                             []string
	diagnostics                     []core.Diagnostic
	commandTimeout, discoverTimeout time.Duration
	outputLimit                     int
	run                             runner
	mu                              sync.Mutex
	features                        map[string]core.CapabilityState
}

var _ core.DiscoveryPort = (*Adapter)(nil)

var discoveryFeatures = []string{"rev_parse", "absolute_git_dir", "path_format_absolute", "show_object_format", "bare_detection"}

func New(options Options) (*Adapter, error) {
	source := options.Environment
	if source == nil {
		source = os.Environ()
	}
	env, diagnostics, err := environment(source, options.StrictEnvironment)
	if err != nil {
		return nil, err
	}
	executable, err := resolveGit(options.ExecutablePath, env)
	if err != nil {
		return nil, err
	}
	directory := options.WorkingDirectory
	if directory == "" {
		directory, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if options.CommandTimeout < 0 || options.DiscoverTimeout < 0 || options.OutputLimit < 0 {
		return nil, &core.GitError{Kind: core.InvalidArgument, Stage: "options", Message: "resource limits must be positive"}
	}
	if options.CommandTimeout == 0 {
		options.CommandTimeout = DefaultCommandTimeout
	}
	if options.DiscoverTimeout == 0 {
		options.DiscoverTimeout = DefaultDiscoverTimeout
	}
	if options.OutputLimit == 0 {
		options.OutputLimit = DefaultOutputLimit
	}
	features := make(map[string]core.CapabilityState)
	for _, k := range discoveryFeatures {
		features[k] = core.Unverified
	}
	features["no_lazy_fetch"] = core.Unverified
	features["ref_exists"] = core.Unverified
	features["worktree_porcelain_z"] = core.Unverified
	features["commit_closure"] = core.Unverified
	features["ancestry_query"] = core.Unverified
	for _, key := range branchFeatures {
		features[key] = core.Unverified
	}
	return &Adapter{executable: executable, directory: directory, env: env, diagnostics: diagnostics,
		commandTimeout: options.CommandTimeout, discoverTimeout: options.DiscoverTimeout,
		outputLimit: options.OutputLimit, run: runProcess, features: features}, nil
}

func (a *Adapter) command(ctx context.Context, dir, kind string, args ...string) (core.GitCommandResult, error) {
	argv := append([]string{"--no-pager"}, args...)
	return a.run(ctx, invocation{executable: a.executable, directory: dir, kind: kind, args: argv, env: a.env,
		timeout: a.commandTimeout, outputLimit: a.outputLimit})
}
func (a *Adapter) feature(key string, state core.CapabilityState) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.features[key] = state
}

func (a *Adapter) Capabilities(ctx context.Context) (core.GitCapabilities, error) {
	r, err := a.command(ctx, a.directory, "version", "--version")
	if err != nil {
		return core.GitCapabilities{}, err
	}
	version, err := singleValue(r.Stdout)
	if err != nil || !strings.HasPrefix(version, "git version ") {
		return core.GitCapabilities{}, parseError("version")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	features := make(map[string]core.CapabilityState, len(a.features))
	for k, v := range a.features {
		features[k] = v
	}
	// Repository-dependent probes happen in Discover, not against a user's cwd
	// merely to answer Capabilities. Return a copy of observed capabilities.
	return core.GitCapabilities{ExecutablePath: a.executable, Version: version,
		Features: features, Diagnostics: append([]core.Diagnostic(nil), a.diagnostics...)}, nil
}

func singleValue(raw []byte) (string, error) {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || strings.IndexByte(string(raw), 0) >= 0 {
		return "", parseError("single_value")
	}
	return string(raw[:len(raw)-1]), nil // preserve spaces, embedded LF and CR
}
func parseError(stage string) error {
	return &core.GitError{Kind: core.OutputParse, Stage: stage, Message: "invalid machine-readable Git output"}
}
