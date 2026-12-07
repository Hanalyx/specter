// @spec spec-coverage
package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/textfmt"
)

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
		fmt.Fprintf(w, "%s  %s  %s\n", row.SpecID, row.ConstraintID, textfmt.SingleLine(row.Description))
		switch row.Policy {
		case coverage.PolicyUndeclared:
			fmt.Fprintln(w, "  Policy: No policy declared")
		case coverage.PolicyRequired:
			fmt.Fprintln(w, "  Policy: Evidence required")
		case coverage.PolicyWaived:
			fmt.Fprintf(w, "  Policy: Waived (%s)\n", textfmt.SingleLine(row.EvidenceWaiverReason))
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
				fmt.Fprintf(w, "    Annotation: %s:%d\n", textfmt.SingleLine(loc.Path), loc.Line)
			}
			if len(citation.RunResults) == 0 {
				fmt.Fprintln(w, "    Run result: none recorded")
			}
			for _, run := range citation.RunResults {
				fmt.Fprintf(w, "    Run result: %s (stream: %s)\n", textfmt.SingleLine(run.Status), textfmt.SingleLine(run.Stream))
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
