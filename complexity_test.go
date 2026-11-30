package golens

// Cyclomatic complexity gate (maintainer ruling, gocyclo-gates.md Q-B1=A): a
// self-contained, stdlib-only replica of github.com/fzipp/gocyclo living in
// the test suite, so `go test ./...` enforces the complexity budget on every
// run and in every sandbox — no external tool, no new dependency. Scope is
// production Go only (Q-B2=A): non-test .go files outside examples/. This
// mechanism supersedes testing-toolchain.md's golangci-lint ruling for Go
// complexity (Q-B3=A); no complexity linter is configured in .golangci.yml.
//
// Counting rules, replicated from fzipp/gocyclo and pinned empirically:
// every function declaration AND every function literal is one statistic.
// A statistic's score is 1 + the decision points in its ENTIRE subtree —
// decision points inside a nested function literal roll up into every
// enclosing statistic — while the literal is additionally reported as its
// own statistic. Decision points: if, for, range, each switch case (an
// else-if counts as its own if; a default clause does not count — see
// decision), each non-default select comm case, each && and ||.
// The roll-up-plus-separate-stat model reproduces the tool's published
// verdict exactly: the filing baseline recorded this suite's
// TestStylesheetTimeframeWidthWinsOverInput at 19, and its hand count is
// 1 + 10 top-level decisions + 8 decisions across four nested literals.
//
// Package-level variable initializations carry literals too (for example
// validTimeframes and staticHandler in this tree). Whether the external tool
// lists those is an unresolved corner of its report; the walker here judges
// them — a deliberate strictness superset: every function the tool could
// report is covered, plus a few extra small statistics in the report. The
// extra statistics are tiny (they scored 2-4 when written), so they can
// tighten the average budget, never loosen it, and the cap verdict can only
// fail earlier than the tool would, never later.
//
// Thresholds are the maintainer's ruling: hard per-function cap 9, average
// across the codebase ≤ 4.0. The average spans every reported statistic —
// declarations and literals alike — since each is a function a maintainer
// reads.

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const (
	// complexityCap is the hard per-function limit. It binds the worst
	// offender on record at filing (dashboardConfigHandler = 31, since
	// refactored) and everything extracted since.
	complexityCap = 9

	// complexityAverageCap is the codebase-wide mean budget.
	complexityAverageCap = 4.0
)

// funcStat is one measured function: a declaration or a function literal.
type funcStat struct {
	file  string
	line  int
	name  string
	score int

	// literals counts the nested literals already named under this one, so
	// each gets a stable enclosing$N name.
	literals int
}

// decision is the node's contribution to cyclomatic complexity: 1 for every
// branch or loop construct, 1 for a short-circuit operator, 0 otherwise.
// Default clauses add no branch and do not count: the filing's host-gocyclo
// offender table is complete for >9, and AlertRule.UnmarshalJSON — untouched
// since filing, carrying 8 non-default decision points plus a switch
// default — is absent from it, so the tool scores that function at most 9
// (exactly 9 = 1 + 8, at cap) and must therefore skip defaults.
func decision(n ast.Node) int {
	switch n := n.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
		return 1
	case *ast.CaseClause:
		if len(n.List) > 0 {
			return 1
		}
	case *ast.CommClause:
		if n.Comm != nil {
			return 1
		}
	case *ast.BinaryExpr:
		if n.Op == token.LAND || n.Op == token.LOR {
			return 1
		}
	}
	return 0
}

// measureFile scores every function declared in one parsed file. A single
// ast.Walk carries a stack of open statistics: entering a declaration or
// literal pushes its statistic, and the visitor returned for that subtree
// carries the extended stack — so every decision point increments exactly
// the functions lexically enclosing it (the gocyclo roll-up), and the stack
// is discarded when the subtree ends. Entering with an empty stack (a
// package-level var initialization) yields a file-level "func$N" statistic;
// judging those is a strictness superset over the external tool, which can
// only make the gate fail earlier, never later.
func measureFile(fset *token.FileSet, path string, f *ast.File) []funcStat {
	m := &fileMeasurer{fset: fset, path: path}
	ast.Walk(&scopeVisitor{m: m}, f)
	sort.SliceStable(m.stats, func(i, j int) bool {
		if m.stats[i].line != m.stats[j].line {
			return m.stats[i].line < m.stats[j].line
		}
		return m.stats[i].name < m.stats[j].name
	})
	out := make([]funcStat, 0, len(m.stats))
	for _, st := range m.stats {
		out = append(out, *st)
	}
	return out
}

