package redgreen

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// fixtureFixOK builds the canonical good fix: a bug, a failing new test, and
// the fix. Go's own toolchain runs these tests, so no external deps.
func fixtureFixOK(t *testing.T) (dir, base string) {
	t.Helper()
	dir = gitInit(t)
	write(t, dir, "go.mod", "module calc\n\ngo 1.27\n")
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // BUG\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestExisting(t *testing.T) {\n\tif Add(5, 5) != 0 {\n\t\tt.Log(\"documents the bug: 5+5 stays 10\")\n\t}\n}\n")
	base = commit(t, dir, "base")

	// The PR: fix the source, add a new test that fails on base.
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b // FIXED\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestExisting(t *testing.T) {\n\tif Add(5, 5) != 10 {\n\t\tt.Fatal(\"5+5 != 10\")\n\t}\n}\n\nfunc TestAddFix(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n")
	commit(t, dir, "fix: Add")
	return dir, base
}

func TestVerifyGoodFixIsGreen(t *testing.T) {
	dir, base := fixtureFixOK(t)
	v, _, err := Verify(dir, base, "HEAD", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK {
		t.Fatalf("good fix should verify OK:\n%s", renderVerdictText(v))
	}
	got := map[Phase]Outcome{}
	for _, p := range v.Phases {
		got[p.Phase] = p.Outcome
	}
	if got[Red] != Pass || got[Green] != Pass {
		t.Fatalf("red/green outcomes = %v", got)
	}
	if got[Intact] != Pass {
		t.Fatalf("intact should run (old test was modified) and pass, got %v", got[Intact])
	}
}

func TestVerifyFakeFixIsRejected(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "go.mod", "module calc\n\ngo 1.27\n")
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // BUG\n}\n")
	base := commit(t, dir, "base")

	// "Fix" that only adds a test asserting the buggy behavior — passes on
	// base too, so RED must catch it.
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 0 {\n\t\tt.Fatal(\"1+1 != 0\")\n\t}\n}\n")
	commit(t, dir, "fix???: add test for wrong behavior")

	v, _, err := Verify(dir, base, "HEAD", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v.OK {
		t.Fatal("a test that passes on the buggy base must not verify OK")
	}
	for _, p := range v.Phases {
		if p.Phase == Red && p.Outcome == Fail {
			return
		}
	}
	t.Fatalf("red should be the failing phase:\n%s", renderVerdictText(v))
}

func TestVerifyTestTamperIsCaught(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "go.mod", "module calc\n\ngo 1.27\n")
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // BUG\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n")
	base := commit(t, dir, "base")

	// The PR "fixes" the test instead of the code: deletes the old test and
	// adds one asserting the wrong result. INTACT (old tests on new code)
	// must resurrect the original and fail.
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 0 {\n\t\tt.Fatal(\"1+1 != 0\")\n\t}\n}\n")
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // still BUG\n}\n")
	commit(t, dir, "fix: make the test agree with the code")

	v, _, err := Verify(dir, base, "HEAD", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v.OK {
		t.Fatalf("test tampering must not verify OK:\n%s", renderVerdictText(v))
	}
	for _, p := range v.Phases {
		if p.Phase == Intact && p.Outcome == Fail {
			return
		}
	}
	t.Fatalf("intact should be the failing phase:\n%s", renderVerdictText(v))
}

func TestVerifyNoTestChangeErrors(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "main.go", "package main\nfunc main() {}\n")
	base := commit(t, dir, "base")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	commit(t, dir, "reformat")

	v, _, err := Verify(dir, base, "HEAD", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v.OK {
		t.Fatal("a PR without test changes must not verify OK")
	}
	if v.Phases[0].Outcome != Error {
		t.Fatalf("first phase should be Error, got %v", v.Phases[0].Outcome)
	}
}

func TestVerifyWorktreeCleanupLeavesNoResidue(t *testing.T) {
	dir, base := fixtureFixOK(t)
	if _, _, err := Verify(dir, base, "HEAD", Options{}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".rg-worktree-") {
			t.Fatalf("worktree residue left behind: %s", e.Name())
		}
	}
	// And the main worktree is untouched (no stray checkout state).
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("main worktree dirty after verify: %s", out)
	}
}

// renderVerdictText is a test-side dump used in failure messages.
func renderVerdictText(v Verdict) string {
	var b strings.Builder
	for _, p := range v.Phases {
		fmt.Fprintf(&b, "%-6s %-10s %s\n", p.Phase, p.Outcome, p.Detail)
	}
	return b.String()
}

// An INTACT build failure is inconclusive, not tampering: base tests cannot
// compile when the fix extends an interface they stub.
func TestVerifyIntactBuildFailureIsSkipped(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "go.mod", "module calc\n\ngo 1.27\n")
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // BUG\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n")
	base := commit(t, dir, "base")

	// The PR fixes the bug AND extends an interface the base test stubs.
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n\nfunc TestAddBig(t *testing.T) {\n\tif Add(100, 200) != 300 {\n\t\tt.Fatal(\"100+200 != 300\")\n\t}\n}\n")
	commit(t, dir, "fix: Add")

	v, _, err := Verify(dir, base, "HEAD", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK {
		t.Fatalf("an honest fix must verify OK even when intact can't compile:\n%s", renderVerdictText(v))
	}
}
