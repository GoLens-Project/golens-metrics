package golens

// Tests for the golens-mutant wiring (task 20261127-2119-mutant-mutation-testing.md,
// branch issue-mutations): mutant-go.yaml, mutant-js.yaml, stryker.conf.json, the
// Makefile mutate targets, and the .gitignore artifact entries. The brief's
// acceptance criteria are explicitly "grep-checkable ... in-sandbox"; these tests
// are those checks in executable form, so they run with `go test ./...` in every
// sandbox instead of relying on a reviewer's grep. The host-only items — a real
// `mutant --dry-run` plan and live gremlins/Stryker runs — are maintainer-owned
// per the brief's round constraints and are deliberately not faked here.
//
// Contracts pinned, by ruling:
//   - Q-C1=A: one whole-module gremlins work unit; file_patterns pin the single
//     stable root sentinel file (the façade file per go-std-layout-overhaul.md).
//   - Q-C2=A: the JS config ships as shape only — dormant until
//     testing-toolchain.md lands package.json (the marker) and the node:test
//     suites; until then the {tests} entries carry that task's reference verbatim.
//   - Q-C3=A: mutation runs are deliberate acts — `make test` and `make ci`
//     never invoke mutant.
//   - Threshold ruling: gremlins efficacy 80 (exit 10), mcover 80 (exit 11),
//     Stryker break 80 (exit 1) — the same value across all code, Go and JS.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Local mirrors of golens-mutant's YAML config keys (the literal surface
// verified in the brief's forensics); only the keys this repo pins are modeled.
type mutantTimeout struct {
	Duration  string `yaml:"duration"`
	OnTimeout string `yaml:"on_timeout"`
}

type mutantResults struct {
	ByExitCode map[string]string `yaml:"by_exit_code"`
}

type mutantMutation struct {
	TargetRoots         []string          `yaml:"target_roots"`
	PackageMarker       string            `yaml:"package_marker"`
	FilePatterns        []string          `yaml:"file_patterns"`
	FileExcludePatterns []string          `yaml:"file_exclude_patterns"`
	Tests               map[string]string `yaml:"tests"`
	TestsFallback       string            `yaml:"tests_fallback"`
	AllTests            string            `yaml:"all_tests"`
	Commands            []string          `yaml:"commands"`
	Timeout             mutantTimeout     `yaml:"timeout"`
	Results             mutantResults     `yaml:"results"`
}

type mutantWorkspace struct {
	Bootstrap string `yaml:"bootstrap"`
}

type mutantResources struct {
	MinFreeRAMMb          int `yaml:"min_free_ram_mb"`
	MemoryBudgetPerStepMb int `yaml:"memory_budget_per_step_mb"`
}

type mutantScheduling struct {
	ConcurrentPackages int `yaml:"concurrent_packages"`
}

type mutantReports struct {
	Dir string `yaml:"dir"`
}

type mutantResume struct {
	Enabled bool `yaml:"enabled"`
}

type mutantConfig struct {
	Mutation   mutantMutation   `yaml:"mutation"`
	Workspace  mutantWorkspace  `yaml:"workspace"`
	Resources  mutantResources  `yaml:"resources"`
	Scheduling mutantScheduling `yaml:"scheduling"`
	Reports    mutantReports    `yaml:"reports"`
	Resume     mutantResume     `yaml:"resume"`
}

// strykerConfig mirrors the stryker.conf.json keys this repo pins.
type strykerCommandRunner struct {
	Command string `json:"command"`
}

type strykerThresholds struct {
	Break float64 `json:"break"`
}

type strykerConfig struct {
	TestRunner      string               `json:"testRunner"`
	CommandRunner   strykerCommandRunner `json:"commandRunner"`
	Mutate          []string             `json:"mutate"`
	Thresholds      strykerThresholds    `json:"thresholds"`
	Incremental     bool                 `json:"incremental"`
	IncrementalFile string               `json:"incrementalFile"`
}

// readMutantConfig loads and parses one golens-mutant YAML config.
func readMutantConfig(t *testing.T, path string) mutantConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var cfg mutantConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return cfg
}

