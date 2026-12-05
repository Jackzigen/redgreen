package redgreen

import (
	"os/exec"
	"strings"
	"testing"
)

// gitInit creates a repo with an initial commit on main and returns its dir.
func gitInit(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "t@t")
	run("config", "user.name", "t")
	run("write-tree") // force object db alive even when empty
	return dir
}

// gitRun runs a git command in dir and fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write makes a file (mkdir -p parents) inside dir.
func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := dir + "/" + rel
	if err := osWriteAll(p, []byte(content)); err != nil {
		t.Fatal(err)
	}
}

// commit stages everything and commits; returns the short hash.
func commit(t *testing.T, dir, msg string) string {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", msg, "--allow-empty")
	return gitRun(t, dir, "rev-parse", "--short", "HEAD")
}

func TestDiffSplitSeparatesTestsFromSource(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b // the bug\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n")
	base := commit(t, dir, "base")

	write(t, dir, "calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b // fixed\n}\n")
	write(t, dir, "calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 1) != 2 {\n\t\tt.Fatal(\"1+1 != 2\")\n\t}\n}\n\nfunc TestAddNegative(t *testing.T) {\n\tif Add(-1, -1) != -2 {\n\t\tt.Fatal(\"-1+-1 != -2\")\n\t}\n}\n")
	commit(t, dir, "fix: Add")

	split, err := Compute(dir, base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(split.TestPatch) == 0 {
		t.Fatal("no test patch extracted")
	}
	if len(split.SourcePatch) == 0 {
		t.Fatal("no source patch extracted")
	}
	if sp := string(split.SourcePatch); strings.Contains(sp, "calc_test.go") {
		t.Fatal("source patch leaked test files")
	}
	if tp := string(split.TestPatch); strings.Contains(tp, "\"calc.go\"") {
		t.Fatal("test patch leaked source files")
	}
	if split.TestFiles[0] != "calc_test.go" {
		t.Fatalf("test files = %v", split.TestFiles)
	}
}

func TestDiffSplitNoTestChangesIsReported(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "main.go", "package main\nfunc main() {}\n")
	base := commit(t, dir, "base")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	commit(t, dir, "fmt only")

	split, err := Compute(dir, base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(split.TestPatch) != 0 {
		t.Fatal("expected empty test patch")
	}
	if split.ErrNoTests == nil {
		t.Fatal("expected ErrNoTests signal")
	}
}
