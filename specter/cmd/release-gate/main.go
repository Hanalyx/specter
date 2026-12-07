// Command release-gate is Specter's own release gate, governed by
// specs/spec-release-gate.spec.yaml.
//
//	release-gate run [--project-root DIR] [--binary PATH]
//	release-gate check-callers [--repo-root DIR]
//
// `release-gate run` proves two things before a release: every acceptance
// criterion of every project spec states both `inputs` and `expected_output`
// as non-empty mappings, and the strict coverage verdict comes from test
// evidence this run produced. `release-gate check-callers` proves that CI,
// the pre-release workflow and `make prerelease` call the gate in a form that
// cannot skip it or ignore its failure.
//
// This package owns flags, filesystem access, processes and output. The pure
// analysis is in internal/releasegate. `make release-gate` builds this command
// and runs `release-gate run` from specter/.
//
// @spec spec-release-gate
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const usage = `usage:
  release-gate run [--project-root DIR] [--binary PATH]
  release-gate check-callers [--repo-root DIR]

run            the release gate. Defaults: the working directory as the
               project root and bin/specter under it. A relative --binary
               resolves against the project root.
check-callers  the structural guard over ci.yml, pre-release-test.yml and
               specter/Makefile. Default: the parent of the working directory.

Exit codes: 0 pass, 1 fail, 2 usage error.
`

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}

// dispatch runs the command with args (without the program name) and returns
// the process exit code.
func dispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return mainRun(args[1:], stdout, stderr)
	case "check-callers":
		return mainCheckCallers(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "release-gate: unknown command %q\n\n%s", args[0], usage)
	return 2
}

func mainRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", ".", "project root (default: the working directory)")
	binary := fs.String("binary", "bin/specter", "candidate specter binary; relative paths resolve against the project root")
	if code, done := parseFlags(fs, args, stderr); done {
		return code
	}
	root, err := resolveRoot(*projectRoot)
	if err != nil {
		fmt.Fprintf(stderr, "release-gate: --project-root: %v\n", err)
		return 2
	}
	bin := *binary
	if bin == "" {
		fmt.Fprintln(stderr, "release-gate: --binary must not be empty")
		return 2
	}
	if !filepath.IsAbs(bin) {
		bin = filepath.Join(root, bin)
	}
	return runGate(root, filepath.Clean(bin), stdout, stderr)
}

func mainCheckCallers(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check-callers", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repoRoot := fs.String("repo-root", "..", "repository root (default: the parent of the working directory)")
	if code, done := parseFlags(fs, args, stderr); done {
		return code
	}
	root, err := resolveRoot(*repoRoot)
	if err != nil {
		fmt.Fprintf(stderr, "release-gate: --repo-root: %v\n", err)
		return 2
	}
	return checkCallers(root, stdout)
}

// parseFlags parses a subcommand's flags. It reports done with the exit code
// when the run should stop: 0 after -h, 2 on a usage error.
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, true
		}
		return 2, true
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "release-gate %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return 2, true
	}
	return 0, false
}