// flagValue returns the value following flag in a parsed command line, failing
// the test when the flag is absent or valueless.
func flagValue(t *testing.T, fields []string, flag string) string {
	t.Helper()
	for i, f := range fields {
		if f == flag {
			if i+1 < len(fields) {
				return fields[i+1]
			}
			t.Fatalf("flag %s has no value in %q", flag, strings.Join(fields, " "))
		}
	}
	t.Fatalf("command %q is missing flag %s", strings.Join(fields, " "), flag)
	return ""
}

// TestMutantGoConfig pins mutant-go.yaml to the brief's file map (Q-C1=A plus
// the threshold ruling): one whole-module gremlins work unit, sentinel-pinned,
// with gremlins' threshold exit codes feeding mutant's classification map.
func TestMutantGoConfig(t *testing.T) {
	cfg := readMutantConfig(t, "mutant-go.yaml")

	t.Run("one whole-module work unit on the go.mod marker", func(t *testing.T) {
		if !slices.Equal(cfg.Mutation.TargetRoots, []string{"."}) {
			t.Errorf("target_roots = %v, want [.] (one whole-module unit)", cfg.Mutation.TargetRoots)
		}
		if cfg.Mutation.PackageMarker != "go.mod" {
			t.Errorf("package_marker = %q, want go.mod", cfg.Mutation.PackageMarker)
		}
		if len(cfg.Mutation.FilePatterns) != 1 {
			t.Fatalf("file_patterns = %v, want exactly one sentinel file (Q-C1=A)", cfg.Mutation.FilePatterns)
		}
		if !slices.Equal(cfg.Mutation.FileExcludePatterns, []string{"examples/**"}) {
			t.Errorf("file_exclude_patterns = %v, want [examples/**] (the repo's established examples exclusion)", cfg.Mutation.FileExcludePatterns)
		}
	})

	t.Run("gremlins runs the whole module with the ruling thresholds", func(t *testing.T) {
		if cfg.Mutation.TestsFallback != "all" {
			t.Errorf("tests_fallback = %q, want all (gremlins runs the suite per mutant)", cfg.Mutation.TestsFallback)
		}
		if cfg.Mutation.AllTests != "./..." {
			t.Errorf("all_tests = %q, want ./... (the same suite make test runs)", cfg.Mutation.AllTests)
		}
		if len(cfg.Mutation.Commands) != 1 {
			t.Fatalf("commands = %v, want exactly one gremlins invocation (the module is one unit of work)", cfg.Mutation.Commands)
		}
		fields := strings.Fields(cfg.Mutation.Commands[0])
		if len(fields) < 2 || fields[0] != "gremlins" || fields[1] != "unleash" {
			t.Errorf("command = %q, want `gremlins unleash ...`", cfg.Mutation.Commands[0])
		}
		if got := flagValue(t, fields, "--output"); got != "{target_dir}/gremlins.json" {
			t.Errorf("--output = %q, want {target_dir}/gremlins.json (per-file JSON mutant classifies)", got)
		}
		if got := flagValue(t, fields, "--threshold-efficacy"); got != "80" {
			t.Errorf("--threshold-efficacy = %q, want 80 (exit 10 below; the ruling slot)", got)
		}
		if got := flagValue(t, fields, "--threshold-mcover"); got != "80" {
			t.Errorf("--threshold-mcover = %q, want 80 (exit 11 below; the ruling slot)", got)
		}
	})

	t.Run("threshold exit codes classify as killed", func(t *testing.T) {
		codes := cfg.Mutation.Results.ByExitCode
		for code, want := range map[string]string{"0": "survived", "10": "killed", "11": "killed"} {
			if got := codes[code]; got != want {
				t.Errorf("by_exit_code[%q] = %q, want %s", code, got, want)
			}
		}
	})

	t.Run("session shape: bootstrap, timeout, resume, reports", func(t *testing.T) {
		if cfg.Workspace.Bootstrap != "go mod download" {
			t.Errorf("workspace.bootstrap = %q, want go mod download", cfg.Workspace.Bootstrap)
		}
		if cfg.Mutation.Timeout.Duration != "30m" || cfg.Mutation.Timeout.OnTimeout != "continue" {
			t.Errorf("timeout = %q/%q, want 30m/continue (gremlins runs go test per mutant)",
				cfg.Mutation.Timeout.Duration, cfg.Mutation.Timeout.OnTimeout)
		}
		if !cfg.Resume.Enabled {
			t.Error("resume.enabled = false, want true (mutate stays a resumable deliberate act)")
		}
		if cfg.Reports.Dir != "reports/go" {
			t.Errorf("reports.dir = %q, want reports/go", cfg.Reports.Dir)
		}
	})
}

