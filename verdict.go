// Package redgreen verifies bugfix PRs with a red/green/INTACT proof:
// the new test must fail on the old code (RED), pass on the new code
// (GREEN), and the old tests must still pass on the new code (INTACT).
//
// Everything is deterministic Git plumbing plus child processes — no
// network, no API keys, no LLM.
package redgreen

// Phase is one leg of the proof.
type Phase string

const (
	// Red applies the PR's test changes to the base tree and requires the
	// test command to fail — a test that passes before the fix proves
	// nothing about the bug.
	Red Phase = "red"
	// Green applies test and source changes to the base tree and requires
	// the test command to pass.
	Green Phase = "green"
	// Intact puts the base tree's tests back on top of the fixed source
	// and requires them to pass, so the PR did not rewrite old tests to
	// match new, wrong behavior.
	Intact Phase = "intact"
)

// Outcome is what a phase concluded.
type Outcome string

const (
	// Pass — the phase's requirement held.
	Pass Outcome = "pass"
	// Fail — the phase's requirement did not hold (red test passed, green
	// test failed, intact tests broke).
	Fail Outcome = "fail"
	// BuildFail — the code under test did not compile. Only meaningful in
	// the red phase, where a missing symbol is the expected way "the test
	// cannot pass yet" shows up; in green/intact it is a hard failure.
	BuildFail Outcome = "build-fail"
	// Skipped — the phase had nothing to do (e.g. intact with no original
	// test file touched by the PR).
	Skipped Outcome = "skipped"
	// Timeout — the test command ran past the deadline.
	Timeout Outcome = "timeout"
	// Error — redgreen itself failed (bad patch, missing worktree…).
	Error Outcome = "error"
)

// PhaseResult is the outcome of one leg, with just enough log to act on.
type PhaseResult struct {
	Phase    Phase  `json:"phase"`
	Outcome  Outcome `json:"outcome"`
	Command  string `json:"command"`
	Duration string `json:"duration"`
	// Detail carries the first failing lines (red: the assertion; green and
	// intact: why it broke; build-fail: the first compile error).
	Detail string `json:"detail,omitempty"`
}

// Verdict is the whole proof for one PR range.
type Verdict struct {
	Base   string        `json:"base"`
	Head   string        `json:"head"`
	Phases []PhaseResult `json:"phases"`
	// OK is true only when red failed as it should, green passed, and
	// intact either passed or was skipped.
	OK bool `json:"ok"`
}
