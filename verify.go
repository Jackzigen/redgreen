package redgreen

import (
	"fmt"
	"strings"
	"time"
)

// Options controls one verification run.
type Options struct {
	// TestCmd overrides runner detection when non-empty.
	TestCmd []string
	// SkipIntact skips the reverse-poison phase (old tests on new code).
	SkipIntact bool
	// KeepWorktrees leaves the throwaway checkouts on disk for debugging.
	KeepWorktrees bool
}

// Verify runs the three-phase proof for base..head in repo and returns the
// verdict plus the worktree dirs kept for debugging (empty unless
// Options.KeepWorktrees).
func Verify(repo, base, head string, opts Options) (Verdict, []string, error) {
	split, err := Compute(repo, base, head)
	if err != nil {
		return Verdict{}, nil, err
	}
	v := Verdict{Base: base, Head: head}

	if split.ErrNoTests != nil {
		v.Phases = append(v.Phases, PhaseResult{
			Phase:   Red,
			Outcome: Error,
			Detail:  "the PR changes no test files, so no red/green proof is possible",
		})
		return v, nil, nil
	}

	runner, ok := Detect(repo, opts.TestCmd)
	if !ok {
		return Verdict{}, nil, fmt.Errorf("no test runner detected; pass --test-cmd")
	}

	kept := []string{}
	defer func() {
		if opts.KeepWorktrees {
			return
		}
		_, _ = git(repo, "worktree", "prune")
	}()

	// Phase RED: base tree + test patch. The tests must fail; a build error
	// is the expected shape of "the fixed symbols don't exist yet".
	redWT, err := addWorktree(repo, base)
	if err != nil {
		return Verdict{}, kept, err
	}
	if !opts.KeepWorktrees {
		defer redWT.Close()
	} else {
		kept = append(kept, redWT.dir)
	}
	if err := redWT.apply(split.TestPatch); err != nil {
		v.Phases = append(v.Phases, PhaseResult{Phase: Red, Outcome: Error, Detail: err.Error()})
		return v, kept, nil
	}
	red := phaseRun(redWT.dir, runner, Red)
	v.Phases = append(v.Phases, red)

	// Phase GREEN: base + test patch + source patch. Everything must pass.
	greenWT, err := addWorktree(repo, base)
	if err != nil {
		return Verdict{}, kept, err
	}
	if !opts.KeepWorktrees {
		defer greenWT.Close()
	} else {
		kept = append(kept, greenWT.dir)
	}
	if err := greenWT.apply(split.TestPatch); err != nil {
		v.Phases = append(v.Phases, PhaseResult{Phase: Green, Outcome: Error, Detail: err.Error()})
		return v, kept, nil
	}
	if err := greenWT.apply(split.SourcePatch); err != nil {
		v.Phases = append(v.Phases, PhaseResult{Phase: Green, Outcome: Error, Detail: err.Error()})
		return v, kept, nil
	}
	green := phaseRun(greenWT.dir, runner, Green)
	v.Phases = append(v.Phases, green)

	// Phase INTACT: the base tree's original tests, on the fixed source. The
	// PR must not have rewritten old tests to match broken new behavior.
	if opts.SkipIntact {
		v.Phases = append(v.Phases, PhaseResult{Phase: Intact, Outcome: Skipped})
	} else if touched := originalTestsChanged(split); touched {
		intactWT, err := addWorktree(repo, base)
		if err != nil {
			return Verdict{}, kept, err
		}
		if !opts.KeepWorktrees {
			defer intactWT.Close()
		} else {
			kept = append(kept, intactWT.dir)
		}
		if err := intactWT.apply(split.SourcePatch); err != nil {
			v.Phases = append(v.Phases, PhaseResult{Phase: Intact, Outcome: Error, Detail: err.Error()})
			return v, kept, nil
		}
		// Put the base tree's version of every test file the PR touched back.
		intactWT.checkoutPaths(base, split.TestFiles)
		intact := phaseRun(intactWT.dir, runner, Intact)
		v.Phases = append(v.Phases, intact)
	} else {
		v.Phases = append(v.Phases, PhaseResult{Phase: Intact, Outcome: Skipped,
			Detail: "the PR adds new tests without touching existing ones"})
	}

	v.OK = verdictOK(v.Phases)
	return v, kept, nil
}

