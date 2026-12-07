package releasegate

// Caller file paths, relative to the repository root.
const (
	CIWorkflow         = ".github/workflows/ci.yml"
	PreReleaseWorkflow = ".github/workflows/pre-release-test.yml"
	MakefilePath       = "specter/Makefile"
)

// CallerFiles carries the three caller files' contents. A nil field is a file
// the caller could not read; that failure is the caller's to report, and the
// checks that need the file are skipped.
type CallerFiles struct {
	CI         []byte
	PreRelease []byte
	Makefile   []byte
}

// Violation is one structural failure in one caller file.
type Violation struct {
	File   string
	Reason string
}

// CheckCallers applies C-07 to all three callers and C-08 to the
// pre-release job that runs the gate.
func CheckCallers(in CallerFiles) []Violation {
	var out []Violation
	add := func(file string, reasons ...string) {
		for _, r := range reasons {
			out = append(out, Violation{File: file, Reason: r})
		}
	}

	var ci *workflow
	if in.CI != nil {
		w, problems := parseWorkflow(CIWorkflow, in.CI)
		add(CIWorkflow, problems...)
		if w != nil {
			ci = w
			_, violations := checkGateWorkflow(w)
			add(CIWorkflow, violations...)
		}
	}

	if in.PreRelease != nil {
		w, problems := parseWorkflow(PreReleaseWorkflow, in.PreRelease)
		add(PreReleaseWorkflow, problems...)
		if w != nil {
			gs, violations := checkGateWorkflow(w)
			add(PreReleaseWorkflow, violations...)
			if gs != nil {
				major := ""
				if ci != nil {
					var problem string
					major, problem = ciNodeMajor(ci)
					if problem != "" {
						add(PreReleaseWorkflow, problem)
					}
				}
				add(PreReleaseWorkflow, checkToolchain(w, gs, major)...)
			}
		}
	}

	if in.Makefile != nil {
		add(MakefilePath, checkMakefile(string(in.Makefile))...)
	}
	return out
}