// TestMutantGoSentinel pins the sentinel premise: the pinned file exists at the
// root, and it is the single non-test .go file there — the "stable root .go
// file" the layout overhaul leaves behind (its façade ruling). A second root
// Go file would reopen which file the sentinel pins, so this fails on drift in
// either direction.
func TestMutantGoSentinel(t *testing.T) {
	cfg := readMutantConfig(t, "mutant-go.yaml")
	if len(cfg.Mutation.FilePatterns) != 1 {
		t.Fatalf("file_patterns = %v, want exactly one sentinel", cfg.Mutation.FilePatterns)
	}
	sentinel := cfg.Mutation.FilePatterns[0]
	if _, err := os.Stat(filepath.Join(repoRoot(t), sentinel)); err != nil {
		t.Errorf("sentinel %s missing at the repo root: %v", sentinel, err)
	}
	entries, err := filepath.Glob(filepath.Join(repoRoot(t), "*.go"))
	if err != nil {
		t.Fatalf("glob root: %v", err)
	}
	var prod []string
	for _, e := range entries {
		if !strings.HasSuffix(e, "_test.go") {
			prod = append(prod, filepath.Base(e))
		}
	}
	if len(prod) != 1 || prod[0] != sentinel {
		t.Errorf("root non-test .go files = %v, want exactly [%s] (the stable sentinel the config pins)", prod, sentinel)
	}
}

