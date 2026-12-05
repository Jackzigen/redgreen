package redgreen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// worktree is a throwaway detached checkout of a repo, removed on Close.
type worktree struct {
	dir     string
	repo    string
	removed bool
}

// addWorktree creates a detached checkout of ref in a temp dir next to the
// repo's own worktrees (git manages bookkeeping inside the main repo).
func addWorktree(repo, ref string) (*worktree, error) {
	dir := filepath.Join(repo, ".rg-worktree-"+token())
	// Relative path so git's worktree bookkeeping stays valid even when the
	// caller passes a relative repo dir; resolve first for our own uses.
	absRepo, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(absRepo, ".rg-worktree-"+token())
	if out, err := exec.Command("git", "-C", absRepo, "worktree", "add", "--detach", dir, ref).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("git worktree add %s: %w\n%s", dir, err, out)
	}
	return &worktree{dir: dir, repo: absRepo}, nil
}

// Close removes the worktree and prunes its bookkeeping; safe to call twice.
func (w *worktree) Close() error {
	if w.removed {
		return nil
	}
	w.removed = true
	if out, err := exec.Command("git", "-C", w.repo, "worktree", "remove", "--force", w.dir).CombinedOutput(); err != nil {
		// The checkout may already be gone (crash cleanup); prune instead.
		if _, perr := exec.Command("git", "-C", w.repo, "worktree", "prune").CombinedOutput(); perr != nil {
			return fmt.Errorf("git worktree remove %s: %w\n%s", w.dir, err, out)
		}
	}
	return nil
}

// apply applies patch to the worktree; conflicting or stale patches error.
func (w *worktree) apply(patch []byte) error {
	if len(patch) == 0 {
		return nil
	}
	cmd := exec.Command("git", "apply", "--whitespace=nowarn", "-")
	cmd.Dir = w.dir
	cmd.Stdin = strings.NewReader(string(patch))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git apply: %w\n%s", err, out)
	}
	return nil
}

// checkoutPaths restores paths from a ref (HEAD by default) in the worktree,
// so a later phase sees exactly the files that ref has.
func (w *worktree) checkoutPaths(ref string, paths []string) {
	if len(paths) == 0 {
		return
	}
	_ = exec.Command("git", append([]string{"-C", w.dir, "checkout", ref, "--"}, paths...)...).Run()
}

// token is a short unique suffix for worktree dir names.
func token() string {
	f, err := os.CreateTemp("", "rg-")
	if err != nil {
		return "panic"
	}
	name := filepath.Base(f.Name())
	f.Close()
	os.Remove(f.Name())
	return strings.TrimPrefix(name, "rg-")
}
