package redgreen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Runner is how the proof executes tests inside a worktree.
type Runner struct {
	// Cmd is the argv to run, split on spaces (the CLI passes --test-cmd).
	Cmd []string
}

// Detect picks a runner for the worktree: an explicit cmd wins; otherwise
// the four default families are probed by marker files (no PATH sniffing,
// so detection is deterministic and offline).
func Detect(dir string, explicit []string) (Runner, bool) {
	if len(explicit) > 0 {
		return Runner{Cmd: explicit}, true
	}
	known := func(names ...string) bool {
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return true
			}
		}
		return false
	}
	switch {
	case known("go.mod"):
		return Runner{Cmd: []string{"go", "test", "./..."}}, true
	case known("pyproject.toml", "setup.py", "pytest.ini", "requirements.txt"):
		return Runner{Cmd: []string{"pytest", "-x", "-q"}}, true
	case known("Cargo.toml"):
		return Runner{Cmd: []string{"cargo", "test", "--quiet"}}, true
	case known("package.json"):
		return Runner{Cmd: []string{"npx", "--no-install", "vitest", "run"}}, true
	}
	return Runner{}, false
}

// runResult is what the phase machinery needs from one command execution.
type runResult struct {
	exit  int
	log   string
	shell bool
}

// runClassifies maps an exit code + output to a phase outcome context:
// compile errors are distinguished from assertion failures by marker
// strings each toolchain emits, not by exit code (both are non-zero).
func isBuildFailure(log string) bool {
	markers := []string{
		"cannot find",       // Go: undefined: X / cannot find package
		"undefined:",        // Go
		"SyntaxError",       // Python/JS
		"ImportError",       // Python
		"ModuleNotFound",    // Python
		"error[E0432",       // Rust unresolved import
		"error[E0425",       // Rust cannot find value
		"Cannot find module", // TS/JS
		"does not compile",   // cargo generic
		"does not implement", // Go interface mismatch
		"missing method",     // Go interface mismatch detail
		"[build failed]",     // go test's own summary line
	}
	lower := strings.ToLower(log)
	for _, m := range markers {
		if strings.Contains(lower, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// exec runs the runner's command in dir and captures combined output, with
// a rough safety net: command not found (127) becomes an Error outcome upstream.
func (r Runner) run(dir string) runResult {
	if len(r.Cmd) == 0 {
		return runResult{exit: 127, log: "no test command"}
	}
	cmd := exec.Command(r.Cmd[0], r.Cmd[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	res := runResult{log: string(out), shell: true}
	if err == nil {
		res.exit = 0
		return res
	}
	if ee, ok := err.(*exec.ExitError); ok {
		res.exit = ee.ExitCode()
		return res
	}
	res.exit = 127
	res.log = err.Error()
	return res
}
