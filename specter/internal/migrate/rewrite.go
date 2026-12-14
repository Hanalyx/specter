// Package migrate applies known-safe schema-drift rewrites to spec YAML
// files. Drives `specter doctor --fix`.
//
// Pure functions. No CLI deps, no I/O. The CLI layer handles file reads/
// writes; this package takes bytes and returns bytes.
//
// Extending the rewrite table: add an entry to `rewrites` below. Each
// rewrite has a predicate (does this parse-error match?) and an apply
// function (transforms YAML bytes; may refuse with a reason). Keeping
// this as a table rather than branching code makes the v0.10+ migration
// surface easy to audit and extend.
//
// @spec spec-doctor
package migrate

import (
	"bytes"
	"io"
	"reflect"
	"regexp"
	"strings"

	"github.com/Hanalyx/specter/internal/coverage"
	"gopkg.in/yaml.v3"
)

// Result is the output of Apply — the potentially-rewritten YAML plus the
// list of rewrite names that fired and any rewrites that were matched
// but refused (Unhandled). Both lists are empty when no parse error
// matched any rewrite.
type Result struct {
	Content   []byte
	Applied   []string
	Unhandled []UnhandledRewrite
}

// UnhandledRewrite names a (rewrite, file-shape) pair that the migrate
// engine declined to apply because the line-based deletion would corrupt
// the file. Spec-doctor C-15 (v0.12 review fix). The CLI surfaces these
// in the `doctor --fix` summary as `needs manual edit` entries.
type UnhandledRewrite struct {
	Rewrite string
	Reason  string
}

// rewrite describes one known-safe transformation.
//
// apply returns (content, applied, unhandledReason). When unhandledReason
// is non-empty, the rewrite predicate matched but the YAML shape is
// structurally unsafe for line-based deletion — caller should record it
// as Unhandled and leave the content alone. When unhandledReason is empty
// and applied=true, the content was rewritten. applied=false with empty
// reason means the rewrite found nothing to do (no-op).
type rewrite struct {
	name    string
	matches func(coverage.ParseErrorEntry) bool
	apply   func([]byte) (content []byte, applied bool, unhandledReason string)
}

// Extracts the field name from the standard "Unknown field 'X'" message
// the parser emits for additionalProperties violations.
var unknownFieldRE = regexp.MustCompile(`Unknown field '([^']+)'`)

// rewrites is the known-safe rewrite table. Order matters only when
// multiple rewrites could match the same error — currently they don't.
var rewrites = []rewrite{
	{
		name: "strip-trust-level",
		matches: func(e coverage.ParseErrorEntry) bool {
			if e.Type != "additionalProperties" {
				return false
			}
			m := unknownFieldRE.FindStringSubmatch(e.Message)
			return len(m) == 2 && m[1] == "trust_level"
		},
		apply: stripTrustLevel,
	},
}

// Apply consults the rewrite table for every parse error and applies each
// matching rewrite at most once per YAML body. Returns the (possibly
// unchanged) content plus the list of rewrite names that fired and any
// rewrites that were matched but refused due to unsafe YAML shape.
//
// C-11: known-safe rewrites, applied in-place.
// C-15: rewrites that match but encounter unsafe shapes refuse with a
// reason instead of producing a corrupted file.
func Apply(content []byte, parseErrors []coverage.ParseErrorEntry) (Result, error) {
	result := Result{Content: content}
	seen := map[string]bool{}

	for _, e := range parseErrors {
		for _, rw := range rewrites {
			if seen[rw.name] {
				continue
			}
			if !rw.matches(e) {
				continue
			}
			newContent, applied, reason := rw.apply(result.Content)
			if reason != "" {
				result.Unhandled = append(result.Unhandled, UnhandledRewrite{
					Rewrite: rw.name,
					Reason:  reason,
				})
				seen[rw.name] = true
				continue
			}
			if !applied {
				continue
			}
			result.Content = newContent
			result.Applied = append(result.Applied, rw.name)
			seen[rw.name] = true
		}
	}
	return result, nil
}

// stripTrustLevel removes only the dedicated source lines for spec.trust_level.
// Verify the entire candidate before returning it to either preview or apply.
func stripTrustLevel(content []byte) ([]byte, bool, string) {
	reader := yaml.NewDecoder(bytes.NewReader(content))
	sourceLines := strings.Split(string(content), "\n")
	var lines []int
	var documents []trustLevelDocument
	for {
		var doc yaml.Node
		err := reader.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			return content, false, "yaml parse failed: " + err.Error()
		}
		line, reason := docTrustLevelLine(sourceLines, &doc)
		if reason != "" {
			return content, false, reason
		}
		if line > 0 {
			lines = append(lines, line)
		}
		documents = append(documents, trustLevelDocument{original: doc, remove: line > 0})
	}
	if len(lines) == 0 {
		return content, false, ""
	}
	result := deleteSourceLines(sourceLines, lines)
	if !preservesOtherValues(result, documents) {
		return content, false, "removing trust_level would change other YAML data"
	}
	return result, true, ""
}