// TestMutantJSConfig pins mutant-js.yaml to the brief's file map (Q-C2=A): the
// config is live-shaped today but dormant — no package.json exists yet, and the
// {tests} entries carry testing-toolchain.md's reference verbatim until that
// task resolves them.
func TestMutantJSConfig(t *testing.T) {
	cfg := readMutantConfig(t, "mutant-js.yaml")

	t.Run("three hand-written scripts, vendored builds excluded", func(t *testing.T) {
		want := []string{"internal/golens/ui/static/dashboard.js", "internal/golens/ui/static/alerts.js", "internal/golens/ui/static/common.js"}
		if !slices.Equal(cfg.Mutation.FilePatterns, want) {
			t.Errorf("file_patterns = %v, want %v (the three hand-written scripts)", cfg.Mutation.FilePatterns, want)
		}
		for _, p := range cfg.Mutation.FilePatterns {
			if strings.Contains(p, ".min.js") {
				t.Errorf("file_patterns mutates vendored build %s; vendored assets are never mutated", p)
			}
		}
		if !slices.Contains(cfg.Mutation.FileExcludePatterns, "internal/golens/ui/static/*.min.js") {
			t.Errorf("file_exclude_patterns = %v, want the vendored builds internal/golens/ui/static/*.min.js excluded", cfg.Mutation.FileExcludePatterns)
		}
	})

	t.Run("dormant wiring: package.json marker and verbatim suite references", func(t *testing.T) {
		if cfg.Mutation.PackageMarker != "package.json" {
			t.Errorf("package_marker = %q, want package.json (created by testing-toolchain.md)", cfg.Mutation.PackageMarker)
		}
		if len(cfg.Mutation.Tests) != len(cfg.Mutation.FilePatterns) {
			t.Fatalf("tests has %d entries for %d file patterns", len(cfg.Mutation.Tests), len(cfg.Mutation.FilePatterns))
		}
		for _, p := range cfg.Mutation.FilePatterns {
			v, ok := cfg.Mutation.Tests[p]
			if !ok {
				t.Errorf("tests has no entry for %s", p)
				continue
			}
			// Until testing-toolchain.md lands, entries carry its reference
			// verbatim; the activation round resolves them and updates this pin.
			if !strings.Contains(v, "testing-toolchain.md") {
				t.Errorf("tests[%s] = %q, want the verbatim testing-toolchain.md reference (Q-C2=A dormancy shape)", p, v)
			}
		}
	})

	t.Run("command chain: sanity suite first, then one Stryker run per file", func(t *testing.T) {
		if len(cfg.Mutation.Commands) != 2 {
			t.Fatalf("commands = %v, want the sanity run then the Stryker run", cfg.Mutation.Commands)
		}
		sanity := strings.Fields(cfg.Mutation.Commands[0])
		if len(sanity) != 3 || sanity[0] != "node" || sanity[1] != "--test" || sanity[2] != "{tests}" {
			t.Errorf("sanity command = %q, want `node --test {tests}` exactly (the {tests} macro is mutant's per-file suite selector)", cfg.Mutation.Commands[0])
		}
		stryker := strings.Fields(cfg.Mutation.Commands[1])
		if len(stryker) < 3 || stryker[0] != "npx" || stryker[1] != "stryker" || stryker[2] != "run" {
			t.Errorf("stryker command = %q, want `npx stryker run ...`", cfg.Mutation.Commands[1])
		}
		if got := flagValue(t, stryker, "--mutate"); got != "{abs_file}" {
			t.Errorf("--mutate = %q, want {abs_file} (Stryker accepts exactly one file, so the scripts mutate serially)", got)
		}
		if got := flagValue(t, stryker, "--testFiles"); got != "{tests}" {
			t.Errorf("--testFiles = %q, want {tests}", got)
		}
	})

	t.Run("break exit code classifies as killed", func(t *testing.T) {
		codes := cfg.Mutation.Results.ByExitCode
		for code, want := range map[string]string{"0": "survived", "1": "killed"} {
			if got := codes[code]; got != want {
				t.Errorf("by_exit_code[%q] = %q, want %s", code, got, want)
			}
		}
	})

	t.Run("serial scheduling with the RAM gate", func(t *testing.T) {
		// Planning assumption: each JS mutant ≈ 500 MB; the worker gate must
		// never drop below that peak. The per-step budget stays uncapped.
		if cfg.Resources.MinFreeRAMMb < 512 {
			t.Errorf("resources.min_free_ram_mb = %d, want >= 512 (per-mutant planning peak)", cfg.Resources.MinFreeRAMMb)
		}
		if cfg.Resources.MemoryBudgetPerStepMb != 0 {
			t.Errorf("resources.memory_budget_per_step_mb = %d, want 0 (no per-worker cap)", cfg.Resources.MemoryBudgetPerStepMb)
		}
		if cfg.Scheduling.ConcurrentPackages != 1 {
			t.Errorf("scheduling.concurrent_packages = %d, want 1 (the three scripts mutate serially)", cfg.Scheduling.ConcurrentPackages)
		}
	})

	t.Run("session shape: timeout, resume, reports", func(t *testing.T) {
		if cfg.Mutation.Timeout.Duration != "30m" || cfg.Mutation.Timeout.OnTimeout != "continue" {
			t.Errorf("timeout = %q/%q, want 30m/continue", cfg.Mutation.Timeout.Duration, cfg.Mutation.Timeout.OnTimeout)
		}
		if !cfg.Resume.Enabled {
			t.Error("resume.enabled = false, want true")
		}
		if cfg.Reports.Dir != "reports/js" {
			t.Errorf("reports.dir = %q, want reports/js", cfg.Reports.Dir)
		}
	})
}

// reportsDirJS is the JS mutation report directory (mutant-js.yaml reports.dir)
// that stryker.conf.json's incrementalFile must live under.
const reportsDirJS = "reports/js"

// TestStrykerConfig pins stryker.conf.json: command runner (node:test has no
// Stryker plugin), the ruling break threshold, incremental mode, and agreement
// with mutant-js.yaml about which files mutate — the two surfaces name the
// same three scripts or one of them is lying.
func TestStrykerConfig(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "stryker.conf.json"))
	if err != nil {
		t.Fatalf("read stryker.conf.json: %v", err)
	}
	var cfg strykerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse stryker.conf.json: %v", err)
	}

	if cfg.TestRunner != "command" {
		t.Errorf("testRunner = %q, want command (node --test classified by exit code)", cfg.TestRunner)
	}
	if !strings.HasPrefix(cfg.CommandRunner.Command, "node --test") {
		t.Errorf("commandRunner.command = %q, want a `node --test` run (the node:test suite from testing-toolchain.md)", cfg.CommandRunner.Command)
	}
	if cfg.Thresholds.Break != 80 {
		t.Errorf("thresholds.break = %v, want 80 (the ruling slot; exit 1 below)", cfg.Thresholds.Break)
	}
	if !cfg.Incremental {
		t.Error("incremental = false, want true")
	}
	if !strings.HasPrefix(cfg.IncrementalFile, reportsDirJS) {
		t.Errorf("incrementalFile = %q, want it under %s (alongside the js report dir)", cfg.IncrementalFile, reportsDirJS)
	}

	js := readMutantConfig(t, "mutant-js.yaml")
	if !slices.Equal(cfg.Mutate, js.Mutation.FilePatterns) {
		t.Errorf("stryker mutate = %v, want the same files mutant-js.yaml pins (%v)", cfg.Mutate, js.Mutation.FilePatterns)
	}
}