// fileMeasurer accumulates one file's statistics in walk order.
type fileMeasurer struct {
	fset     *token.FileSet
	path     string
	stats    []*funcStat
	toplevel int // ordinals for literals outside any function
}

// scopeVisitor walks one lexical scope: stack holds every function the
// current node sits inside, innermost last.
type scopeVisitor struct {
	m     *fileMeasurer
	stack []*funcStat
}

func (v *scopeVisitor) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		return nil
	}
	switch fn := n.(type) {
	case *ast.FuncDecl:
		st := &funcStat{
			file:  v.m.path,
			line:  v.m.fset.Position(fn.Pos()).Line,
			name:  fnDeclName(fn),
			score: 1,
		}
		v.m.stats = append(v.m.stats, st)
		return &scopeVisitor{m: v.m, stack: append(v.stack, st)}
	case *ast.FuncLit:
		enc := "func"
		ord := 0
		if len(v.stack) > 0 {
			top := v.stack[len(v.stack)-1]
			enc = top.name
			top.literals++
			ord = top.literals
		} else {
			v.m.toplevel++
			ord = v.m.toplevel
		}
		st := &funcStat{
			file:  v.m.path,
			line:  v.m.fset.Position(fn.Pos()).Line,
			name:  fmt.Sprintf("%s$%d", enc, ord),
			score: 1,
		}
		v.m.stats = append(v.m.stats, st)
		return &scopeVisitor{m: v.m, stack: append(v.stack, st)}
	}
	if d := decision(n); d > 0 {
		for _, s := range v.stack {
			s.score += d
		}
	}
	return v
}

// fnDeclName renders a declaration the way gocyclo names it: methods as
// (Type).Name or (*Type).Name, free functions by their bare name.
func fnDeclName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return fn.Name.Name
	}
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, token.NewFileSet(), fn.Recv.List[0].Type)
	return "(" + buf.String() + ")." + fn.Name.Name
}

// measureSrc parses a snippet and scores it with the production walker. The
// synthetic-snippet unit tests prove the counting rules themselves, not just
// the repo verdict.
func measureSrc(t *testing.T, src string) []funcStat {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "snippet.go", src, 0)
	if err != nil {
		t.Fatalf("parse snippet: %v", err)
	}
	return measureFile(fset, "snippet.go", f)
}

// scoreOf returns the statistic named name, failing the test when absent.
func scoreOf(t *testing.T, stats []funcStat, name string) int {
	t.Helper()
	for _, s := range stats {
		if s.name == name {
			return s.score
		}
	}
	t.Fatalf("no statistic named %q among %+v", name, stats)
	return 0
}

