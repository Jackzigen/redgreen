package redgreen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoTests reports that the range changed no test files, so a red/green
// proof cannot be run honestly.
var ErrNoTests = errors.New("no test files changed in this range")

// DiffSplit separates a PR range (base..head) into a patch of test-file
// changes and a patch of everything else.
type DiffSplit struct {
	// TestPatch applies the range's test-file changes onto the base tree.
	TestPatch []byte
	// SourcePatch applies the range's non-test changes onto the base tree.
	SourcePatch []byte
	// TestFiles are the changed test files, in diff order.
	TestFiles []string
	// SourceFiles are the changed non-test files.
	SourceFiles []string
	// ErrNoTests is set when the range changed no test files at all.
	ErrNoTests error
}

// Compute separates the range into the two patches with `git diff base head -- <paths>`.
func Compute(repo, base, head string) (DiffSplit, error) {
	var out DiffSplit

	nameStatus, err := git(repo, "diff", "--name-status", base, head)
	if err != nil {
		return out, err
	}
	for _, line := range strings.Split(nameStatus, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		status, file := parts[0], parts[1]
		if status == "D" {
			file = parts[1]
		}
		if looksLikeTest(file) {
			out.TestFiles = append(out.TestFiles, file)
		} else {
			out.SourceFiles = append(out.SourceFiles, file)
		}
	}

	if len(out.TestFiles) > 0 {
		args := append([]string{"diff", base, head, "--"}, out.TestFiles...)
		patch, err := git(repo, args...)
		if err != nil {
			return out, err
		}
		out.TestPatch = []byte(patch)
	} else {
		out.ErrNoTests = ErrNoTests
	}
	if len(out.SourceFiles) > 0 {
		args := append([]string{"diff", base, head, "--"}, out.SourceFiles...)
		patch, err := git(repo, args...)
		if err != nil {
			return out, err
		}
		out.SourcePatch = []byte(patch)
	}
	return out, nil
}

// looksLikeTest reports whether path is a test file by convention, across
// the four runner families: Go's _test.go suffix, pytest/jest naming, Rust
// tests/ dirs and #[cfg(test)] files, and common specs/ dirs.
func looksLikeTest(path string) bool {
	p := filepath.ToSlash(strings.ToLower(path))
	base := filepath.Base(p)
	if strings.HasSuffix(base, "_test.go") ||
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js") ||
		strings.HasSuffix(base, ".spec.ts") || strings.HasSuffix(base, ".spec.js") ||
		strings.HasSuffix(base, "_test.rs") {
		return true
	}
	for _, dir := range []string{"tests/", "test/", "spec/", "specs/", "__tests__/", "src/test/"} {
		if strings.Contains(p, dir) {
			return true
		}
	}
	return false
}

func git(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String(), nil
}

func osWriteAll(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