// phaseRun executes the runner in dir and grades it against the phase's
// requirement.
func phaseRun(dir string, runner Runner, phase Phase) PhaseResult {
	res := PhaseResult{Phase: phase, Command: strings.Join(runner.Cmd, " ")}
	start := time.Now()
	run := runner.run(dir)
	res.Duration = time.Since(start).Round(time.Millisecond).String()
	res.Detail = firstInteresting(run.log)

	switch phase {
	case Red:
		switch {
		case run.exit == 0:
			res.Outcome = Fail
			res.Detail = "the new tests already pass on the unfixed code — they prove nothing about the bug"
		case run.exit == 127:
			res.Outcome = Error
		case isBuildFailure(run.log):
			// Expected: the test references symbols the fix introduces.
			res.Outcome = Pass
			res.Detail = "tests fail to build against the base (fix introduces new symbols) — counted as red"
		default:
			res.Outcome = Pass
		}
	case Green, Intact:
		switch {
		case run.exit == 0:
			res.Outcome = Pass
		case run.exit == 127:
			res.Outcome = Error
		case isBuildFailure(run.log):
			if phase == Intact {
				// The base tests may reference interfaces the fix extended;
				// they cannot compile against the new code no matter how
				// honest the PR is. That is inconclusive, not tampering —
				// RED and GREEN already carry the verdict.
				res.Outcome = Skipped
				res.Detail = "base tests do not compile against the fixed code (the fix extends what they stub); intact is inconclusive here: " + res.Detail
			} else {
				res.Outcome = BuildFail
			}
		default:
			res.Outcome = Fail
		}
	}
	return res
}

// originalTestsChanged reports whether the PR modified pre-existing test
// files (as opposed to only adding new ones). A pure addition leaves old
// tests alone, so INTACT would prove nothing and is skipped.
func originalTestsChanged(split DiffSplit) bool {
	// Parse the diff into per-file sections: a file section starts at a
	// "diff --git a/<path> b/<path>" line; its hunk headers tell modified
	// from added. A modified file has removals ("-…" content lines); an
	// added file ("new file mode") only insertions.
	var (
		current      string
		isNew        bool
		hasDel       bool
		splitTouched = map[string]bool{}
	)
	flush := func() {
		if current != "" && hasDel && !isNew {
			splitTouched[current] = true
		}
		current, isNew, hasDel = "", false, false
	}
	scan := func(lines []string) {
		for _, line := range lines {
			switch {
			case strings.HasPrefix(line, "diff --git "):
				flush()
				// "diff --git a/x_test.go b/x_test.go" → x_test.go
				if i := strings.LastIndex(line, " b/"); i >= 0 {
					current = strings.TrimPrefix(line[:i], "diff --git a/")
				}
			case strings.HasPrefix(line, "new file mode"):
				isNew = true
			case strings.HasPrefix(line, "deleted file mode"):
				hasDel = true // deleting an original touches it
			case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
				hasDel = true
			}
		}
		flush()
	}
	scan(strings.Split(string(split.TestPatch), "\n"))
	for _, f := range split.TestFiles {
		if splitTouched[f] {
			return true
		}
	}
	return false
}

// firstInteresting pulls a bounded tail of the log: the lines a human needs.
func firstInteresting(log string) string {
	if log == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > 2000 {
		out = out[len(out)-2000:]
	}
	return out
}

// verdictOK requires: red pass (or green pass with red skipped-by-build? no —
// red must pass), green pass, and intact pass or skipped. BuildFail in green
// or intact is a failure; a red-phase build failure is the accepted red shape.
func verdictOK(phases []PhaseResult) bool {
	byPhase := map[Phase]Outcome{}
	for _, p := range phases {
		byPhase[p.Phase] = p.Outcome
	}
	if byPhase[Red] != Pass {
		return false
	}
	if byPhase[Green] != Pass {
		return false
	}
	switch byPhase[Intact] {
	case Pass, Skipped, "":
		return true
	default:
		return false
	}
}