func TestAnalyzerCountsDecisionPoints(t *testing.T) {
	t.Run("baseline and the filing's worked example", func(t *testing.T) {
		if got := scoreOf(t, measureSrc(t, "package p\n\nfunc F() {}\n"), "F"); got != 1 {
			t.Errorf("empty function = %d, want 1 (gocyclo baseline)", got)
		}
		// Brief: a 3-if + 2-&& function = 6.
		src := "package p\n\nfunc F(a, b bool) {\nif a && b {\n}\nif a {\n}\nif a || b {\n}\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 6 {
			t.Errorf("3 ifs + 2 short-circuits = %d, want 6", got)
		}
	})

	t.Run("loops and range", func(t *testing.T) {
		src := "package p\n\nfunc F(xs []int, m map[string]int) {\nfor i := 0; i < 3; i++ {\n}\nfor x := range xs {\n}\nfor k, v := range m {\n_ = k\n_ = v\n}\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 4 {
			t.Errorf("for + 2 range = %d, want 4", got)
		}
	})

	t.Run("switch cases count individually, default does not count", func(t *testing.T) {
		src := "package p\n\nfunc F(v int) string {\nswitch v {\ncase 1:\nreturn \"a\"\ncase 2, 3:\nreturn \"b\"\ndefault:\nreturn \"c\"\n}\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 3 {
			t.Errorf("switch with 2 real clauses + default = %d, want 3 (multi-value case is one clause; default adds no branch)", got)
		}
	})

	t.Run("select comm cases count, default does not", func(t *testing.T) {
		src := "package p\n\nfunc F(a, b <-chan int) {\nselect {\ncase <-a:\ncase v := <-b:\n_ = v\ndefault:\n}\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 3 {
			t.Errorf("select with 2 comm clauses + default = %d, want 3", got)
		}
	})

	t.Run("else-if counts as its own if", func(t *testing.T) {
		src := "package p\n\nfunc F(a bool) {\nif a {\n} else if !a {\n} else {\n}\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 3 {
			t.Errorf("if/else if/else = %d, want 3 (each if counts, else does not)", got)
		}
	})

	t.Run("non-short-circuit operators are not decisions", func(t *testing.T) {
		src := "package p\n\nfunc F(a, b int) {\n_ = a + b\n_ = a - b*a\n_ = a == b\n}\n"
		if got := scoreOf(t, measureSrc(t, src), "F"); got != 1 {
			t.Errorf("arithmetic and comparisons = %d, want 1 (only && and || count)", got)
		}
	})

	t.Run("function literals roll up and are reported separately", func(t *testing.T) {
		src := "package p\n\nfunc F() {\nif true {\n}\ngo func() {\nfor i := 0; i < 2; i++ {\n}\n}()\n}\n"
		stats := measureSrc(t, src)
		if got := scoreOf(t, stats, "F"); got != 3 {
			t.Errorf("F = %d, want 3: the literal's for rolls up into the enclosing function (1 + own if + literal's for)", got)
		}
		if got := scoreOf(t, stats, "F$1"); got != 2 {
			t.Errorf("F$1 = %d, want 2 (the literal is additionally its own statistic: 1 + its for)", got)
		}
		if len(stats) != 2 {
			t.Errorf("reported %d statistics, want 2 (declaration + literal)", len(stats))
		}
	})

	t.Run("nested literals roll up through every level", func(t *testing.T) {
		src := "package p\n\nfunc F() {\ngo func() {\nif true {\ngo func() {\nif true {\n}\n}()\n}\n}()\n}\n"
		stats := measureSrc(t, src)
		if got := scoreOf(t, stats, "F"); got != 3 {
			t.Errorf("F = %d, want 3 (both ifs roll up through both nesting levels)", got)
		}
		if got := scoreOf(t, stats, "F$1"); got != 3 {
			t.Errorf("F$1 = %d, want 3 (the inner literal's if rolls into the outer literal too)", got)
		}
		if got := scoreOf(t, stats, "F$1$1"); got != 2 {
			t.Errorf("F$1$1 = %d, want 2 (innermost literal: 1 + its own if)", got)
		}
		if len(stats) != 3 {
			t.Errorf("reported %d statistics, want 3", len(stats))
		}
	})

	t.Run("literal numbering is stable per enclosing function", func(t *testing.T) {
		src := "package p\n\nfunc F() {\n_ = func() {\n}\n_ = func() {\n}\n}\n"
		stats := measureSrc(t, src)
		if len(stats) != 3 {
			t.Fatalf("reported %d statistics, want 3", len(stats))
		}
		if stats[1].name != "F$1" || stats[2].name != "F$2" {
			t.Errorf("literal names = %q, %q; want F$1 then F$2 in source order", stats[1].name, stats[2].name)
		}
	})

	t.Run("methods are named with their receiver", func(t *testing.T) {
		src := "package p\n\ntype T struct{}\n\nfunc (x *T) M() {}\nfunc (x T) N() {}\n"
		stats := measureSrc(t, src)
		if got := scoreOf(t, stats, "(*T).M"); got != 1 {
			t.Errorf("pointer-receiver method must score under (*T).M")
		}
		if got := scoreOf(t, stats, "(T).N"); got != 1 {
			t.Errorf("value-receiver method must score under (T).N")
		}
	})
}

// overCapFlags is the verdict logic the gate and the failure-path unit test
// share: every statistic above the cap, rendered for the failure message.
func overCapFlags(stats []funcStat) []string {
	var out []string
	for _, s := range stats {
		if s.score > complexityCap {
			out = append(out, fmt.Sprintf("%s:%d: %s = %d", s.file, s.line, s.name, s.score))
		}
	}
	return out
}

// overCapSnippet is a synthetic 10-complexity function: nine plain ifs. It
// feeds the same verdict logic the gate uses, proving the failure path
// without seeding a real offender into the tree.
var overCapSnippet = "package p\n\nfunc F(a bool) {\n" +
	strings.Repeat("if a {\n}\n", 9) +
	"}\n"

func TestAnalyzerVerdictFlagsOverCapSnippet(t *testing.T) {
	flags := overCapFlags(measureSrc(t, overCapSnippet))
	if len(flags) != 1 {
		t.Fatalf("verdict flagged %d offenders, want exactly 1: %v", len(flags), flags)
	}
	if !strings.HasPrefix(flags[0], "snippet.go:") || !strings.Contains(flags[0], "F = 10") {
		t.Errorf("offender line = %q, want snippet.go:<line>: F = 10", flags[0])
	}
}

