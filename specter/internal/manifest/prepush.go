// Pre-push hook helpers: parse git's pre-push stdin format, detect
// annotation deltas in unified-diff output, and roll the result into a
// PushDiffSummary that ShouldBlockPush can consume.
//
// All functions here are pure (no I/O). The CLI subcommand
// `specter pre-push-check` shells out to git and feeds the results in.
//
// @spec spec-manifest
package manifest

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Hanalyx/specter/internal/annotation"
)

// ZeroSha is git's "no commit" sentinel. Used as the remote sha for new
// branches and as the local sha for deleted branches.
const ZeroSha = "0000000000000000000000000000000000000000"

// validShaRE constrains LocalSha and RemoteSha to git's canonical 40-char
// lowercase hex form. Without this guard, a sha-shaped token from stdin
// could carry a leading `--` and flow into `git diff --name-only X..Y`
// as a flag rather than a ref. Refer to the pre-push hook contract: git
// emits 40-char hex (or all-zeros sentinel) on every line; anything else
// is malformed input and we reject it.
var validShaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// PushSpec describes one ref being pushed, parsed from a single line of
// git's pre-push stdin format: `local_ref local_sha remote_ref remote_sha`.
type PushSpec struct {
	LocalRef  string
	LocalSha  string
	RemoteRef string
	RemoteSha string
}

// ParsePushSpecs reads git's pre-push stdin (one line per ref, four
// space-separated tokens) and returns the parsed specs in order.
// Empty input returns an empty slice with nil error. Malformed lines
// (wrong token count, or sha fields not matching the canonical 40-char
// hex form) return an error.
func ParsePushSpecs(r io.Reader) ([]PushSpec, error) {
	var specs []PushSpec
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		tokens := strings.Fields(line)
		if len(tokens) != 4 {
			return nil, fmt.Errorf("pre-push line must have 4 fields (local_ref local_sha remote_ref remote_sha), got %d: %q", len(tokens), line)
		}
		// Reject sha fields that don't match git's 40-char hex form.
		// This is the canonical input shape from `git push`'s stdin.
		if !validShaRE.MatchString(tokens[1]) {
			return nil, fmt.Errorf("pre-push line has malformed local_sha %q (expected 40-char hex)", tokens[1])
		}
		if !validShaRE.MatchString(tokens[3]) {
			return nil, fmt.Errorf("pre-push line has malformed remote_sha %q (expected 40-char hex)", tokens[3])
		}
		specs = append(specs, PushSpec{
			LocalRef:  tokens[0],
			LocalSha:  tokens[1],
			RemoteRef: tokens[2],
			RemoteSha: tokens[3],
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read pre-push stdin: %w", err)
	}
	return specs, nil
}

// HasAnnotationDelta reports whether the unified-diff output contains any
// added or removed line recognized by the shared Source annotation grammar.
// Headers (+++ / ---) and context lines (no leading + or -) are ignored.
// Exactly one diff prefix is removed, preserving source indentation and spacing.
//
// Either tag alone counts, including empty payloads and invalid candidates,
// across every file category. This recognizes supplied text without lexing a
// language, validating references, or requiring complete spec/AC evidence.
func HasAnnotationDelta(diff string) bool {
	for _, line := range strings.Split(diff, "\n") {
		if len(line) == 0 {
			continue
		}
		// Skip diff file headers.
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if line[0] != '+' && line[0] != '-' {
			continue
		}
		// `+` or `-` followed by the line content.
		body := line[1:]
		if len(annotation.Source(body).Records) > 0 {
			return true
		}
	}
	return false
}

// SummarizePushDiff combines file categorization (IsImplFile / isTestFile /
// isSpecFile / isDocFile), the C-37 content rule, and HasAnnotationDelta
// into one PushDiffSummary that ShouldBlockPush can consume directly.
//
// A modified implementation file goes in FormattingOnly when its base and
// head are the same file after canonical formatting. It counts, with the
// reason recorded in CompareFailures, when the comparison could not be
// made: a blob that could not be read, or a side that does not parse. An
// added or deleted file stays without a reason, and so does a file in a
// language with no canonical form, because nothing was attempted that
// could fail. A FileChange with no Status counts too.
func SummarizePushDiff(changes []FileChange, diff string) PushDiffSummary {
	var s PushDiffSummary
	for _, c := range changes {
		f := c.Path
		switch {
		case isTestFile(f):
			s.TestFilesChanged = append(s.TestFilesChanged, f)
		case isSpecFile(f):
			s.SpecFilesChanged = append(s.SpecFilesChanged, f)
		case isDocFile(f):
			s.DocFilesChanged = append(s.DocFilesChanged, f)
		case IsImplFile(f):
			reason := c.ReadError
			if reason == "" && c.Status == 'M' {
				same, err := formatOnly(f, c.Base, c.Head)
				if err != nil {
					reason = err.Error()
				} else if same {
					s.FormattingOnly = append(s.FormattingOnly, f)
					continue
				}
			}
			if reason != "" {
				s.FailureDetails = append(s.FailureDetails, PushCompareFailure{Path: f, Reason: reason})
				s.CompareFailures = append(s.CompareFailures, f+": "+reason)
			}
			s.ImplFilesChanged = append(s.ImplFilesChanged, f)
		default:
			s.OtherFilesChanged = append(s.OtherFilesChanged, f)
		}
	}
	s.AnnotationDelta = HasAnnotationDelta(diff)
	return s
}
