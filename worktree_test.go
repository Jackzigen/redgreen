package redgreen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestWorktreeApplyAndCleanup(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "a.txt", "one\n")
	base := commit(t, dir, "base")
	write(t, dir, "a.txt", "one\ntwo\n")
	commit(t, dir, "head")

	wt, err := addWorktree(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	defer wt.Close()

	got, err := os.ReadFile(wt.dir + "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "one" {
		t.Fatalf("worktree is not at base: a.txt = %q", got)
	}

	// Apply the head's diff and see the change. Use the raw git() helper —
	// TrimSpace in gitRun would strip the patch's mandatory trailing newline.
	patch, err := git(dir, "diff", base, "HEAD", "--", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := wt.apply([]byte(patch)); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(wt.dir + "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "one\ntwo" {
		t.Fatalf("apply did not produce head content: %q", got)
	}

	if err := wt.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt.dir); !os.IsNotExist(err) {
		t.Fatal("worktree dir not removed")
	}
	// Close is idempotent.
	if err := wt.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreeApplyConflictIsError(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "a.txt", "one\n")
	base := commit(t, dir, "base")
	write(t, dir, "a.txt", "ONE\n")
	commit(t, dir, "head")

	wt, err := addWorktree(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	defer wt.Close()

	// The worktree's file diverges from what the patch expects.
	if err := os.WriteFile(wt.dir+"/a.txt", []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	patch := gitRun(t, dir, "diff", base, "HEAD", "--", "a.txt")
	if err := wt.apply([]byte(patch)); err == nil {
		t.Fatal("expected apply to fail on a dirty target")
	}
}

func TestCheckoutPathsRestoresBaseState(t *testing.T) {
	dir := gitInit(t)
	write(t, dir, "calc.go", "old\n")
	write(t, dir, "calc_test.go", "old test\n")
	commit(t, dir, "base")
	write(t, dir, "calc.go", "new\n")
	write(t, dir, "calc_test.go", "new test\n")
	commit(t, dir, "head")

	wt, err := addWorktree(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	defer wt.Close()

	// Pretend a phase applied only the source patch; put the base tests back.
	wt.checkoutPaths("HEAD~1", []string{"calc_test.go"})
	got, _ := os.ReadFile(wt.dir + "/calc_test.go")
	if strings.TrimSpace(string(got)) != "old test" {
		t.Fatalf("checkoutPaths did not restore base test: %q", got)
	}
	src, _ := os.ReadFile(wt.dir + "/calc.go")
	if strings.TrimSpace(string(src)) != "new" {
		t.Fatalf("checkoutPaths clobbered source: %q", src)
	}
}

func TestTokenIsUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		tok := token()
		if seen[tok] {
			t.Fatal("token repeated:", tok)
		}
		seen[tok] = true
	}
	_ = exec.Command // keep import if unused elsewhere
}
