// @spec spec-coverage
package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Hanalyx/specter/internal/coverage"
)

// Keep each record on one physical line in the human-readable report.
func singleLine(value string) string {
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}

func missingEvidenceText(items []coverage.MissingEvidence) string {
	if len(items) == 0 {
		return "none"
	}
	labels := make([]string, 0, len(items))
	for _, item := range items {
		label := strings.ReplaceAll(item.Kind, "_", " ")
		if item.ACID != "" {
			label = item.ACID + " " + label
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, ", ")
}

func printConstraintEvidence(w io.Writer, rows []coverage.ConstraintEvidence) {
	fmt.Fprintln(w, "\nConstraint evidence")
	for _, row := range rows {
		fmt.Fprintf(w, "%s  %s  %s\n", row.SpecID, row.ConstraintID, singleLine(row.Description))
		switch row.Policy {
		case coverage.PolicyUndeclared:
			fmt.Fprintln(w, "  Policy: No policy declared")
		case coverage.PolicyRequired:
			fmt.Fprintln(w, "  Policy: Evidence required")
		case coverage.PolicyWaived:
			fmt.Fprintf(w, "  Policy: Waived (%s)\n", singleLine(row.EvidenceWaiverReason))
		}
		if len(row.CitedBy) == 0 {
			fmt.Fprintln(w, "  Cited by: none")
		}
		for _, citation := range row.CitedBy {
			fmt.Fprintf(w, "  Cited by: %s\n", citation.ACID)
			if len(citation.Annotations) == 0 {
				fmt.Fprintln(w, "    Annotation: none recorded")
			}
			for _, loc := range citation.Annotations {
				fmt.Fprintf(w, "    Annotation: %s:%d\n", singleLine(loc.Path), loc.Line)
			}
			if len(citation.RunResults) == 0 {
				fmt.Fprintln(w, "    Run result: none recorded")
			}
			for _, run := range citation.RunResults {
				fmt.Fprintf(w, "    Run result: %s (stream: %s)\n", singleLine(run.Status), singleLine(run.Stream))
			}
			switch citation.Approval.State {
			case "dated":
				fmt.Fprintf(w, "    Approval: %s\n", citation.Approval.Date)
			case "missing":
				fmt.Fprintln(w, "    Approval: missing dated approval")
			case "not_gated":
				fmt.Fprintln(w, "    Approval: not gated")
			}
		}
		fmt.Fprintf(w, "  Missing: %s\n", missingEvidenceText(row.Missing))
	}
}
