// Pre-push hook script generation and diff-classification logic for
// `init --install-hook`. The on-disk hook is a small shell script that
// invokes `specter pre-push-check` (a hidden subcommand); the actual
// classification logic lives in the pure ShouldBlockPush function so it
// can be tested without spawning git.
//
// @spec spec-manifest
package manifest

import (
	"fmt"
	"strings"

	"github.com/Hanalyx/specter/internal/textfmt"
)

// PushDiffSummary describes a single push's diff in terms the hook needs to
// decide block vs. allow. Implementation files are .go / .ts / .js / .py /
// etc; test files match *_test.* / *.test.*; spec files end in .spec.yaml;
// doc files are .md or under docs/. AnnotationDelta is true when an added or
// removed source line in any file category has a shared Source grammar record,
// including an empty payload or invalid candidate. Diff headers and context
// lines do not count; recognition does not establish language comment syntax.
type PushDiffSummary struct {
	ImplFilesChanged  []string
	TestFilesChanged  []string
	DocFilesChanged   []string
	SpecFilesChanged  []string
	OtherFilesChanged []string
	FormattingOnly    []string
	AnnotationDelta   bool
	// CompareFailures names each implementation file whose base and head
	// could not be compared, with the reason. Every entry is also in
	// ImplFilesChanged: a comparison that cannot be made counts, C-37.
	CompareFailures []string
	// FailureDetails preserves the path and reason separately for reports.
	FailureDetails []PushCompareFailure
}

// PushCompareFailure identifies a failed blob read or content comparison.
type PushCompareFailure struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ShouldBlockPush decides whether the pre-push hook should reject the push.
//
// The rule (AC-28): block if and only if the diff includes implementation
// file changes AND no annotation delta. Pure docs / spec / test changes are
// always allowed; impl changes paired with an added or removed Source record
// in any file category are allowed, even with an empty or invalid payload.
//
// Rationale: the gate encourages tracing code changes to specifications.
// It observes annotation changes without validating test evidence or requiring
// the changed record to be in a test file.
func ShouldBlockPush(diff PushDiffSummary) bool {
	if len(diff.ImplFilesChanged) == 0 {
		return false
	}
	return !diff.AnnotationDelta
}

// PrePushHookScript returns the shell script body written to
// .git/hooks/pre-push. Wrapped in shell-comment markers
// (`# specter:begin v1` / `# specter:end`) so re-running `init --install-hook`
// replaces only the fenced region. HTML-comment markers (used in the AI
// instruction files) would be invalid shell syntax — `<!--` parses as a
// `<` redirection and would cause every push to fail with a syntax error.
//
// The script delegates classification to `specter pre-push-check`, which
// reads git's pre-push stdin format (one line per ref) and exits non-zero
// when ShouldBlockPush returns true.
//
// When `specter` is not on the PATH the hook runs with, the hook fails
// closed (C-22): it exits 1, writes nothing to stdout, and tells the user on
// stderr how to fix the PATH and how to skip the check on purpose. Every
// non-comment line quotes its expansions; the only one is "$@". A failed
// check exits 1 at once, so user lines after the fenced region cannot mask
// a blocked push. The check gets -- before "$@", so a remote named like a
// flag, such as --help, reaches it as an operand and is still checked.
//
// `git push --no-verify` skips this hook entirely — that's git's behavior,
// not Specter's. Documented in the hook script comments for AC-29.
func PrePushHookScript() string {
	const body = `# Specter pre-push hook (v0.11+).
#
# Blocks pushes that change implementation files without adding or removing
# a Source-recognized @spec / @ac record in any file category. Empty or invalid
# payloads count. Bypass with: git push --no-verify
#
# Reads git's standard pre-push stdin format and delegates to
# 'specter pre-push-check' for the diff analysis. When specter is not on the
# PATH that git uses, the hook blocks the push rather than letting it pass
# unchecked.

if ! command -v specter >/dev/null 2>&1; then
  echo "specter pre-push hook: 'specter' was not found on PATH; push blocked." >&2
  echo "  Install Specter, or add the directory that holds it to the PATH that git uses, then push again." >&2
  echo "  To skip this check on purpose, run: git push --no-verify" >&2
  exit 1
fi

# Stop here when the check blocks, so lines after the fenced region cannot
# turn a blocked push into exit 0. The -- keeps a remote name that starts
# with - from being read as a flag.
specter pre-push-check -- "$@" || exit 1
`
	markers := ShellMarkers("v1")
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString(markers.Begin)
	b.WriteString("\n")
	b.WriteString(body)
	b.WriteString(markers.End)
	b.WriteString("\n")
	return b.String()
}

// IsImplFile reports whether path looks like an implementation source file
// (.go, .ts/.tsx, .js/.jsx, .py, .rs, .java, .c/.cc/.cpp/.h/.hpp). Test files
// (matching *_test.* or *.test.*) and spec files (*.spec.yaml) are excluded.
func IsImplFile(path string) bool {
	if isTestFile(path) || isSpecFile(path) || isDocFile(path) {
		return false
	}
	for _, ext := range []string{".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".java", ".c", ".cc", ".cpp", ".h", ".hpp"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

func isTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go") ||
		strings.HasSuffix(path, "_test.py") ||
		strings.HasSuffix(path, ".test.ts") ||
		strings.HasSuffix(path, ".test.tsx") ||
		strings.HasSuffix(path, ".test.js") ||
		strings.HasSuffix(path, ".test.jsx") ||
		strings.HasSuffix(path, ".spec.ts") ||
		strings.HasSuffix(path, ".spec.tsx") ||
		strings.HasSuffix(path, ".spec.js")
}

func isSpecFile(path string) bool {
	return strings.HasSuffix(path, ".spec.yaml") || strings.HasSuffix(path, ".spec.yml")
}

func isDocFile(path string) bool {
	return strings.HasSuffix(path, ".md") || strings.HasPrefix(path, "docs/")
}

// FormatBlockedPushMessage renders the human-facing message printed to stderr
// when ShouldBlockPush returns true. Names the impl files and points at the
// likely fix.
func FormatBlockedPushMessage(diff PushDiffSummary) string {
	var b strings.Builder
	b.WriteString("specter pre-push: push blocked\n\n")
	b.WriteString(fmt.Sprintf("  %d implementation file(s) changed but no @spec / @ac annotation delta found:\n", len(diff.ImplFilesChanged)))
	for _, f := range diff.ImplFilesChanged {
		b.WriteString("    - " + textfmt.SingleLine(f) + "\n")
	}
	if len(diff.CompareFailures) > 0 {
		b.WriteString("\n  These files could not be compared against their pushed base, so they count as changed:\n")
		for _, f := range diff.CompareFailures {
			b.WriteString("    could not compare " + textfmt.SingleLine(f) + "\n")
		}
	}
	b.WriteString("\n  Either add a test that annotates the affected ACs, or push with `git push --no-verify` to bypass.\n")
	return b.String()
}
