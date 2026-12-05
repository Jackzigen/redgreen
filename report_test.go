package redgreen

import (
	"strings"
	"testing"
)

func TestMarkdownCardShape(t *testing.T) {
	v := Verdict{Base: "abc1234567", Head: "def7654321", OK: true, Phases: []PhaseResult{
		{Phase: Red, Outcome: Pass, Duration: "1.2s", Command: "go test ./...", Detail: "build fail counted as red"},
		{Phase: Green, Outcome: Pass, Duration: "2.5s", Command: "go test ./..."},
		{Phase: Intact, Outcome: Skipped, Detail: "only new tests"},
	}}
	md := v.Markdown()
	for _, want := range []string{
		"✅ **redgreen: red/green proof holds**",
		"| ✅ red", "| ✅ green", "| ➖ intact",
		"abc12345", "go test ./...",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}

	v.OK = false
	if !strings.Contains(v.Markdown(), "❌ **redgreen: the proof did not hold**") {
		t.Fatal("failing card header wrong")
	}
}

func TestJSONRoundTrip(t *testing.T) {
	v := Verdict{Base: "b", Head: "h", OK: true, Phases: []PhaseResult{{Phase: Red, Outcome: Pass}}}
	if !strings.Contains(v.JSON(), `"ok": true`) {
		t.Fatalf("json: %s", v.JSON())
	}
}

func TestTextTerminalForm(t *testing.T) {
	v := Verdict{Base: "abcdefghij", Head: "h", OK: true, Phases: []PhaseResult{
		{Phase: Red, Outcome: Pass, Duration: "1s", Detail: "line1\nline2"},
	}}
	txt := v.Text()
	if !strings.Contains(txt, "PROOF HOLDS") || !strings.Contains(txt, "abcdefgh") || !strings.Contains(txt, "line1") {
		t.Fatalf("text form wrong:\n%s", txt)
	}
	// Only the first log line shows in the summary.
	if strings.Contains(txt, "line2") {
		t.Fatal("text summary should keep one line of detail")
	}
}