type trustLevelDocument struct {
	original yaml.Node
	remove   bool
}

func preservesOtherValues(candidate []byte, documents []trustLevelDocument) bool {
	reader := yaml.NewDecoder(bytes.NewReader(candidate))
	for _, doc := range documents {
		var want, got any
		if doc.original.Decode(&want) != nil || reader.Decode(&got) != nil {
			return false
		}
		if doc.remove {
			root, _ := want.(map[string]any)
			spec, ok := root["spec"].(map[string]any)
			if !ok {
				return false
			}
			// Decoding expands aliases. Other uses of this mapping must still
			// compare equal to their values before the rewrite.
			delete(spec, "trust_level")
		}
		if !reflect.DeepEqual(got, want) {
			return false
		}
	}
	var extra yaml.Node
	return reader.Decode(&extra) == io.EOF
}

// docTrustLevelLine inspects one document and returns the key-node
// source line for the `spec.trust_level` key. Returns (0, "") when the
// key is absent. Unsafe source shapes return a reason for manual editing.
func docTrustLevelLine(sourceLines []string, doc *yaml.Node) (int, string) {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return 0, ""
	}
	root := doc.Content[0]
	spec := findMappingValue(root, "spec")
	if spec == nil || spec.Kind != yaml.MappingNode {
		return 0, ""
	}
	keyNode, val := findMappingKeyValue(spec, "trust_level")
	if val == nil {
		return 0, ""
	}
	if spec.Style&yaml.FlowStyle != 0 {
		return 0, "trust_level belongs to a flow mapping"
	}
	if keyNode.Anchor != "" || val.Anchor != "" {
		return 0, "trust_level key or value carries an anchor"
	}
	if val.Kind != yaml.ScalarNode {
		switch val.Kind {
		case yaml.SequenceNode:
			return 0, "trust_level value is not a scalar (sequence)"
		case yaml.MappingNode:
			return 0, "trust_level value is not a scalar (mapping)"
		case yaml.AliasNode:
			return 0, "trust_level value is not a scalar (alias)"
		default:
			return 0, "trust_level value is not a scalar"
		}
	}
	if val.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return 0, "trust_level uses a block scalar"
	}
	if keyNode.Line != val.Line || !entryOccupiesOneSourceLine(sourceLines, keyNode, val) {
		return 0, "trust_level value spans multiple lines"
	}
	return keyNode.Line, ""
}

// deleteSourceLines returns content with the (1-based) line numbers in
// lineNums removed. All other bytes are byte-preserved. C-17 line-
// targeted deletion mechanism: callers obtain lineNums from yaml.v3
// Node.Line so string-literal contents of the source are never touched.
func deleteSourceLines(sourceLines []string, lineNums []int) []byte {
	skip := make(map[int]bool, len(lineNums))
	for _, n := range lineNums {
		skip[n] = true
	}
	out := make([]string, 0, len(sourceLines))
	for i, line := range sourceLines {
		if skip[i+1] { // i is 0-based; yaml.v3 Line is 1-based
			continue
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, "\n"))
}

// Reparse the physical line as a standalone YAML entry. An open quote is
// incomplete even when its next line starts with a hash. A continued plain
// scalar parses on its first line but has a different value in the full file.
func entryOccupiesOneSourceLine(lines []string, key, value *yaml.Node) bool {
	if key.Line < 1 || key.Line > len(lines) {
		return false
	}
	line := strings.TrimSuffix(lines[key.Line-1], "\r")
	if strings.ContainsAny(line, "\r\u0085\u2028\u2029") {
		return false
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(line), &doc) != nil || len(doc.Content) != 1 {
		return false
	}
	entry := doc.Content[0]
	if entry.Kind != yaml.MappingNode || len(entry.Content) != 2 {
		return false
	}
	lineKey, lineValue := entry.Content[0], entry.Content[1]
	return lineKey.Kind == yaml.ScalarNode && lineKey.Tag == key.Tag && lineKey.Value == key.Value &&
		lineValue.Kind == yaml.ScalarNode && lineValue.Tag == value.Tag && lineValue.Value == value.Value
}

// findMappingValue returns the value Node for a given key in a Mapping
// Node, or nil if the key is absent or m is not a mapping.
func findMappingValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Kind == yaml.ScalarNode && k.Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// findMappingKeyValue is findMappingValue but also returns the key Node
// (so callers can inspect the key's source position via Line/Column).
func findMappingKeyValue(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Kind == yaml.ScalarNode && k.Value == key {
			return k, m.Content[i+1]
		}
	}
	return nil, nil
}
