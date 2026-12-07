// Package releasegate holds the pure analysis behind cmd/release-gate,
// Specter's own release gate (specs/spec-release-gate.spec.yaml).
//
// Every function here works on bytes or paths the caller already read or
// resolved. Nothing here reads the filesystem, starts a process, parses
// flags or prints. cmd/release-gate owns all of that.
//
// @spec spec-release-gate
package releasegate

import (
	"fmt"
	"sort"

	"gopkg.in/yaml.v3"
)

// FieldFailure is one C-02 failure: a field of one AC that is not a mapping
// with at least one key. Kind is absent, null, empty, scalar or sequence.
type FieldFailure struct {
	File   string
	SpecID string
	ACID   string
	Field  string
	Kind   string
}

// SpecResult is what CheckSpec found in one spec file.
type SpecResult struct {
	// SpecID is the spec's id, or "?" when it has none. ACIDs lists its AC
	// ids in declaration order. Both are empty when Problems is not.
	SpecID string
	ACIDs  []string
	Fields []FieldFailure
	// Problems are C-01 failures: the file is not valid YAML, has no spec
	// mapping, or is not shaped so that its ACs can be read.
	Problems []string
}

// CheckSpec reads one spec file's content as YAML nodes and applies C-02 to
// every AC. A typed struct cannot tell an absent key from a null, an empty
// mapping, a scalar or a sequence, so this reads nodes.
func CheckSpec(file string, data []byte) SpecResult {
	var r SpecResult
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		r.Problems = append(r.Problems, "invalid YAML: "+err.Error())
		return r
	}
	top := docRoot(&doc)
	if top == nil || top.Kind != yaml.MappingNode {
		r.Problems = append(r.Problems, "no spec mapping")
		return r
	}
	specNode, n := lookup(top, "spec")
	specNode = deref(specNode)
	if n == 0 || specNode == nil || specNode.Kind != yaml.MappingNode {
		r.Problems = append(r.Problems, "no spec mapping")
		return r
	}
	if n > 1 {
		r.Problems = append(r.Problems, "the spec key occurs more than once")
		return r
	}
	specID, ok := scalar(specNode, "id")
	if !ok || specID == "" {
		specID = "?"
	}
	r.SpecID = specID

	acs, n := lookup(specNode, "acceptance_criteria")
	acs = deref(acs)
	if n == 0 || isNull(acs) {
		return r
	}
	if acs.Kind != yaml.SequenceNode {
		r.Problems = append(r.Problems, "spec.acceptance_criteria is not a sequence")
		return r
	}
	for i, item := range acs.Content {
		ac := deref(item)
		if ac == nil || ac.Kind != yaml.MappingNode {
			r.Problems = append(r.Problems, fmt.Sprintf("acceptance criterion %d is not a mapping", i+1))
			continue
		}
		acID, ok := scalar(ac, "id")
		if !ok || acID == "" {
			acID = fmt.Sprintf("#%d", i+1)
		}
		r.ACIDs = append(r.ACIDs, acID)
		for _, field := range []string{"inputs", "expected_output"} {
			v, count := lookup(ac, field)
			if count > 1 {
				r.Problems = append(r.Problems, fmt.Sprintf("%s/%s: key %s occurs more than once", specID, acID, field))
				continue
			}
			if kind := fieldKind(v, count); kind != "" {
				r.Fields = append(r.Fields, FieldFailure{File: file, SpecID: specID, ACID: acID, Field: field, Kind: kind})
			}
		}
	}
	return r
}

// fieldKind classifies a field value. It returns "" for a mapping with at
// least one key, which is the only form C-02 accepts.
func fieldKind(v *yaml.Node, count int) string {
	if count == 0 {
		return "absent"
	}
	v = deref(v)
	switch {
	case v == nil || isNull(v):
		return "null"
	case v.Kind == yaml.ScalarNode:
		return "scalar"
	case v.Kind == yaml.SequenceNode:
		return "sequence"
	case v.Kind == yaml.MappingNode:
		if effectiveKeyCount(v, 0) == 0 {
			return "empty"
		}
		return ""
	}
	return "scalar"
}

// SortFieldFailures orders failures as C-02 requires: by file, then by AC id
// with digit runs compared by value, then inputs before expected_output.
func SortFieldFailures(fs []FieldFailure) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.ACID != b.ACID {
			return NaturalLess(a.ACID, b.ACID)
		}
		return fieldOrder(a.Field) < fieldOrder(b.Field)
	})
}

func fieldOrder(field string) int {
	if field == "inputs" {
		return 0
	}
	return 1
}
