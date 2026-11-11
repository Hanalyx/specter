// Package annotation defines the pure shared annotation grammar API.
// This file is test-phase scaffolding: all operations return zero values.
package annotation

// Record is a recognized marker and its ordered verbatim candidate tokens.
// Raw and Valid are parallel arrays, including invalid and duplicate candidates.
type Record struct {
	Tag   string   `json:"tag"`
	Line  int      `json:"line"`
	Raw   []string `json:"raw,omitempty"`
	Valid []bool   `json:"valid,omitempty"`
}

// Pair holds a complete valid spec ID and AC ID, in that order.
type Pair [2]string

// Result preserves records and valid candidates without selecting evidence.
// Pairs is populated only by name extraction. Complete applies only to bodies.
type Result struct {
	Records    []Record `json:"records,omitempty"`
	ValidSpecs []string `json:"valid_specs,omitempty"`
	ValidACs   []string `json:"valid_acs,omitempty"`
	Pairs      []Pair   `json:"pairs,omitempty"`
	Complete   bool     `json:"complete,omitempty"`
}

// ValidSpecID validates the entire supplied schema spec ID.
func ValidSpecID(string) bool { return false }

// ValidACID validates the entire supplied schema criterion ID.
func ValidACID(string) bool { return false }

// Source recognizes only line-start markers after ASCII horizontal indentation.
func Source(string) Result { return Result{} }

// Body recognizes all markers per line and reports marker completeness.
func Body(string) Result { return Result{} }

// Name extracts ordered valid pairs from runner-name text.
func Name(string) Result { return Result{} }