// makeRule is one Makefile rule: its prerequisites and tab-indented recipe.
type makeRule struct {
	prereqs []string
	recipe  []string
}

// makeRules parses the Makefile into rules. Targets sit at column zero and end
// at the first colon; recipe lines are tab-indented. Enough for this flat
// Makefile — no variables, includes, or multiline targets exist.
func makeRules(t *testing.T) map[string]makeRule {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	rules := make(map[string]makeRule)
	cur := ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "\t") {
			if cur != "" {
				r := rules[cur]
				r.recipe = append(r.recipe, strings.TrimPrefix(line, "\t"))
				rules[cur] = r
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		colon := strings.Index(trimmed, ":")
		if colon <= 0 {
			continue
		}
		cur = strings.TrimSpace(trimmed[:colon])
		rules[cur] = makeRule{prereqs: strings.Fields(trimmed[colon+1:])}
	}
	return rules
}

// TestMutantMakefileWiring pins the Q-C3=A rule's teeth and its limits:
// mutate-go/mutate-js invoke mutant with their configs, mutate aggregates both,
// and the per-PR gates (test, ci) never invoke mutation tooling — mutation runs
// stay deliberate acts, not a per-PR tax.
func TestMutantMakefileWiring(t *testing.T) {
	rules := makeRules(t)

	t.Run("mutate-go and mutate-js invoke mutant with their configs", func(t *testing.T) {
		for target, config := range map[string]string{
			"mutate-go": "mutant-go.yaml",
			"mutate-js": "mutant-js.yaml",
		} {
			r, ok := rules[target]
			if !ok {
				t.Fatalf("Makefile has no %s target", target)
			}
			joined := strings.Join(r.recipe, "\n")
			if !strings.Contains(joined, "mutant --config "+config) {
				t.Errorf("%s recipe = %q, want it to run `mutant --config %s`", target, joined, config)
			}
		}
	})

	t.Run("mutate aggregates both engines", func(t *testing.T) {
		r, ok := rules["mutate"]
		if !ok {
			t.Fatalf("Makefile has no mutate target")
		}
		for _, dep := range []string{"mutate-go", "mutate-js"} {
			if !slices.Contains(r.prereqs, dep) {
				t.Errorf("mutate prerequisites = %v, want it to depend on %s", r.prereqs, dep)
			}
		}
	})

	t.Run("mutation is not a per-PR gate", func(t *testing.T) {
		for _, target := range []string{"test", "ci"} {
			r, ok := rules[target]
			if !ok {
				t.Fatalf("Makefile has no %s target", target)
			}
			joined := strings.Join(r.recipe, "\n")
			if strings.Contains(joined, "mutant") || strings.Contains(joined, "gremlins") || strings.Contains(joined, "stryker") {
				t.Errorf("%s recipe invokes mutation tooling: %q (Q-C3=A: deliberate act, never a per-PR gate)", target, joined)
			}
			for _, dep := range r.prereqs {
				if strings.HasPrefix(dep, "mutate") {
					t.Errorf("%s depends on %s; the per-PR gate must not chain mutation runs", target, dep)
				}
			}
		}
	})
}

// TestMutantGitignoreArtifacts pins the brief's .gitignore ruling: the mutant
// workspace, the reports, the gremlins output, and the mutant cache never
// reach git.
func TestMutantGitignoreArtifacts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	for _, artifact := range []string{".work/", "reports/", "gremlins.json", ".mutant-cache/"} {
		if !slices.Contains(strings.Fields(string(data)), artifact) {
			t.Errorf(".gitignore misses %s (mutant workspace/report/gremlins/cache artifacts)", artifact)
		}
	}
}
