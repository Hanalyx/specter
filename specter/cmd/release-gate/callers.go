package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Hanalyx/specter/internal/releasegate"
)

// checkCallers is `release-gate check-callers`, the structural guard of C-07
// and C-08. It reads the three caller files under the repository root, each
// only after it resolves inside that root (C-09), and leaves the analysis to
// releasegate.CheckCallers. root must be resolved. It returns the process
// exit code.
func checkCallers(root string, out io.Writer) int {
	var lines []string
	report := func(file, reason string) {
		lines = append(lines, fmt.Sprintf("caller: %s: %s", file, reason))
	}
	read := func(rel string) []byte {
		path, err := containedPath(root, rel)
		if err != nil {
			report(rel, "not read: "+boundaryCause(err))
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			report(rel, "cannot read: "+causeOf(err))
			return nil
		}
		if data == nil {
			data = []byte{}
		}
		return data
	}

	in := releasegate.CallerFiles{
		CI:         read(releasegate.CIWorkflow),
		PreRelease: read(releasegate.PreReleaseWorkflow),
		Makefile:   read(releasegate.MakefilePath),
	}
	for _, v := range releasegate.CheckCallers(in) {
		report(v.File, v.Reason)
	}

	for _, l := range lines {
		fmt.Fprintln(out, l)
	}
	if len(lines) > 0 {
		fmt.Fprintln(out, "check-callers: FAIL")
		return 1
	}
	fmt.Fprintln(out, "check-callers: PASS")
	return 0
}
