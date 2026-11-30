// @spec spec-coverage
package main

import (
	"fmt"
	"io"

	"github.com/Hanalyx/specter/internal/coverage"
)

func printConstraintEvidence(w io.Writer, rows []coverage.ConstraintEvidence) {
	fmt.Fprintln(w, "\nConstraint evidence")
	for _, row := range rows {
		fmt.Fprintf(w, "%s  %s  %s\n", row.SpecID, row.ConstraintID, row.Description)
		if len(row.CitedBy) == 0 {
			fmt.Fprintln(w, "  Cited by: none")
		}
		for _, citation := range row.CitedBy {
			fmt.Fprintf(w, "  Cited by: %s\n", citation.ACID)
			if len(citation.Annotations) == 0 {
				fmt.Fprintln(w, "    Annotation: none recorded")
			}
			for _, loc := range citation.Annotations {
				fmt.Fprintf(w, "    Annotation: %s:%d\n", loc.Path, loc.Line)
			}
			if len(citation.RunResults) == 0 {
				fmt.Fprintln(w, "    Run result: none recorded")
			}
			for _, run := range citation.RunResults {
				fmt.Fprintf(w, "    Run result: %s (stream: %s)\n", run.Status, run.Stream)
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
	}
}
