package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const doctorReportFormat = "specter.doctor.v1"

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type doctorFinding struct {
	File    string `json:"file,omitempty"`
	Rule    string `json:"rule"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

type doctorReport struct {
	Format   string          `json:"format"`
	Checks   []doctorCheck   `json:"checks"`
	Findings []doctorFinding `json:"findings"`
}

type doctorDelta struct {
	New       []doctorFinding `json:"new"`
	Fixed     []doctorFinding `json:"fixed"`
	Unchanged []doctorFinding `json:"unchanged"`
}

var yamlSourceLine = regexp.MustCompile(`(?m)(^yaml: line |^  line |already defined at line )[0-9]+`)

func (f doctorFinding) identityMessage() string {
	if f.Rule == "yaml_syntax" {
		return yamlSourceLine.ReplaceAllString(f.Message, "${1}#")
	}
	return f.Message
}

// The parser reports sibling required fields at their containing mapping.
// Include the message to distinguish them. Source lines may shift between runs.
func compareDoctorFindings(a, b doctorFinding) int {
	return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Path, b.Path), cmp.Compare(a.identityMessage(), b.identityMessage()))
}

func doctorFile(path, root string) string {
	if filepath.IsAbs(path) && root != "" {
		if rel, err := filepath.Rel(root, path); err == nil {
			path = rel
		}
	}
	return filepath.ToSlash(path)
}

func readDoctorBaseline(path string) ([]doctorFinding, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var report doctorReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, err
	}
	if report.Format != doctorReportFormat || report.Findings == nil || len(report.Checks) == 0 {
		return nil, fmt.Errorf("expected a saved doctor --json report (%s)", doctorReportFormat)
	}
	for _, f := range report.Findings {
		if f.Rule == "" || f.Message == "" {
			return nil, fmt.Errorf("finding lacks a rule or message")
		}
	}
	return sortedDoctorFindings(report.Findings), nil
}

func sortedDoctorFindings(findings []doctorFinding) []doctorFinding {
	slices.SortStableFunc(findings, compareDoctorFindings)
	return slices.CompactFunc(findings, func(a, b doctorFinding) bool { return compareDoctorFindings(a, b) == 0 })
}

func diffDoctorFindings(before, now []doctorFinding) doctorDelta {
	d := doctorDelta{New: []doctorFinding{}, Fixed: []doctorFinding{}, Unchanged: []doctorFinding{}}
	for len(before) > 0 && len(now) > 0 {
		switch c := compareDoctorFindings(before[0], now[0]); {
		case c < 0:
			d.Fixed = append(d.Fixed, before[0])
			before = before[1:]
		case c > 0:
			d.New = append(d.New, now[0])
			now = now[1:]
		default:
			d.Unchanged = append(d.Unchanged, now[0])
			before = before[1:]
			now = now[1:]
		}
	}
	d.Fixed = append(d.Fixed, before...)
	d.New = append(d.New, now...)
	return d
}

func renderDoctorReport(w io.Writer, report doctorReport, baseline []doctorFinding, jsonOutput bool) error {
	report.Findings = sortedDoctorFindings(report.Findings)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if baseline == nil {
		return encoder.Encode(report)
	}
	d := diffDoctorFindings(baseline, report.Findings)
	if jsonOutput {
		return encoder.Encode(struct {
			Format string      `json:"format"`
			Delta  doctorDelta `json:"delta"`
		}{"specter.doctor.diff.v1", d})
	}
	for _, g := range []struct {
		name  string
		items []doctorFinding
	}{{"New", d.New}, {"Fixed", d.Fixed}, {"Unchanged", d.Unchanged}} {
		if _, err := fmt.Fprintf(w, "%s (%d)\n", g.name, len(g.items)); err != nil {
			return err
		}
		if g.name == "Unchanged" {
			continue
		}
		for _, f := range g.items {
			if _, err := fmt.Fprintf(w, "  [%q] %q %q %q\n", f.Rule, f.File, f.Path, f.Message); err != nil {
				return err
			}
		}
	}
	return nil
}
