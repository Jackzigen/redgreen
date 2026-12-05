// Command redgreen verifies a bugfix PR with a red/green/INTACT proof.
//
//	redgreen verify [--repo DIR] [--base REF] [--head REF]
//	                [--test-cmd "…"] [--skip-intact] [--keep]
//	                [--format text|json|markdown]
//
// With no --repo it uses the current directory; with no --base/--head it
// verifies HEAD against its first parent (the last commit as a PR).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	rg "github.com/Jackzigen/redgreen"
)

func main() {
	// Accept an optional leading subcommand ("verify") so both
	// `redgreen verify --base …` and `redgreen --base …` parse: the flag
	// package stops at the first non-flag argument, so drop it.
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "verify" {
		args = args[1:]
	}
	repo := flag.String("repo", ".", "repository to verify")
	base := flag.String("base", "", "base ref (defaults to HEAD~1)")
	head := flag.String("head", "", "head ref (defaults to HEAD)")
	testCmd := flag.String("test-cmd", "", "test command to run (default: detect go/pytest/cargo/vitest)")
	skipIntact := flag.Bool("skip-intact", false, "skip the reverse-poison phase")
	keep := flag.Bool("keep", false, "keep the throwaway worktrees for debugging")
	format := flag.String("format", "text", "output format: text|json|markdown")
	_ = flag.CommandLine.Parse(args)

	if *base == "" || *head == "" {
		def, err := defaultRange(*repo, *base, *head)
		if err != nil {
			fatal(err)
		}
		*base, *head = def[0], def[1]
	}

	var cmd []string
	if strings.TrimSpace(*testCmd) != "" {
		cmd = strings.Fields(*testCmd)
	}
	v, _, err := rg.Verify(*repo, *base, *head, rg.Options{
		TestCmd:       cmd,
		SkipIntact:    *skipIntact,
		KeepWorktrees: *keep,
	})
	if err != nil {
		fatal(err)
	}

	switch strings.ToLower(*format) {
	case "json":
		fmt.Println(v.JSON())
	case "markdown", "md":
		fmt.Print(v.Markdown())
	default:
		fmt.Print(v.Text())
	}
	if !v.OK {
		os.Exit(1)
	}
}

// defaultRange fills in the PR base: the merge-base with the remote's main
// branch when one exists (so multi-commit PRs verify whole), else HEAD~1.
func defaultRange(repo, base, head string) ([2]string, error) {
	if base != "" && head != "" {
		return [2]string{base, head}, nil
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	if head == "" {
		h, err := git("rev-parse", "HEAD")
		if err != nil {
			return [2]string{}, err
		}
		head = h
	}
	if base == "" {
		if upstream, err := git("rev-parse", "--verify", "--quiet", "origin/main"); err == nil {
			if mb, err := git("merge-base", head, upstream); err == nil {
				base = mb
			}
		}
		if base == "" {
			b, err := git("rev-parse", head+"~1")
			if err != nil {
				return [2]string{}, fmt.Errorf("HEAD has no parent to diff against; pass --base: %w", err)
			}
			base = b
			fmt.Fprintln(os.Stderr, "redgreen: no origin/main found; defaulting --base to HEAD~1 (single-commit range)")
		}
	}
	return [2]string{base, head}, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "redgreen:", err)
	os.Exit(2)
}
