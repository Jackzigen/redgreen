package redgreen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectByMarkerFiles(t *testing.T) {
	cases := []struct {
		marker string
		want   string
	}{
		{"go.mod", "go"},
		{"pytest.ini", "pytest"},
		{"Cargo.toml", "cargo"},
		{"package.json", "npx"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tc.marker), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
		r, ok := Detect(dir, nil)
		if !ok {
			t.Fatalf("%s: no runner detected", tc.marker)
		}
		if r.Cmd[0] != tc.want {
			t.Fatalf("%s: runner = %v, want %s", tc.marker, r.Cmd, tc.want)
		}
	}
}

func TestDetectExplicitWins(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	r, ok := Detect(dir, []string{"make", "test"})
	if !ok || r.Cmd[0] != "make" {
		t.Fatalf("explicit runner ignored: %v %v", ok, r.Cmd)
	}
}

func TestDetectNothing(t *testing.T) {
	if _, ok := Detect(t.TempDir(), nil); ok {
		t.Fatal("empty dir should not detect a runner")
	}
}

func TestIsBuildFailureMarkers(t *testing.T) {
	yes := []string{
		"./calc.go:4:5: undefined: Sub",
		"ModuleNotFoundError: No module named 'calc'",
		"error[E0425]: cannot find value `sub` in this scope",
		"Cannot find module 'calc' or its corresponding type declarations",
	}
	no := []string{
		"--- FAIL: TestAdd (0.00s)\n    calc_test.go:8: 1+1 != 2",
		"AssertionError: assert -2 == 2",
		"1 failed, 2 passed",
	}
	for _, log := range yes {
		if !isBuildFailure(log) {
			t.Fatalf("should classify as build failure: %q", log)
		}
	}
	for _, log := range no {
		if isBuildFailure(log) {
			t.Fatalf("should NOT classify as build failure: %q", log)
		}
	}
}

func TestRunnerRunCapturesExitAndLog(t *testing.T) {
	dir := t.TempDir()
	r := Runner{Cmd: []string{"sh", "-c", "echo failing-line; exit 3"}}
	res := r.run(dir)
	if res.exit != 3 {
		t.Fatalf("exit = %d", res.exit)
	}
	if !strings.Contains(res.log, "failing-line") {
		t.Fatalf("log missing output: %q", res.log)
	}

	r = Runner{Cmd: []string{"true"}}
	if res := r.run(dir); res.exit != 0 {
		t.Fatalf("true exited %d", res.exit)
	}

	r = Runner{Cmd: []string{"definitely-not-a-real-binary-xyz"}}
	if res := r.run(dir); res.exit != 127 {
		t.Fatalf("missing binary should be 127, got %d", res.exit)
	}
}
