package redgreen

import (
	"encoding/json"
	"fmt"
	"strings"
)

// JSON renders the machine-readable form.
func (v Verdict) JSON() string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// Markdown renders the PR-comment card: compact, honest, paste-ready.
func (v Verdict) Markdown() string {
	var b strings.Builder
	head := "❌ **redgreen: the proof did not hold**"
	if v.OK {
		head = "✅ **redgreen: red/green proof holds**"
	}
	fmt.Fprintf(&b, "%s\n\n", head)
	fmt.Fprintf(&b, "base %s → head %s\n\n", short(v.Base), short(v.Head))
	fmt.Fprintf(&b, "| phase | result | detail |\n|---|---|---|\n")
	for _, p := range v.Phases {
		mark := map[Outcome]string{Pass: "✅", Fail: "❌", BuildFail: "🚫", Skipped: "➖", Timeout: "⏱", Error: "⚠️"}[p.Outcome]
		detail := p.Detail
		if len(detail) > 300 {
			detail = detail[:300] + "…"
		}
		if detail != "" {
			detail = strings.ReplaceAll(detail, "\n", "<br>")
			detail = strings.ReplaceAll(detail, "|", "\\|")
		}
		fmt.Fprintf(&b, "| %s %s | %s | %s |\n", mark, p.Phase, p.Duration, detail)
	}
	fmt.Fprintf(&b, "\n<details><summary>commands</summary>\n\n```\n")
	for _, p := range v.Phases {
		if p.Command != "" {
			fmt.Fprintf(&b, "%s: %s\n", p.Phase, p.Command)
		}
	}
	fmt.Fprintf(&b, "```\n</details>\n")
	return b.String()
}

// Text renders the terminal form (no colors here; the CLI wraps it).
func (v Verdict) Text() string {
	var b strings.Builder
	head := "PROOF FAILED"
	if v.OK {
		head = "PROOF HOLDS"
	}
	fmt.Fprintf(&b, "redgreen %s  (base %s → head %s)\n", head, short(v.Base), short(v.Head))
	for _, p := range v.Phases {
		fmt.Fprintf(&b, "  %-7s %-10s %-8s %s\n", p.Phase, p.Outcome, p.Duration, firstLine(p.Detail))
	}
	return b.String()
}

func short(ref string) string {
	if len(ref) > 8 {
		return ref[:8]
	}
	return ref
}

func firstLine(s string) string {
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