func TestAnalyzerVerdictPassesCodeAtTheCap(t *testing.T) {
	atCap := "package p\n\nfunc F(a bool) {\n" + strings.Repeat("if a {\n}\n", 8) + "}\n"
	if flags := overCapFlags(measureSrc(t, atCap)); len(flags) != 0 {
		t.Errorf("code exactly at cap 9 flagged: %v", flags)
	}
}

// repoRoot resolves the worktree root. This test lives in the root package,
// so the test binary runs with the root as its working directory — one dot,
// not the two levels up that internal/golens tests need (cf.
// modulepath_test.go, which sits two directories deeper). The dot is kept
// relative so every measured path (reports, failure messages) stays
// worktree-relative and readable.
func repoRoot(t *testing.T) string {
	t.Helper()
	return "."
}

// measureRepo walks the repository scoring every production function:
// non-test .go files outside examples/ and outside dot-directories. The
// scope is deliberately layout-independent — production files are judged
// wherever they live — so the gate keeps working after a layout overhaul
// moves files between directories.
func measureRepo(t *testing.T) []funcStat {
	t.Helper()
	root := repoRoot(t)
	var stats []funcStat
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
				return filepath.SkipDir
			}
			if d.Name() == "examples" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Errorf("parse %s: %v", path, perr)
			return nil
		}
		stats = append(stats, measureFile(fset, path, f)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	return stats
}

// isLiteralStat reports whether a statistic is a function literal rather
// than a declaration.
func isLiteralStat(s funcStat) bool {
	return strings.Contains(s.name, "$")
}

// TestCyclomaticComplexity is the gate: no production function may exceed
// the cap and the codebase average must stay within budget. Run it verbosely
// for the full per-function report: make cyclo.
func TestCyclomaticComplexity(t *testing.T) {
	stats := measureRepo(t)
	if len(stats) == 0 {
		t.Fatal("gate measured no functions; the walker's scope broke")
	}

	sum := 0
	for _, s := range stats {
		sum += s.score
	}
	average := float64(sum) / float64(len(stats))

	decls, literals := 0, 0
	for _, s := range stats {
		if isLiteralStat(s) {
			literals++
		} else {
			decls++
		}
	}

	t.Logf("production functions: %d declarations + %d function literals = %d statistics",
		decls, literals, len(stats))
	t.Logf("average cyclomatic complexity: %.2f (cap %.1f)", average, complexityAverageCap)
	for _, s := range stats {
		t.Logf("  %s:%d: %s = %d", s.file, s.line, s.name, s.score)
	}

	if flags := overCapFlags(stats); len(flags) > 0 {
		t.Errorf("%d function(s) exceed the cyclomatic cap %d:\n%s",
			len(flags), complexityCap, strings.Join(flags, "\n"))
	}
	if average > complexityAverageCap {
		t.Errorf("average cyclomatic complexity = %.2f, cap %.1f", average, complexityAverageCap)
	}
}

// TestCyclomaticComplexityScope pins the gate's file selection: production
// files in any directory are judged (the walker must survive a layout move),
// examples are excluded (the repo's established lint exclusion), test files
// are excluded (Q-B2=A), and hidden trees such as .git and sandbox mounts
// are excluded.
func TestCyclomaticComplexityScope(t *testing.T) {
	stats := measureRepo(t)
	if len(stats) == 0 {
		t.Fatal("gate measured no functions; the walker's scope broke")
	}
	seen := make(map[string]bool, len(stats))
	for _, s := range stats {
		rel := s.file // the walker yields worktree-relative paths
		seen[rel] = true
		for _, seg := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
			// Dir of a root-level file is ".", which is the root itself, not
			// a hidden directory.
			if seg != "." && strings.HasPrefix(seg, ".") {
				t.Errorf("gate judged hidden-path file %s", s.file)
			}
		}
		if strings.HasSuffix(s.file, "_test.go") {
			t.Errorf("gate judged test file %s; test files are excluded by ruling", s.file)
		}
	}

	for _, rel := range []string{
		"golens.go",
		filepath.Join("internal", "golens", "registry.go"),
		filepath.Join("internal", "golens", "ui.go"),
	} {
		if !seen[rel] {
			t.Errorf("gate skipped production file %s", rel)
		}
	}
	for _, s := range stats {
		rel := s.file // the walker yields worktree-relative paths
		if rel == "examples" || strings.HasPrefix(rel, "examples"+string(filepath.Separator)) {
			t.Errorf("gate judged examples file %s; examples are excluded by ruling", s.file)
		}
	}
}
