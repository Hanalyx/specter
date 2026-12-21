package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
	specdiff "github.com/Hanalyx/specter/internal/diff"
	"github.com/Hanalyx/specter/internal/explain"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/migrate"
	"github.com/Hanalyx/specter/internal/parser"
	"github.com/Hanalyx/specter/internal/resolver"
	"github.com/Hanalyx/specter/internal/reverse"
	"github.com/Hanalyx/specter/internal/schema"
	specsync "github.com/Hanalyx/specter/internal/sync"
	"github.com/Hanalyx/specter/internal/textfmt"
	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
)

var version = "dev"

const issuesURL = "https://github.com/Hanalyx/specter/issues/new?template=bug_report.md"

// ---------------------------------------------------------------------------
// Shared constants — extracted to avoid duplication and magic values.
// ---------------------------------------------------------------------------

const specFileExt = ".spec.yaml"

var testFileExts = []string{".test.ts", ".test.tsx", ".test.js", ".test.py", "_test.go", "_test.py"}

var validSyncPhases = map[string]bool{"parse": true, "resolve": true, "check": true, "coverage": true}

const watchDebounce = 150 * time.Millisecond

const maxDescLen = 50

// The coverage-contract exit codes, registered in docs/EXIT_CODES.md section 1.
// Named rather than computed at the call site: `spec-sync` AC-17 refuses an
// os.Exit argument it cannot resolve, so a computed code makes the set of codes
// the binary can emit unknowable to the registry scan and C-12 unenforceable.
// The refusal is the point. It fired on the first draft of this change.
const (
	exitCoverageNoTest       = 2
	exitCoverageApprovalGate = 3
)

// exitDiffBreaking is the code `specter diff --exit-code` returns on a breaking
// change. It sits in the orchestration band, 10 to 19, per docs/EXIT_CODES.md,
// and is the first code allocated from it. spec-diff C-14.
const exitDiffBreaking = 10

// exitStreamValidation is the code a streams-block refusal returns. It is the
// first allocation from the evidence-stream band, 20 to 29, per
// docs/EXIT_CODES.md. spec-coverage C-44.
//
// It never preempts a gate that shipped before it. The shared verdict orders
// it last, so a workspace that also fails an older gate exits with that gate's
// code and the stream violations are still reported.
const exitStreamValidation = 20

const exitDiscovery = 78

var errDiscovery = errors.New("incomplete discovery")

// noSpecsMessage is used by parse/resolve/sync when discovery turns up
// nothing. Explains where specter looked and what to try next — users often
// keep specs in a non-default directory and need the hint.
func noSpecsMessage() string {
	m, manifestRoot, _ := loadManifest()
	return noSpecsMessageWithManifest(m, manifestRoot)
}

func noSpecsMessageWithManifest(m *manifest.Manifest, manifestRoot string) string {
	var searched string
	if manifestRoot == "" {
		searched = "current directory and subdirectories (no specter.yaml found)"
	} else {
		searched = fmt.Sprintf("%q (from specter.yaml)", m.SpecsDir())
	}
	return fmt.Sprintf(
		"No .spec.yaml files found.\n\n"+
			"  Searched: %s\n"+
			"  Extension: .spec.yaml (literal)\n\n"+
			"What to try next:\n"+
			"  • Generate draft specs from existing code:   specter reverse src/\n"+
			"  • Scaffold from a template:                   specter init --template api-endpoint\n"+
			"  • Point specter at a different directory:     add specs_dir to specter.yaml\n",
		searched,
	)
}

// errSilent is returned from RunE when diagnostics have already been printed
// to stderr. Cobra will set exit code 1 without printing anything extra
// (because SilenceErrors is true on the root command).
var errSilent = fmt.Errorf("")

// ---------------------------------------------------------------------------
// CLI spinner — writes to stderr so it never interferes with --json or file
// output. Suppressed when stderr is not a terminal (pipes, CI).
// ---------------------------------------------------------------------------

type spinner struct {
	msg    chan string
	done   chan struct{}
	active bool
}

func newSpinner(initial string) *spinner {
	// Suppress in non-interactive environments (pipes, CI, dumb terminals).
	if os.Getenv("CI") != "" || os.Getenv("TERM") == "dumb" || os.Getenv("NO_COLOR") != "" {
		return &spinner{active: false}
	}
	// Quick isatty check via os.Stderr.Stat — character device = terminal.
	if fi, err := os.Stderr.Stat(); err != nil || (fi.Mode()&os.ModeCharDevice) == 0 {
		return &spinner{active: false}
	}
	s := &spinner{
		msg:    make(chan string, 4),
		done:   make(chan struct{}),
		active: true,
	}
	go s.run(initial)
	return s
}

func (s *spinner) run(initial string) {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	msg := initial
	i := 0
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			fmt.Fprintf(os.Stderr, "\r\033[K") // clear the spinner line
			return
		case m := <-s.msg:
			msg = m
		case <-tick.C:
			fmt.Fprintf(os.Stderr, "\r\033[K%s %s", frames[i%len(frames)], msg)
			i++
		}
	}
}

// update changes the spinner message without stopping it.
func (s *spinner) update(msg string) {
	if !s.active {
		return
	}
	s.msg <- msg
}

// stop clears the spinner line and terminates the goroutine.
func (s *spinner) stop() {
	if !s.active {
		return
	}
	s.active = false
	close(s.done)
}

func main() {
	// Catch unexpected panics and print a pre-filled bug report link.
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			fmt.Fprintf(os.Stderr, "\n\nUnexpected error: %v\n", r)
			fmt.Fprintf(os.Stderr, "This looks like a bug in Specter. Please report it:\n")
			fmt.Fprintf(os.Stderr, "  %s\n\n", bugReportURL(fmt.Sprintf("panic: %v\n\nStack trace:\n```\n%s```", r, stack)))
			os.Exit(70)
		}
	}()

	root := &cobra.Command{
		Use:     "specter",
		Short:   "A type system for specs",
		Long:    "Specter validates, links, and type-checks .spec.yaml files the way tsc validates .ts files.",
		Version: version,
	}
	root.SilenceUsage = true
	root.SilenceErrors = true

	// v0.13 C7: suppress the auto-generated `specter help` subcommand.
	// `-h`/`--help` and per-subcommand `--help` cover the help surface
	// without a redundant subcommand cluttering the root listing.
	root.SetHelpCommand(&cobra.Command{
		Use:    "no-help",
		Hidden: true,
	})

	root.AddCommand(parseCmd())
	root.AddCommand(resolveCmd())
	root.AddCommand(checkCmd())
	root.AddCommand(classifyCmd())
	root.AddCommand(coverageCmd())
	root.AddCommand(syncCmd())
	root.AddCommand(reverseCmd())
	root.AddCommand(initCmd())
	root.AddCommand(doctorCmd())
	root.AddCommand(explainCmd())
	root.AddCommand(watchCmd())
	root.AddCommand(diffCmd())
	root.AddCommand(ingestCmd())
	root.AddCommand(feedbackCmd())
	root.AddCommand(prePushCheckCmd())

	if err := root.Execute(); err != nil {
		// errSilent is our sentinel for "command already printed diagnostics
		// to stderr; don't append anything." Used by every subcommand's RunE.
		// Everything else is a Cobra-surfaced error (unknown command, bad
		// flag, wrong args) that we DO need to print — SilenceErrors=true
		// suppresses Cobra's own printing of them, so we have to do it.
		if errors.Is(err, errDiscovery) {
			os.Exit(exitDiscovery)
		}
		if err != errSilent {
			fmt.Fprintf(os.Stderr, "error: %s\n", err.Error())
			fmt.Fprintln(os.Stderr, "\nRun `specter --help` to see available commands.")
		}
		os.Exit(1)
	}
}

// bugReportURL returns a pre-filled GitHub issue URL with version, OS, command,
// and Go runtime info already populated in the issue body.
func bugReportURL(context string) string {
	// Redact full paths from args — keep only the subcommand + flags.
	args := os.Args
	cmd := "specter"
	if len(args) > 1 {
		cmd = "specter " + strings.Join(args[1:], " ")
	}

	body := fmt.Sprintf(
		"**Specter version:** %s\n"+
			"**OS / arch:** %s/%s\n"+
			"**Go runtime:** %s\n"+
			"**Command run:** `%s`\n\n"+
			"**What happened:**\n%s\n\n"+
			"**Expected behavior:**\n<!-- what did you expect? -->\n\n"+
			"**Steps to reproduce:**\n1.\n2.\n3.\n\n"+
			"**Spec file (if relevant):**\n```yaml\n\n```\n",
		version,
		runtime.GOOS, runtime.GOARCH,
		runtime.Version(),
		cmd,
		context,
	)
	return issuesURL + "&body=" + url.QueryEscape(body)
}

// feedbackCmd opens (or prints) a pre-filled GitHub issue URL.
func feedbackCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "feedback",
		Short: "Open a pre-filled GitHub issue to report a bug or request a feature",
		Long: `Opens a GitHub issue form pre-filled with your Specter version, OS, and
Go runtime. Describe the bug or feature request in the form.

If your browser does not open automatically, copy and paste the printed URL.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			link := bugReportURL("<!-- describe what went wrong -->")
			opened := tryOpenBrowser(link)
			if opened {
				fmt.Println("Opening GitHub issue form in your browser...")
			} else {
				fmt.Println("Copy and open this URL in your browser to file a report:")
				fmt.Println()
			}
			fmt.Println(link)
			return nil
		},
	}
}

// tryOpenBrowser attempts to open url in the default browser.
// Returns true if the open command was launched successfully.
func tryOpenBrowser(link string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "linux":
		cmd = exec.Command("xdg-open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		return false
	}
	return cmd.Start() == nil
}

// --- Helpers ---

// pluralize returns word with a trailing "s" when n != 1.
// Used by reverse's summary line (C-13) and other count-aware output.
func pluralize(word string, n int) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// Commands that enforce complete discovery supply their already-loaded
// manifest and a destination for walk errors. Other callers scan best effort.
type discoveryConfig struct {
	manifest *manifest.Manifest
	root     string
	testRoot string // nonempty when scoped test discovery follows the manifest
	walkErr  *error
}

func discoverySettings(config []discoveryConfig) discoveryConfig {
	if len(config) != 0 {
		return config[0]
	}
	m, root, _ := loadManifest()
	return discoveryConfig{manifest: m, root: root}
}

func discoverSpecs(config ...discoveryConfig) []string {
	settings := discoverySettings(config)
	// Without specter.yaml, doctor walks from the working directory (spec-doctor C-10).
	root := "."
	workspace := "."
	if settings.root != "" {
		// Keep the usual relative paths at the workspace root. From below it,
		// use the loaded manifest's directory for I/O and glob matching.
		cwd, err := os.Getwd()
		if err != nil {
			return discoveryMatches(nil, err, settings.walkErr)
		}
		if settings.root != cwd {
			workspace = settings.root
		}
		root = filepath.Join(workspace, settings.manifest.SpecsDir())
	}
	patterns := settings.manifest.ExcludePatterns()
	skip := func(path, _ string) bool {
		path, _ = filepath.Rel(workspace, path) // both come from the same walk
		return manifestExcludesDir(patterns, filepath.ToSlash(path), filepath.Base(path)) ||
			strings.HasPrefix(path, filepath.Join("tests", "fixtures")) ||
			strings.HasPrefix(path, "testdata")
	}
	files, err := walkMatchingFiles(root, skip, nil, func(path string, _ bool) bool {
		return strings.HasSuffix(path, specFileExt)
	})
	// A configured specs directory may not have been created yet. Never
	// turn a missing entry below a readable root into a completed walk.
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) && pathErr.Path == root && errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return discoveryMatches(files, err, settings.walkErr)
}

// specFilesOutside lists the spec files under the current directory that lie
// outside specsDir, for init's warning (spec-manifest C-45). It is default
// spec discovery run from the current directory, so it skips what that walk
// skips: the default settings.exclude list, testdata, and tests/fixtures. It
// reads no file contents and does not follow symlinked directories. Paths are
// relative, use `/` separators, and are sorted by their raw bytes. A sibling
// such as specs-old/ is outside specs/.
func specFilesOutside(specsDir string) []string {
	inside := filepath.ToSlash(filepath.Clean(specsDir))
	if inside == "." {
		return nil
	}
	var out []string
	for _, f := range discoverSpecs(discoveryConfig{manifest: manifest.Defaults()}) {
		path := filepath.ToSlash(filepath.Clean(f))
		if path == inside || strings.HasPrefix(path, inside+"/") {
			continue
		}
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

// Test patterns, exclusions, and diagnostics use paths relative to the walk root.
// The paths returned by the walk remain usable for reading the matched files.
func (d discoveryConfig) testPath(path string) string {
	if d.testRoot == "" {
		return path
	}
	relative, _ := filepath.Rel(d.testRoot, path) // both come from the same walk
	return relative
}

func discoverTestFiles(glob string, config ...discoveryConfig) []string {
	settings := discoverySettings(config)
	patterns := settings.manifest.ExcludePatterns()
	selection := testSelection{pattern: glob, excluded: func(path, name string) bool {
		return manifestExcludesDir(patterns, filepath.ToSlash(path), name)
	}}
	root := settings.testRoot
	if root == "" {
		root = "."
	}
	workspaceDir := func(predicate func(string, string) bool) func(string, string) bool {
		if settings.testRoot == "" {
			return predicate
		}
		return func(path, _ string) bool {
			relative := settings.testPath(path)
			return predicate(relative, filepath.Base(relative))
		}
	}
	files, err := walkMatchingFiles(root, workspaceDir(selection.skipDir), workspaceDir(selection.excluded), func(path string, isDir bool) bool {
		return !isDir && selection.matches(settings.testPath(path))
	})
	if glob != "" {
		slices.Sort(files)
	}
	return discoveryMatches(files, err, settings.walkErr)
}

// selectTestFiles applies the CLI override, manifest globs, or default test walk.
func selectTestFiles(override string, discovery discoveryConfig) []string {
	globs := discovery.manifest.Settings.TestsGlob
	if override != "" || len(globs) == 0 {
		return discoverTestFiles(override, discovery)
	}
	var files []string
	seen := make(map[string]bool)
	for _, glob := range globs {
		matches := discoverTestFiles(glob, discovery)
		if discovery.walkErr != nil && *discovery.walkErr != nil {
			return nil
		}
		for _, path := range matches {
			if !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
		}
	}
	return files
}

func discoveryMatches(files []string, err error, walkErr *error) []string {
	if walkErr != nil {
		*walkErr = err
		if err != nil {
			return nil
		}
	}
	return files
}

func printParseWarnings(warnings []string) {
	for _, message := range warnings {
		fmt.Fprintln(os.Stderr, "warn:", message)
	}
}

func parseCLI(data []byte) parser.ParseResult {
	result := parser.ParseSpec(string(data))
	printParseWarnings(result.Warnings)
	return result
}

func parseAllSpecs(files []string) ([]resolver.SpecInput, []schema.SpecAST, bool) {
	inputs, specs, _, hasErrors := parseAllSpecsDetailed(files)
	return inputs, specs, hasErrors
}

// parseAllSpecsDetailed is parseAllSpecs with the per-file parse errors
// collected in structured form. The v0.9.0 coverage JSON contract surfaces
// these to the VS Code extension so the sidebar can distinguish "no specs
// yet" from "specs present but failed to parse" — see spec-coverage C-10.
func parseAllSpecsDetailed(files []string) ([]resolver.SpecInput, []schema.SpecAST, []coverage.ParseErrorEntry, bool) {
	var inputs []resolver.SpecInput
	var specs []schema.SpecAST
	var parseErrors []coverage.ParseErrorEntry
	hasErrors := false

	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", file, err)
			hasErrors = true
			parseErrors = append(parseErrors, coverage.ParseErrorEntry{
				File:    file,
				Type:    "io",
				Message: err.Error(),
			})
			continue
		}
		result := parseCLI(data)
		if result.OK {
			inputs = append(inputs, resolver.SpecInput{Spec: *result.Value, File: file})
			specs = append(specs, *result.Value)
		} else {
			hasErrors = true
			fmt.Fprintf(os.Stderr, "FAIL %s\n", file)
			for _, e := range result.Errors {
				fmt.Fprintf(os.Stderr, "  error [%s] %s: %s\n", e.Type, e.Path, e.Message)
				parseErrors = append(parseErrors, coverage.ParseErrorEntry{
					File:    file,
					Path:    e.Path,
					Type:    e.Type,
					Message: e.Message,
					Line:    e.Line,
					Column:  e.Column,
				})
			}
		}
	}

	return inputs, specs, parseErrors, hasErrors
}

// --- Commands ---

func parseCmd() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "parse [files...]",
		Short: "Parse and validate .spec.yaml files against the canonical schema",
		RunE: func(cmd *cobra.Command, args []string) error {
			// C-31: surface a rejected manifest before the run reports
			// anything computed against defaults.
			m, workspace := warnManifestRejected()

			files := args
			discover := len(files) == 0 || files[0] == ""
			if discover {
				files = discoverSpecs(discoveryConfig{manifest: m, root: workspace})
			}
			if len(files) == 0 {
				fmt.Print(noSpecsMessage())
				return errSilent
			}

			hasErrors := false
			for _, file := range files {
				data, err := os.ReadFile(file)
				if discover && filepath.IsAbs(file) {
					file, _ = filepath.Rel(workspace, file) // display discovered paths from the manifest
				}
				if err != nil {
					fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", file, err)
					hasErrors = true
					continue
				}

				result := parseCLI(data)

				// C-11: the verdict is taken before the rendering branch, so
				// the two modes cannot disagree about it. It used to be set
				// inside the text branch only, and the JSON branch continued
				// past it.
				if !result.OK {
					hasErrors = true
				}

				if jsonOutput {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					_ = enc.Encode(map[string]interface{}{"file": file, "ok": result.OK, "value": result.Value, "errors": result.Errors})
					continue
				}

				if result.OK {
					fmt.Printf("PASS %s — %s@%s\n", file, result.Value.ID, result.Value.Version)
				} else {
					fmt.Fprintf(os.Stderr, "FAIL %s\n", file)
					for _, e := range result.Errors {
						fmt.Fprintf(os.Stderr, "  error [%s] %s: %s\n", e.Type, e.Path, e.Message)
					}
				}
			}

			if hasErrors {
				return errSilent
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	return cmd
}

func resolveCmd() *cobra.Command {
	var jsonOutput, dotOutput, mermaidOutput bool
	cmd := &cobra.Command{
		Use:   "resolve",
		Short: "Build and validate the spec dependency graph",
		RunE: func(cmd *cobra.Command, args []string) error {
			// C-31: surface a rejected manifest before the graph is built
			// against defaults.
			m, root := warnManifestRejected()

			files := discoverSpecs(discoveryConfig{manifest: m, root: root})
			if len(files) == 0 {
				fmt.Print(noSpecsMessage())
				return errSilent
			}

			inputs, _, hasErrors := parseAllSpecs(files)
			if hasErrors {
				fmt.Fprintln(os.Stderr, "\nFix parse errors before resolving dependencies.")
				return errSilent
			}

			var specsDir string
			if root != "" {
				specsDir = filepath.Join(root, m.SpecsDir())
				if cwd, err := os.Getwd(); err == nil {
					if rel, err := filepath.Rel(cwd, specsDir); err == nil {
						specsDir = rel
					}
				}
			}
			graph := resolver.ResolveSpecsInDir(inputs, specsDir)
			var nodeIDs []string
			if dotOutput || mermaidOutput {
				nodeIDs = slices.Sorted(maps.Keys(graph.Nodes))
			}

			if jsonOutput {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(graph)
			} else if dotOutput {
				fmt.Println("digraph specs {")
				fmt.Println("  rankdir=BT;")
				for _, id := range nodeIDs {
					fmt.Printf("  %q;\n", id)
				}
				for _, e := range graph.Edges {
					label := ""
					if e.VersionRange != "" {
						label = fmt.Sprintf(" [label=%q]", e.VersionRange)
					}
					fmt.Printf("  %q -> %q%s;\n", e.From, e.To, label)
				}
				fmt.Println("}")
			} else if mermaidOutput {
				// C-09: Mermaid flowchart output (renders natively in GitHub PRs)
				fmt.Println("graph BT")
				for _, id := range nodeIDs {
					node := graph.Nodes[id]
					fmt.Printf("    %s[\"%s@%s\"]\n", id, id, node.Spec.Version)
				}
				for _, e := range graph.Edges {
					if e.VersionRange != "" {
						fmt.Printf("    %s -->|\"%s\"| %s\n", e.From, e.VersionRange, e.To)
					} else {
						fmt.Printf("    %s --> %s\n", e.From, e.To)
					}
				}
			} else {
				fmt.Printf("Spec Graph: %d specs, %d dependencies\n\n", len(graph.Nodes), len(graph.Edges))
				if len(graph.TopologicalOrder) > 0 {
					fmt.Println("Resolution order:")
					for _, id := range graph.TopologicalOrder {
						node := graph.Nodes[id]
						var deps []string
						for _, e := range graph.Edges {
							if e.From == id {
								deps = append(deps, e.To)
							}
						}
						depStr := ""
						if len(deps) > 0 {
							depStr = " -> " + strings.Join(deps, ", ")
						}
						fmt.Printf("  %s@%s%s\n", id, node.Spec.Version, depStr)
					}
					fmt.Println()
				}
			}

			if len(graph.Diagnostics) == 0 {
				// Plain-English footer belongs on stdout only for the default
				// human-readable format. When the user asked for a structured
				// format (--dot, --mermaid, --json) stdout must be pure so the
				// output pipes cleanly to dot / mmdc / jq. The "no issues"
				// status is implicit in the successful exit code.
				if !dotOutput && !mermaidOutput && !jsonOutput {
					fmt.Println("No dependency issues found.")
				}
				return nil
			}
			// JSON already carries every diagnostic in the graph document.
			if !jsonOutput {
				for _, d := range graph.Diagnostics {
					fmt.Fprintf(os.Stderr, "error [%s] %s\n", d.Kind, d.Message)
					// C-10: dangling-reference suggestions
					if d.Kind == "dangling_reference" {
						if len(d.Suggestions) > 0 {
							fmt.Fprintf(os.Stderr, "  did you mean: %s\n", strings.Join(d.Suggestions, ", "))
						}
						if d.SuggestedFixPath != "" {
							fmt.Fprintf(os.Stderr, "  fix: create %s with `id: %s`\n", d.SuggestedFixPath, d.MissingDep)
						}
					}
				}
			}
			return errSilent
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	cmd.Flags().BoolVar(&dotOutput, "dot", false, "Output graph in DOT format")
	cmd.Flags().BoolVar(&mermaidOutput, "mermaid", false, "Output graph in Mermaid format (renders in GitHub PRs)")

	// v0.13 C4: register `resolve dependents <spec-id>` as a flat
	// sub-subcommand. Bare `specter resolve` (no sub-subcommand)
	// preserves the v1.x build-and-validate behavior — backward
	// compat. Future operations (`dependencies`, `cycles`, `roots`)
	// follow the same pattern. Architectural note: graph queries
	// MUST NOT be implemented as flags on `resolve` (e.g.
	// `--dependents`) — they MUST land as sub-subcommands here.
	cmd.AddCommand(resolveDependentsCmd())
	return cmd
}

// resolveDependentsCmd is the `specter resolve dependents` subcommand
// (spec-resolve 1.2.0 C-11/C-12). Reverse traversal of the dependency
// graph: returns the specs whose depends_on includes the given spec id.
func resolveDependentsCmd() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "dependents <spec-id>",
		Short: "List specs that depend on the given spec",
		Long: `Reverse traversal of the dependency graph: returns all specs whose
depends_on includes the given spec id (direct dependents only).

Exit code 0 even when no dependents exist (an empty set is a valid result);
exit code non-zero only when the spec id does not exist in the resolved graph.

Future operations (` + "`dependencies`" + `, ` + "`cycles`" + `, ` + "`roots`" + `) will land as sibling
subcommands. Graph queries do not surface as flags on ` + "`resolve`" + ` —
they nest here as sub-subcommands.

Example:
  specter resolve dependents spec-parse   # show what depends on spec-parse`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			specID := args[0]

			// C-31: this sub-subcommand discovers specs the same way its
			// parent does, so it discards a rejected manifest the same way
			// and needs the same warning. The notice goes to stderr, so
			// --json output stays clean.
			warnManifestRejected()

			files := discoverSpecs()
			if len(files) == 0 {
				fmt.Print(noSpecsMessage())
				return errSilent
			}
			inputs, _, hasErrors := parseAllSpecs(files)
			if hasErrors {
				fmt.Fprintln(os.Stderr, "\nFix parse errors before resolving dependencies.")
				return errSilent
			}

			graph := resolver.ResolveSpecs(inputs)

			dependents, err := resolver.DependentsOf(graph, specID)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				return errSilent
			}

			if jsonOutput {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]any{
					"spec_id":    specID,
					"dependents": dependents,
				})
				return nil
			}

			for _, d := range dependents {
				fmt.Println(d)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}

// checkExitVerdict maps a finished check run to its process exit. Per the
// documented check contract, a run that reports one or more error-severity
// diagnostics fails; warning and info do not. The count it reads is already
// routed by tier (spec-check C-02) and already upgraded by `--strict` (C-07),
// so the rule lives in one place and this function never restates it.
//
// spec-check C-14: `check` and `check --json` both end on this function, which
// is what makes their exit codes equal for the same run. A second copy of the
// rule in either branch is the defect C-14 exists to close, so keep it at one.
func checkExitVerdict(result *checker.CheckResult) error {
	if result.Summary.Errors > 0 {
		return errSilent
	}
	return nil
}

func checkCmd() *cobra.Command {
	var jsonOutput bool
	var tierOverride int
	var strict bool
	var testAnnotations bool
	var concrete bool
	cmd := &cobra.Command{
		Use:   "check [<spec-id>[:<ac-id>]]",
		Short: "Run type-checking rules across the spec graph",
		RunE: func(cmd *cobra.Command, args []string) error {
			report := newScopedCheckReport(args)
			refuse := func(kind string, err error) error {
				fmt.Fprintln(os.Stderr, "error:", err)
				return renderCheckResult(earlyCheckResult(strict, checker.CheckDiagnostic{
					Kind: kind, Severity: "error", Message: err.Error(),
				}), false, 0, jsonOutput, report)
			}
			target, err := parseTarget(args)
			if err != nil {
				return refuse("unknown_scope", err)
			}
			m, manifestRoot, mErr := loadManifestWithNotices()
			if target != nil && mErr != nil {
				return refuse("manifest_error", mErr)
			}
			var walkErr error
			discovery := discoveryConfig{manifest: m, root: manifestRoot, walkErr: &walkErr}
			files := discoverSpecs(discovery)
			if walkErr != nil {
				return refuseCheckDiscovery(jsonOutput, strict, walkErr, report)
			}
			inputs, specs, hasErrors := parseAllSpecs(files)
			if hasErrors {
				// AC-46: parseAllSpecs already named every violation on
				// stderr. The document says the run stopped, and why.
				return renderCheckResult(earlyCheckResult(strict, checker.CheckDiagnostic{
					Kind:     "parse_error",
					Severity: "error",
					Message:  "one or more specs failed to parse; the schema violations are on stderr",
				}), false, 0, jsonOutput, report)
			}

			if target != nil {
				report.Target, report.Structural.Lookup, err = locateTarget(inputs, *target, manifestRoot)
				if err != nil {
					return refuse("unknown_scope", err)
				}
				inputs = checkTargetInputs(inputs, *target)
			}
			graph := resolver.ResolveSpecs(inputs)
			resolverErrors := 0
			for _, d := range graph.Diagnostics {
				if d.Severity == "error" {
					fmt.Fprintf(os.Stderr, "error [%s] %s\n", d.Kind, d.Message)
					resolverErrors++
				} else if d.Severity == "warning" {
					fmt.Fprintf(os.Stderr, "warn [%s] %s\n", d.Kind, d.Message)
				}
			}
			if report != nil {
				report.Structural.Resolution = "resolved"
			}
			if resolverErrors > 0 {
				if report != nil {
					report.Structural.Resolution = "failed"
				}
				fmt.Fprintf(os.Stderr, "\n%d resolver error(s) — fix dependency issues before running check\n", resolverErrors)
				// AC-46: the resolver's own diagnostics carry the document
				// rather than a synthesized summary of them. A consumer that
				// cannot resolve a reference wants the reference named.
				var rd []checker.CheckDiagnostic
				for _, d := range graph.Diagnostics {
					if d.Severity != "error" {
						continue
					}
					rd = append(rd, checker.CheckDiagnostic{
						Kind:     d.Kind,
						Severity: d.Severity,
						Message:  d.Message,
					})
				}
				return renderCheckResult(earlyCheckResult(strict, rd...), false, 0, jsonOutput, report)
			}

			if mErr != nil {
				// The stderr line stays: text mode's output is unchanged by
				// AC-46, which is about what stdout carries.
				return refuse("manifest_error", mErr)
			}

			// Tier conflict warnings (spec-manifest C-14, qualified because
			// spec-check C-14 elsewhere is a different constraint) and the
			// domain-tier assertion (C-35).
			//
			// JSON tier-conflict diagnostics: these were once computed after the checker
			// returned, printed by the text path, and counted separately at
			// the summary line, but never appended to result.Diagnostics, so
			// no JSON consumer saw them and the two modes disagreed on the
			// warning count. Appending them fixed that half.
			//
			// They are built here, before the check runs, because appending
			// them afterwards put them past the C-07 strict upgrade: both kept
			// severity warning under --strict and `check --strict` exited 0 on
			// a workspace spec-manifest C-35 says it should fail. Handing them
			// to CheckSpecs makes the upgrade own the complete set. Promoting
			// them here instead would be a private copy of the exemption list,
			// which is the shape C-07 now forbids.
			var extra []checker.CheckDiagnostic
			for _, tc := range manifest.CheckTierConflicts(specs, m) {
				extra = append(extra, checker.CheckDiagnostic{
					Kind:     "tier_conflict",
					Severity: "warning",
					Message:  tc.Message,
					SpecID:   tc.SpecID,
				})
			}
			extra = append(extra, manifest.DomainTierDiagnostics(specs, m)...)

			// C-09/C-10: collect test references and static forecasts before
			// the checker applies C-07. Annotation mode suppresses definite
			// misses. Unknown forecasts stay warnings even under --strict.
			if testAnnotations {
				if target != nil {
					discovery.testRoot = manifestRoot
				}
				testFiles := selectTestFiles("", discovery)
				if walkErr != nil {
					return refuseCheckDiscovery(jsonOutput, strict, walkErr, report)
				}
				contents := make(map[string]string, len(testFiles))
				for _, path := range testFiles {
					data, ok := readAnnotationFile(path)
					if !ok {
						continue
					}
					contents[discovery.testPath(path)] = string(data)
				}
				extra = append(extra, checker.TestDiagnostics(contents, specs, target, m.GoverningStrictness())...)
			}

			opts := &checker.CheckOptions{
				Target:           target,
				ExtraDiagnostics: extra,
				Strict:           strict || m.Settings.Strict,
				WarnOnDraft:      m.Settings.WarnOnDraft,
				// C-17: opt-in, and deliberately not derived from --strict or
				// from a manifest key. Both fields the rule reads are optional
				// in the schema, so a criterion without them is valid.
				Concrete: concrete,
			}
			if tierOverride > 0 {
				opts.TierOverride = tierOverride
			}

			// AC-46: the ordinary path ends at the same renderer the three
			// early returns use. One render site, so a state added later
			// cannot quietly acquire an empty stdout.
			if report != nil {
				report.Structural.AnnotationScan = testAnnotations
				report.Structural.Concrete = concrete
			}
			return renderCheckResult(checker.CheckSpecs(graph, opts), true, len(graph.Nodes), jsonOutput, report)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	cmd.Flags().IntVar(&tierOverride, "tier", 0, "Override tier enforcement level")
	cmd.Flags().BoolVar(&strict, "strict", false, "Promote warning and info diagnostics to errors (also set via settings.strict in specter.yaml). Does not run the test-annotation scan; use --test for that")
	cmd.Flags().BoolVar(&concrete, "concrete", false,
		"Report acceptance criteria carrying neither inputs nor expected_output (error at Tier 1, warning at Tier 2, info at Tier 3)")
	cmd.Flags().BoolVarP(&testAnnotations, "test", "t", false, "Cross-reference test-file @spec/@ac annotations against parsed specs")
	return cmd
}

// renderCheckResult is the single owner of the check document and the check
// verdict, spec-check C-14 and AC-46.
//
// A named function rather than a closure inside checkCmd, so the ownership is
// something a guard can name. Every exit from the command routes here: the
// three early returns that end a run before the structural rules execute, and
// the ordinary path. An encoder per early return would produce identical output
// for every input while leaving the next early return to be forgotten, which is
// how missing JSON diagnostics began.
//
// The document is written in full, then the exit code is taken from
// checkExitVerdict, the same function the text path ends on. The verdict is a
// function of the diagnostics the run produced, not of how they are rendered.
//
// reached says whether the run got as far as the checker. Text mode prints
// nothing to stdout when it did not, because stderr already carries the
// human-readable reason and a second account of it would change output that
// existing callers parse. --json writes the document either way, which is the
// point: missing JSON diagnostics is stdout being empty in exactly those states.
func renderCheckResult(result *checker.CheckResult, reached bool, nodeCount int, jsonOutput bool, report *scopedCheckReport) error {
	verdict := checkExitVerdict(result)
	if report != nil {
		result.Scope = &report.scope
		if reached {
			report.Structural.Status = "pass"
			if verdict != nil {
				report.Structural.Status = "fail"
			}
			count := len(result.Diagnostics)
			report.Structural.Findings = &count
		}
	}
	if jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(struct {
			*checker.CheckResult
			*scopedCheckReport
		}{result, report})
		return verdict
	}
	if report != nil {
		report.print()
	}
	if !reached {
		return verdict
	}
	if len(result.Diagnostics) == 0 {
		if report == nil {
			fmt.Printf("All %d specs passed structural checks.\n", nodeCount)
		}
		return verdict
	}
	for _, d := range result.Diagnostics {
		line := formatCheckDiagnostic(d)
		if report != nil {
			line = checkReportText(line)
		}
		fmt.Println(line)
	}
	fmt.Printf("\n%d error(s), %d warning(s), %d info\n", result.Summary.Errors, result.Summary.Warnings, result.Summary.Info)
	return verdict
}

func formatCheckDiagnostic(d checker.CheckDiagnostic) string {
	prefix := "error"
	if d.Severity == "warning" {
		prefix = "warn"
	} else if d.Severity == "info" {
		prefix = "info"
	}
	cid := ""
	if d.ConstraintID != "" {
		cid = " " + d.ConstraintID
	}
	ctype := ""
	if d.ConstraintType != "" {
		ctype = " (" + d.ConstraintType + ")"
	}
	return fmt.Sprintf("%s [%s] %s%s%s: %s", prefix, d.Kind, d.SpecID, cid, ctype, d.Message)
}

func discoveryMessage(err error) string {
	return fmt.Sprintf("discovery failed: %v", err)
}

func refuseCheckDiscovery(jsonOutput, strict bool, err error, report *scopedCheckReport) error {
	msg := discoveryMessage(err)
	fmt.Fprintln(os.Stderr, "error:", msg)
	result := earlyCheckResult(strict, checker.CheckDiagnostic{Kind: "discovery_error", Severity: "error", Message: msg})
	_ = renderCheckResult(result, false, 0, jsonOutput, report)
	return errDiscovery
}

// earlyCheckResult builds the document for a run that stopped before the
// structural rules ran, spec-check C-14 and AC-46.
//
// Routed through CheckSpecs rather than assembling a CheckResult here, for two
// reasons. The summary is computed by the one function allowed to compute it,
// which AC-45 asserts is called exactly once. And `strict` still governs, so a
// caller cannot get a different verdict for the same failure by adding a flag.
//
// An empty graph is deliberate: there are no specs to check. Every rule in
// CheckSpecs iterates the graph's nodes, so all of them produce nothing, and
// the diagnostics handed in are the whole document.
func earlyCheckResult(strict bool, diags ...checker.CheckDiagnostic) *checker.CheckResult {
	return checker.CheckSpecs(&resolver.SpecGraph{}, &checker.CheckOptions{
		Strict:           strict,
		ExtraDiagnostics: diags,
	})
}

// coverageGateInputs carries what the verdict needs from a run that measured.
// Nil means the run refused, so there is nothing to compute a verdict from.
type coverageGateInputs struct {
	selected       *scopedCoverage
	selectedCode   int
	specs          []schema.SpecAST
	results        *coverage.ResultsFile
	m              *manifest.Manifest
	strictness     string
	hasParseErrors bool
}

// renderCoverageResult is the single owner of the coverage document and the
// coverage verdict, spec-coverage C-10 and AC-74.
//
// Every return from coverageCmd routes here: the seven refusals and the
// ordinary path. An encoder per early return satisfies every observable
// assertion while leaving the next early return to be forgotten, which is how
// missing JSON diagnostics began.
//
// The verdict comes from coverageExitGates, called from exactly one site, so
// this stays a renderer WITH a verdict rather than a JSON wrapper around
// several. Two call sites would be two decisions for one workspace, which is
// how the text and JSON codes diverged in annotation gate exit status.
//
// renderText prints the human table. It runs only when the run measured and
// the format is text, which is what keeps text output byte-identical: a
// refusal has always printed to stderr alone.
// The document writer is a parameter so an encoder failure is reachable from a
// test. Writing straight to os.Stdout made the error branch unguarded: a
// mutation that discarded the error survived the whole suite, because nothing
// could make Encode fail through the CLI.
func renderCoverageResult(w io.Writer, jsonOutput bool, report *coverage.CoverageReport,
	gates *coverageGateInputs, renderText func(), refusal ...error) error {

	var violations []coverage.GateViolation
	var code int
	if gates != nil && gates.selected == nil && !gates.hasParseErrors {
		violations, code = decideCoverageGates(report, gates.specs, gates.results, gates.m, gates.strictness)
	}
	if jsonOutput {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		var document any = report
		if gates != nil && gates.selected != nil {
			document = gates.selected
		} else if report.SpecCandidatesCount < 0 {
			document = struct {
				*coverage.CoverageReport
				UnknownCount *int `json:"spec_candidates_count,omitempty"`
			}{CoverageReport: report}
		}
		if err := enc.Encode(document); err != nil {
			// Reported, not discarded. A dropped encoder error leaves a
			// caller with a truncated document and a verdict computed as
			// though it had been written whole, which is a worse lie than
			// the empty stdout this rule exists to remove.
			fmt.Fprintf(os.Stderr, "error: the coverage document could not be written: %v\n", err)
			return errSilent
		}
	}

	// A refusal. Nothing was measured, so there is no verdict to compute and
	// no table to print.
	if gates == nil {
		if len(refusal) > 0 {
			return refusal[0]
		}
		return errSilent
	}
	if gates.selected != nil {
		if !jsonOutput {
			gates.selected.print()
		}
		if gates.selectedCode == exitDiscovery {
			return errDiscovery
		}
		return coverageExitGates(nil, gates.selectedCode)
	}
	if !jsonOutput {
		if !gates.hasParseErrors && renderText != nil {
			renderText()
		}
		if report.Constraints != nil {
			printConstraintEvidence(w, report.Constraints)
		}
	}
	if gates.hasParseErrors {
		return errSilent
	}
	return coverageExitGates(violations, code)
}

// refuseCoverage renders one of the states that stop a run before it measures.
//
// The message is built once by the caller and used twice: printed to stderr as
// the human line it has always been, and carried in stop_reason.message. Two
// constructions of one sentence drift, and the drift is invisible because each
// surface is read by a different audience.
//
// The placeholders are set here rather than by each caller: entries is an
// empty list and never nil, because a nil slice marshals as `null` and C-10
// requires the key to carry an empty array.
func refuseCoverage(jsonOutput, showConstraints bool, kind coverage.StopKind, msg string, extraStderr ...string) error {
	report := coverageRefusal(showConstraints, kind, msg, 0, extraStderr...)
	return renderCoverageResult(os.Stdout, jsonOutput, report, nil, nil)
}

func refuseCoverageDiscovery(jsonOutput, showConstraints bool, err error, count int) error {
	report := coverageRefusal(showConstraints, coverage.StopUnmetPrecondition, discoveryMessage(err), count)
	return renderCoverageResult(os.Stdout, jsonOutput, report, nil, nil, errDiscovery)
}

func coverageRefusal(showConstraints bool, kind coverage.StopKind, msg string, count int, extraStderr ...string) *coverage.CoverageReport {
	fmt.Fprintf(os.Stderr, "error: %s\n", msg)
	for _, line := range extraStderr {
		fmt.Fprintln(os.Stderr, line)
	}
	report := &coverage.CoverageReport{
		SpecCandidatesCount: count,
		Entries:             []coverage.SpecCoverageEntry{},
		StopReason:          &coverage.StopReason{Kind: kind, Message: msg},
	}
	if showConstraints {
		report.Constraints = []coverage.ConstraintEvidence{}
	}
	return report
}

// coverageExitGates runs the coverage exit gates in the order C-38(b)
// requires, rule 1 before the tier arithmetic, and returns the error the
// command should return. Codes other than 1 exit the process directly, which
// is how they stay distinct for CI.
//
// There is one copy on purpose. The --json branch and the text path used to
// carry a gate sequence each, and the JSON one was missing the annotation
// rule: a workspace whose tier threshold was met exited 2 in text mode and 0
// under --json, so a CI consumer reading JSON got a green build on a workspace
// `coverage` fails. The JSON copy even carried a comment
// saying it mirrored the text checks, which was true when it was written.
func decideCoverageGates(report *coverage.CoverageReport, specs []schema.SpecAST,
	results *coverage.ResultsFile, m *manifest.Manifest, effectiveStrictness string) ([]coverage.GateViolation, int) {

	annotationDeclared := m != nil && m.Settings.Annotation != nil
	zeroTolerance := effectiveStrictness == "zero-tolerance"

	in := coverage.GateInputs{
		AnnotationDeclared: annotationDeclared,
		ZeroTolerance:      zeroTolerance,
		ThresholdFailing:   report.Summary.Failing,
		// C-44: taken off the report the builder produced, never recomputed
		// here. `sync` reads the same field, so the two surfaces cannot reach
		// different answers about one workspace.
		StreamValidationErrors: report.ResultsValidationErrors,
	}
	if annotationDeclared {
		in.AnnotationPermissive = m.Settings.Annotation.Permissive
		in.AnnotationRuleViolations = coverage.AnnotationRuleVerdict(report)
	}
	if zeroTolerance {
		in.ZeroToleranceNonPassed = coverage.CountNonPassed(results)
	}
	// C-40: the approval gate fires under both models, so it is counted under
	// both. It used to be counted inside the zero-tolerance branch alone, which
	// is why it went silent when a workspace declared settings.annotation.
	if annotationDeclared || zeroTolerance {
		in.ApprovalGateViolations = coverage.CountApprovalGateViolations(specs)
	}

	// C-40(e): every violation is named before the process leaves, so one run
	// tells the operator everything that failed. A violation with no Stderr
	// decides the code without printing, which is the tier threshold.
	return coverage.GateVerdict(in)
}

func coverageExitGates(violations []coverage.GateViolation, code int) error {
	printGateViolations(violations)
	return exitOnGateCode(code)
}

// exitOnGateCode routes a gate verdict's code to the process exit.
//
// One enumeration, shared. `coverage` and `sync` each carried their own switch
// over the same codes, and a code the shared verdict can return but a switch
// does not name falls through: to 0 on one command and to a bare 1 on the
// other. That is the duplicated gate verdicts report's shape one level up. The verdict was
// shared and the propagation was not.
//
// The codes stay named rather than computed. `spec-sync` AC-17 refuses an
// os.Exit argument it cannot resolve, because a computed one makes the set of
// codes the binary can emit unknowable to the registry scan and C-12
// unenforceable. So this is one list of named constants, not `os.Exit(code)`.
//
// An unrouted non-zero code is reported rather than swallowed. Silence there
// would claim a workspace passed a gate that failed it.
func exitOnGateCode(code int) error {
	switch code {
	case 0:
		return nil
	case 1:
		// The command's own failure exit, returned rather than raised so cobra
		// reports it the way it reports every other one.
		return errSilent
	case exitCoverageNoTest:
		os.Exit(exitCoverageNoTest)
	case exitCoverageApprovalGate:
		os.Exit(exitCoverageApprovalGate)
	case exitStreamValidation:
		os.Exit(exitStreamValidation)
	}
	fmt.Fprintf(os.Stderr,
		"internal: the coverage gates returned exit code %d, which no command routes. Reporting failure rather than success. Please file this against docs/EXIT_CODES.md section 6.\n", code)
	return errSilent
}

// printGateViolations writes each gate violation that has a line to write.
// One helper so the two commands cannot drift on whether a silent violation
// prints a blank line.
func printGateViolations(violations []coverage.GateViolation) {
	for _, v := range violations {
		if v.Stderr == "" {
			continue
		}
		fmt.Fprintln(os.Stderr, v.Stderr)
	}
}

func coverageCmd() *cobra.Command {
	var jsonOutput, showConstraints bool
	var testsGlob string
	var failingOnly bool
	var strict bool
	var scope string
	var strictnessFlag string
	var quiet bool
	cmd := &cobra.Command{
		Use:   "coverage [<spec-id>[:<ac-id>]]",
		Short: "Generate spec-to-test traceability matrix",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return runSelectedCoverage(args, selectedCoverageOptions{json: jsonOutput, tests: testsGlob, domain: scope, strict: strict, strictness: strictnessFlag, constraints: showConstraints, failing: failingOnly})
			}
			m, manifestRoot, mErr := loadManifestWithNotices()
			// AC-25: --scope without --strict is an operator mistake.
			// Fail-fast rather than silently degrading to annotation counting.
			if scope != "" && !strict {
				return refuseCoverage(jsonOutput, showConstraints, coverage.StopInvalidFlag,
					"--scope requires --strict")
			}

			var walkErr error
			discovery := discoveryConfig{manifest: m, root: manifestRoot, walkErr: &walkErr}
			files := discoverSpecs(discovery)
			if walkErr != nil {
				// A count of -1 marks an incomplete spec walk. JSON omits spec_candidates_count.
				return refuseCoverageDiscovery(jsonOutput, showConstraints, walkErr, -1)
			}
			inputs, specs, parseErrors, hasErrors := parseAllSpecsDetailed(files)

			// Build specID → source-file map so the CLI can populate
			// SpecFile on each coverage entry after the pure builder runs.
			// Consumers (VS Code sidebar click-to-open) rely on this.
			specFileByID := make(map[string]string, len(inputs))
			for _, in := range inputs {
				specFileByID[in.Spec.ID] = in.File
			}

			if mErr != nil {
				return refuseCoverage(jsonOutput, showConstraints, coverage.StopManifestError, mErr.Error())
			}

			testFiles := selectTestFiles(testsGlob, discovery)
			if walkErr != nil {
				return refuseCoverageDiscovery(jsonOutput, showConstraints, walkErr, len(files))
			}
			var allAnnotations []coverage.AnnotationMatch
			for _, f := range testFiles {
				data, ok := readAnnotationFile(f)
				if !ok {
					continue
				}
				// spec-coverage C-53: a Go test file whose scan ends inside a raw
				// string returns no annotations, and the warning says why.
				matches, open := coverage.ExtractAnnotationsChecked(string(data), f)
				if open != nil {
					fmt.Fprintf(os.Stderr,
						"warning: %s:%d: raw string opens here and does not close before the end of the file; no annotation from %s counts\n",
						open.File, open.Line, open.File)
				}
				allAnnotations = append(allAnnotations, matches...)
			}

			// Validate the CLI flag against the same enum as settings.strictness.
			// Reject typos at the flag layer rather than silently falling
			// through (the same class GH #76 closes for the manifest).
			if strictnessFlag != "" {
				validStrictness := map[string]bool{"annotation": true, "threshold": true, "zero-tolerance": true}
				if !validStrictness[strictnessFlag] {
					return refuseCoverage(jsonOutput, showConstraints, coverage.StopInvalidFlag,
						fmt.Sprintf("--strictness %q is not a valid value (allowed: annotation, threshold, zero-tolerance)", strictnessFlag))
				}
			}

			// Resolve once, retaining the existing diagnostic order for invalid flags,
			// empty annotations, unknown scopes and malformed results.
			var scopedSpecs map[string]bool
			if domain, ok := m.Domains[scope]; scope != "" && ok {
				scopedSpecs = make(map[string]bool, len(domain.Specs))
				for _, id := range domain.Specs {
					scopedSpecs[id] = true
				}
			}
			results, resultsErr := readCoverageResults()
			resolved := coverage.Resolve(m, strictnessFlag, scopedSpecs, specs, allAnnotations, m.CoverageThresholds(), results)
			effectiveStrictness := resolved.Strictness

			// C-24: --strict combined with strictness=annotation is incoherent
			// (annotation mode is for new adopters; strict requires runner-visible
			// annotations). Fail-fast with a clear message.
			if strict && effectiveStrictness == "annotation" {
				return refuseCoverage(jsonOutput, showConstraints, coverage.StopInvalidFlag,
					"--strict requires settings.strictness >= threshold; current strictness is annotation",
					"       set settings.strictness to 'threshold' or 'zero-tolerance' in specter.yaml, or pass --strictness <level>")
			}

			strictPath := resolved.Mode.Strict

			// C-27: empty test discovery under the strict path surfaces a
			// warning. Under zero-tolerance, the warning becomes a hard error.
			if strictPath && len(allAnnotations) == 0 {
				fmt.Fprintln(os.Stderr, "warn: no test files contained @spec/@ac annotations — coverage will report 0% for every spec")
				fmt.Fprintln(os.Stderr, "      set settings.tests_glob in specter.yaml or pass --tests <glob>")
				if effectiveStrictness == "zero-tolerance" {
					return refuseCoverage(jsonOutput, showConstraints, coverage.StopUnmetPrecondition,
						"zero-tolerance strictness requires at least one annotated test file")
				}
			}

			// AC-25: resolve --scope domain to a set of spec IDs.
			// Unknown domain → fail-fast listing valid names.
			if scope != "" {
				_, ok := m.Domains[scope]
				if !ok {
					var validNames []string
					for name := range m.Domains {
						validNames = append(validNames, name)
					}
					sort.Strings(validNames)
					return refuseCoverage(jsonOutput, showConstraints, coverage.StopUnknownScope,
						fmt.Sprintf("unknown domain %q. valid domains: %s",
							scope, strings.Join(validNames, ", ")))
				}
			}
			if resultsErr != nil {
				fmt.Fprintf(os.Stderr, "warn: could not parse .specter-results.json: %v\n", resultsErr)
			}

			// AC-23 / C-22: under --strict, a parseable-but-empty results
			// file will demote 100% of annotated ACs. That's correct per
			// C-19 but silent mass demotion on Day 1 is a documentation
			// failure — warn the operator about the likely cause (tests
			// without runner-visible annotations) and point at the
			// conventions doc BEFORE the report prints.
			if strictPath && results != nil && len(results.Results) == 0 {
				fmt.Fprintln(os.Stderr, "warn: no (spec_id, ac_id) pairs were extracted from test output — tests likely don't carry runner-visible annotations")
				fmt.Fprintln(os.Stderr, "      see docs/explainer/v0.10-ci-gated-coverage.md, Conventions A and B")
			}

			if resolved.MissingResults {
				msg := coverage.ErrMissingResults.Error()
				if !strict {
					msg = resolved.MissingResultsHint(true, false)
				}
				return refuseCoverage(jsonOutput, showConstraints, coverage.StopUnmetPrecondition, msg)
			}
			report := resolved.Report
			if showConstraints {
				report.Constraints = coverage.BuildConstraintEvidence(specs, allAnnotations, results)
			}
			// C-37: order the flat list before it is emitted or grouped, so
			// two runs on an unchanged workspace write the same document.
			parseErrors = coverage.SortParseErrors(parseErrors)
			report.ParseErrors = parseErrors
			report.ParseErrorPatterns = coverage.SummarizeParseErrors(parseErrors)
			report.SpecCandidatesCount = len(files)
			for i := range report.Entries {
				report.Entries[i].SpecFile = specFileByID[report.Entries[i].SpecID]
			}

			// spec-coverage C-28 / GH #80: when --strict, surface (spec_id,
			// ac_id) pairs that have source-file annotations but no matching
			// .specter-results.json entry. Captures the missing-runtime-channel
			// cause that v0.10's mechanical demotion otherwise leaves silent.
			// Always populate report.DiagnosticHints so --json carries them;
			// stderr printing happens later under non-json + non-quiet.
			if strictPath {
				report.DiagnosticHints = coverage.DiagnoseSourceOnlyACs(allAnnotations, results, specs)
			}

			// spec-coverage C-30 / v0.13 D2: surface unrecognized `status`
			// values in .specter-results.json. Populated regardless of
			// strictness so --json always carries the array; stderr
			// printing happens later under non-quiet.
			if results != nil {
				if invalid := results.InvalidStatuses(); len(invalid) > 0 {
					keys := make([]string, 0, len(invalid))
					for k := range invalid {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, k := range keys {
						report.InvalidStatusWarnings = append(report.InvalidStatusWarnings,
							coverage.InvalidStatusWarning{Status: k, Count: invalid[k]})
					}
				}
			}

			// C-10: --json emits the report in every state, including when
			// parse failed. Downstream consumers (VS Code extension) branch on
			// ParseErrors vs Entries to decide what to render. Exit code, not
			// stdout presence, signals pass/fail.
			//
			// v0.13 D3: align JSON and text exit-code semantics. Pre-v0.13
			// JSON mode returned nil whenever parse succeeded, even when text
			// mode would have exited non-zero on threshold failures or
			// zero-tolerance violations. CI consumers reading --json couldn't
			// rely on exit code to gate. Now JSON mode runs the SAME exit
			// checks text mode runs (in the same order): zero-tolerance
			// non-passed (exit 2), approval_gate (exit 3), threshold (exit 1).
			// spec-coverage C-10 / AC-74: one owner renders the document and
			// takes the verdict. The json branch, the --failing early exit and
			// the ordinary path each ended on their own gate call before; three
			// verdicts for one workspace is how the codes diverged in
			// annotation gate exit status, and the --failing one silently skipped every gate
			// added after the threshold.
			gates := &coverageGateInputs{
				specs:          specs,
				results:        results,
				m:              m,
				strictness:     effectiveStrictness,
				hasParseErrors: hasErrors,
			}

			// The human table. Runs only when the run measured and the format
			// is text, which is what keeps text output byte-identical.
			renderText := func() {

				// spec-coverage C-30 / v0.13 D2: emit one stderr warning per
				// unique unrecognized `status` value in `.specter-results.json`.
				// Printed ABOVE the table. Suppressed under --quiet. The same
				// data is in report.InvalidStatusWarnings so --json carries it
				// regardless of --quiet — JSON consumers see structured state.
				if !quiet && len(report.InvalidStatusWarnings) > 0 {
					for _, w := range report.InvalidStatusWarnings {
						fmt.Fprintf(os.Stderr,
							"warning: .specter-results.json contains %d entries with status=%q — not a recognized status (passed|failed|skipped|errored); treated as not-passed\n",
							w.Count, w.Status)
					}
				}

				// AC-31 / AC-33: per-AC source-only hints are printed to stderr
				// ABOVE the table when --strict is on, --quiet is off, and we're
				// not in --json mode (JSON consumers see them in DiagnosticHints).
				if strictPath && !quiet && len(report.DiagnosticHints) > 0 {
					for _, h := range report.DiagnosticHints {
						loc := h.File
						if h.Line > 0 {
							loc = fmt.Sprintf("%s:%d", h.File, h.Line)
						}
						fmt.Fprintf(os.Stderr,
							"hint: %s/%s has source annotation in %s but no matching pass in .specter-results.json\n",
							h.SpecID, h.ACID, loc)
						fmt.Fprintln(os.Stderr,
							"      did your test runner emit a runner-visible annotation? "+
								"(Convention A: spec-id/AC-NN in the test name; "+
								"Convention B: print '// @spec'/'// @ac' lines from the test body)")
					}
				}

				// C-16: summary header ABOVE the table, reflects the full
				// report even when --failing filters the rendered rows.
				fmt.Print(coverage.BuildSummaryHeader(report))
				printTier1Evidence(os.Stdout, report.Tier1Evidence)
				fmt.Println()

				// C-15 / C-17: sort worst-first; optionally filter to sub-100%.
				displayEntries := coverage.SortCoverageEntriesForDisplay(report.Entries)
				if failingOnly {
					displayEntries = coverage.FilterFailing(displayEntries)
					if len(displayEntries) == 0 {
						// C-17: the filter's empty-table confirmation. The table is
						// all this path replaces. The verdict comes from the same
						// gates the unfiltered path reaches, with the same inputs.
						//
						// This branch used to decide the code itself, from the
						// threshold alone. That was right when the threshold was
						// the only gate that could reach it, and it silently
						// skipped every gate added afterward that reports without
						// moving a coverage percentage: the approval gate under a
						// declared annotation block, and streams validation. Both
						// exited 0 here and non-zero without the flag.
						fmt.Printf("All %d specs at 100%% coverage.\n", len(report.Entries))
						return
					}
				}

				fmt.Printf("%-41s %-6s %-8s %-9s %-10s %s\n", "Spec ID", "Tier", "ACs", "Covered", "Coverage", "Status")
				fmt.Println(strings.Repeat("-", 82))

				for _, e := range displayEntries {
					status := "PASS"
					if !e.PassesThreshold {
						if e.CoveragePct == 0 {
							status = "NONE"
						} else {
							status = "FAIL"
						}
					}
					// C-18: truncate long spec IDs so the column stays aligned.
					// C-35: the Coverage cell floors the stored value, so the
					// integer printed here always passes as a threshold.
					fmt.Printf("%-41s T%-5d %-8d %-9d %-10s %s\n",
						coverage.DisplaySpecID(e.SpecID), e.Tier, e.TotalACs, len(e.CoveredACs),
						coverage.FormatCoveragePct(e.CoveragePct), status)

					if len(e.UncoveredACs) > 0 {
						fmt.Printf("  uncovered: %s\n", strings.Join(e.UncoveredACs, ", "))
					}
					// C-38(a): a rule-1 violation is a different failure from an
					// uncovered criterion, so it gets its own line. Printed only
					// under the annotation model, because without a declared block
					// the ladder governs and rule 1 does not apply.
					if m.Settings.Annotation != nil && len(e.NoTestACs) > 0 {
						fmt.Printf("  no test: %s\n", strings.Join(e.NoTestACs, ", "))
					}
				}

				fmt.Printf("\n%d specs: %d passing, %d failing\n",
					report.Summary.TotalSpecs, report.Summary.Passing, report.Summary.Failing)

				// Dependency coverage warnings
				var edges []coverage.DepEdge
				if inputs, _, _ := parseAllSpecs(files); len(inputs) > 0 {
					graph := resolver.ResolveSpecs(inputs)
					for _, e := range graph.Edges {
						edges = append(edges, coverage.DepEdge{From: e.From, To: e.To})
					}
				}
				for _, w := range coverage.CheckDependencyCoverage(edges, report) {
					fmt.Printf("warn [dependency_coverage] %s\n", w.Message)
					fmt.Printf("  run: specter explain %s:%s\n", w.DependsOn, w.UncoveredACs[0])
				}

				// C-25 / AC-28: zero-tolerance fails on any non-passed annotated AC,
				// regardless of whether the spec's tier-coverage % met its threshold.
				// Exit code 2 distinguishes strictness violation from threshold failure.
				//
				// C-26 / AC-29: zero-tolerance also fails on approval_gate=true with
				// unset approval_date. Exit code 3 distinguishes approval-gate violation.
				// C-38(a),(b),(c),(d): under a declared annotation block, rule 1
				// is evaluated before the tier arithmetic, because the threshold
				// does not excuse a criterion with no test. permissive decides
				// severity and nothing else, per SSRB-104 section 7.4.
			}

			return renderCoverageResult(os.Stdout, jsonOutput, report, gates, renderText)
		},
	}
	cmd.Flags().BoolVar(&showConstraints, "constraints", false, "Show each constraint with its citing criteria, annotations, run results and approvals")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	cmd.Flags().StringVar(&testsGlob, "tests", "", "Glob pattern for test files")
	cmd.Flags().BoolVar(&failingOnly, "failing", false, "Show only specs below 100% coverage in the table (summary header still reflects the full report)")
	cmd.Flags().BoolVar(&strict, "strict", false, "Require .specter-results.json and treat any non-passed annotated AC as uncovered (all tiers)")
	cmd.Flags().StringVar(&scope, "scope", "", "Narrow --strict demand to specs in the named domain from specter.yaml (specs outside the domain fall back to v0.9 boolean-passed logic). Requires --strict.")
	cmd.Flags().StringVar(&strictnessFlag, "strictness", "", "Override settings.strictness in specter.yaml (annotation | threshold | zero-tolerance). threshold and zero-tolerance route through the same strict path as --strict; --strict is equivalent to --strictness threshold under the default manifest strictness and does not override a manifest-set level.")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "Suppress per-AC source-only hints under --strict (the diagnostic_hints array still appears in --json output)")
	return cmd
}

func refuseSyncDiscovery(jsonOutput bool, err error) error {
	msg := discoveryMessage(err)
	fmt.Fprintln(os.Stderr, "error:", msg)
	if jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(specsync.SyncResult{StoppedAt: "discovery", Phases: []specsync.PhaseResult{{Phase: "discovery", Message: msg}}}); err != nil {
			return err
		}
	}
	return errDiscovery
}

func syncCmd() *cobra.Command {
	var jsonOutput, runTests bool
	var testsGlob string
	var onlyPhase string
	var strict bool
	var strictnessFlag string
	cmd := &cobra.Command{
		Use:   "sync [<spec-id>[:<ac-id>]]",
		Short: "Run full validation pipeline (parse + resolve + check + coverage)",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Both forms route a rendered gate verdict through the same exit mapping.
			routeGate := func(code int) error { return exitOnGateCode(code) }
			if len(args) > 0 || runTests {
				code, err := runSelectedSync(cmd.Context(), args, selectedSyncOptions{json: jsonOutput, run: runTests, strict: strict, tests: testsGlob, only: onlyPhase, level: strictnessFlag})
				if err != nil {
					return err
				}
				return routeGate(code)
			}
			m, manifestRoot, mErr := loadManifestWithNotices()
			if onlyPhase != "" && !validSyncPhases[onlyPhase] {
				fmt.Fprintf(os.Stderr, "error: --only must be one of: parse, resolve, check, coverage\n")
				return errSilent
			}

			// spec-sync C-06: validate --strictness value.
			if strictnessFlag != "" {
				validStrictness := map[string]bool{"annotation": true, "threshold": true, "zero-tolerance": true}
				if !validStrictness[strictnessFlag] {
					fmt.Fprintf(os.Stderr, "error: --strictness %q is not a valid value (allowed: annotation, threshold, zero-tolerance)\n", strictnessFlag)
					return errSilent
				}
			}

			var walkErr error
			discovery := discoveryConfig{manifest: m, root: manifestRoot, walkErr: &walkErr}
			specFiles := discoverSpecs(discovery)
			if walkErr != nil {
				return refuseSyncDiscovery(jsonOutput, walkErr)
			}
			if len(specFiles) == 0 {
				fmt.Print(noSpecsMessageWithManifest(m, manifestRoot))
				return errSilent
			}
			testFiles := selectTestFiles(testsGlob, discovery)
			if walkErr != nil {
				return refuseSyncDiscovery(jsonOutput, walkErr)
			}

			var specContents []specsync.FileContent
			for _, f := range specFiles {
				data, _ := os.ReadFile(f)
				specContents = append(specContents, specsync.FileContent{Path: f, Content: string(data)})
			}
			var testContents []specsync.FileContent
			for _, f := range testFiles {
				data, ok := readAnnotationFile(f)
				if !ok {
					continue
				}
				testContents = append(testContents, specsync.FileContent{Path: f, Content: string(data)})
			}

			if mErr != nil {
				fmt.Fprintln(os.Stderr, "error:", mErr)
				return errSilent
			}

			checkOpts := &checker.CheckOptions{
				Strict:      strict || m.Settings.Strict,
				WarnOnDraft: m.Settings.WarnOnDraft,
			}

			override := strictnessFlag
			if override == "" && strict {
				override = "zero-tolerance"
			}
			results := loadCoverageResults()

			result := specsync.RunSync(specsync.SyncInput{
				Manifest:             m,
				SpecFiles:            specContents,
				TestFiles:            testContents,
				Thresholds:           m.CoverageThresholds(),
				CheckOpts:            checkOpts,
				OnlyPhase:            onlyPhase,
				Results:              results,
				Strictness:           override,                     // spec-sync C-06: route coverage phase per strictness
				AnnotationDeclared:   m.Settings.Annotation != nil, // spec-sync C-11
				AnnotationPermissive: m.Settings.Annotation != nil && m.Settings.Annotation.Permissive,
				// spec-check C-09/AC-12: the flag routes the scan through, and
				// only the flag. settings.strict used to be ORed in here, which
				// made a severity setting decide which defects were discovered:
				// removing one manifest key made a broken spec reference
				// invisible, and no promotion was involved because
				// unknown_spec_ref is hardcoded to error.
				CheckTestAnnotations: strict,
			})

			printParseWarnings(result.ParseWarnings)

			// spec-sync C-10: zero-tolerance violations exit with the same
			// distinct codes `coverage` uses (2 = non-passed annotated AC,
			// 3 = approval_gate violation), in text and --json modes alike.
			// Called after output is emitted so machine consumers see the
			// structured state before the exit (spec-coverage C-29 pattern).
			// One verdict, shared with `coverage`. This used to carry its own
			// ordering, messages and codes, which is what let the approval gate
			// go silent under settings.annotation while the ladder still fired.
			// Renamed from zeroToleranceExit because the
			// gates it reports are no longer the ladder's alone.
			gateExit := func() {
				// One verdict, computed once inside RunSync and carried here.
				// This closure used to build a second one and omit
				// ThresholdFailing from it, so the two agreed only while the
				// threshold was the last gate and its code matched the silent
				// fallback. Stream validation is ordered after the threshold,
				// which is exactly the shape that would have made them
				// disagree.
				violations, code := result.GateViolations, result.GateCode
				// spec-coverage C-40(e): every violation is named before the
				// process leaves, so one run tells the operator everything.
				printGateViolations(violations)
				// Code 1 stays with errSilent at the call site, exactly as
				// before, so the threshold path is unchanged. Every other code
				// is routed by the one helper both commands share.
				_ = routeGate(code)
			}

			var forecasts []checker.CheckDiagnostic
			if result.CheckResult != nil {
				for _, d := range result.CheckResult.Diagnostics {
					if d.Kind == "example_comparison" || d.Kind == "unreachable_annotation" || d.Kind == "unreachable_annotation_unknown" {
						forecasts = append(forecasts, d)
					}
				}
			}
			var tier1Evidence []coverage.Tier1Evidence
			if result.CoverageReport != nil {
				tier1Evidence = result.CoverageReport.Tier1Evidence
			}
			if jsonOutput {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				document := map[string]interface{}{
					"passed":     result.Passed,
					"phases":     result.Phases,
					"stopped_at": result.StoppedAt,
				}
				if len(forecasts) > 0 {
					document["diagnostics"] = forecasts
				}
				if len(tier1Evidence) > 0 {
					document["tier1_evidence"] = tier1Evidence
				}
				_ = enc.Encode(document)
				if !result.Passed {
					gateExit()
					return errSilent
				}
				return nil
			}

			fmt.Println("Specter Sync")
			fmt.Println()
			for _, p := range result.Phases {
				status := "PASS"
				if !p.Passed {
					status = "FAIL"
				}
				fmt.Printf("  %s %s: %s\n", status, p.Phase, p.Message)
				if p.Phase == "check" {
					for _, d := range forecasts {
						fmt.Printf("    %s\n", formatCheckDiagnostic(d))
					}
					for _, diagnostic := range result.CheckResult.Diagnostics {
						if diagnostic.Kind == "domain_tier_conflict" {
							fmt.Printf("    %s\n", formatCheckDiagnostic(diagnostic))
						}
					}
				}
			}
			fmt.Println()

			printTier1Evidence(os.Stdout, tier1Evidence)
			for _, w := range result.DepCoverageWarnings {
				fmt.Printf("  warn [dependency_coverage] %s\n", w.Message)
				fmt.Printf("       run: specter explain %s:%s\n", w.DependsOn, w.UncoveredACs[0])
			}
			fmt.Println()

			if result.Passed {
				fmt.Println("All checks passed.")
			} else {
				fmt.Printf("Pipeline failed at %s phase.\n", result.StoppedAt)
				gateExit()
				return errSilent
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&runTests, "run", false, "Run selected Go subtests and report fresh execution evidence")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	cmd.Flags().StringVar(&testsGlob, "tests", "", "Glob pattern for test files")
	cmd.Flags().StringVar(&onlyPhase, "only", "", "Run only this phase (parse|resolve|check|coverage); prerequisites run without halting")
	cmd.Flags().BoolVar(&strict, "strict", false, "Promote warning and info check diagnostics to errors, run the test-annotation scan, and act as --strictness zero-tolerance for the coverage phase when --strictness is not set. settings.strict in specter.yaml sets the promotion only.")
	cmd.Flags().StringVar(&strictnessFlag, "strictness", "", "Override settings.strictness for the coverage phase. Values: annotation, threshold, zero-tolerance. Matches `coverage --strictness` semantics. When set, wins over --strict.")
	return cmd
}

func reverseCmd() *cobra.Command {
	var (
		jsonOutput  bool
		adapterName string
		outputDir   string
		groupBy     string
		dryRun      bool
		overwrite   bool
		excludes    []string
	)

	cmd := &cobra.Command{
		Use:   "reverse [path]",
		Short: "Extract draft .spec.yaml files from existing source code",
		Long:  "Analyze source code and test files to generate draft .spec.yaml specifications. Uses language-specific adapters (typescript, python, go) to extract constraints from validation schemas, acceptance criteria from test assertions, and gaps where constraints lack test coverage.",
		RunE: func(cmd *cobra.Command, args []string) error {
			targetPath := "."
			if len(args) > 0 {
				targetPath = args[0]
			}

			spin := newSpinner("Scanning files…")

			// Walk target path and read source files
			var files []reverse.SourceFile
			skipDirs := map[string]bool{
				"node_modules": true, "dist": true, ".git": true,
				"vendor": true, "__pycache__": true, ".next": true,
				"testdata": true, "bin": true,
			}

			_ = filepath.Walk(targetPath, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return nil
				}
				if info.IsDir() && skipDirs[info.Name()] {
					return filepath.SkipDir
				}
				if info.IsDir() {
					return nil
				}
				// Check --exclude patterns
				for _, pattern := range excludes {
					if matched, _ := filepath.Match(pattern, path); matched {
						return nil
					}
					// Also match against just the relative path segments
					if strings.Contains(path, pattern) {
						return nil
					}
				}
				lang := reverse.DetectLanguage(path)
				if lang == "" {
					base := filepath.Base(path)
					if base != "package.json" && base != "go.mod" && base != "pyproject.toml" {
						return nil
					}
				}
				data, readErr := os.ReadFile(path)
				if readErr != nil {
					return nil
				}
				files = append(files, reverse.SourceFile{
					Path:    path,
					Content: string(data),
				})
				return nil
			})

			// Look for manifest and schema files in parent directories
			manifests := []string{"package.json", "go.mod", "pyproject.toml",
				"prisma/schema.prisma", "schema.prisma"}
			absTarget, _ := filepath.Abs(targetPath)
			dir := absTarget
			for {
				for _, m := range manifests {
					mPath := filepath.Join(dir, m)
					if data, err := os.ReadFile(mPath); err == nil {
						// Only add if not already found during walk
						alreadyFound := false
						for _, f := range files {
							abs, _ := filepath.Abs(f.Path)
							if abs == mPath {
								alreadyFound = true
								break
							}
						}
						if !alreadyFound {
							files = append(files, reverse.SourceFile{
								Path:    mPath,
								Content: string(data),
							})
						}
					}
				}
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}

			if len(files) == 0 {
				spin.stop()
				fmt.Println("No source files found.")
				return errSilent
			}

			// Make all source file paths relative to the scan root so the engine
			// can mirror the directory structure in the output without knowing the
			// absolute path on disk.
			for i := range files {
				if rel, err := filepath.Rel(absTarget, files[i].Path); err == nil {
					files[i].Path = filepath.ToSlash(rel)
				}
			}

			spin.update(fmt.Sprintf("Analyzing %d file(s)…", len(files)))

			adapters := []reverse.Adapter{
				&reverse.TypeScriptAdapter{},
				&reverse.PythonAdapter{},
				&reverse.GoAdapter{},
			}

			date := time.Now().Format("2006-01-02")

			input := reverse.ReverseInput{
				Files:       files,
				AdapterName: adapterName,
				GroupBy:     groupBy,
				Date:        date,
			}

			result := reverse.Reverse(input, adapters)
			spin.stop()

			// C-18: --json selects the report format. It does not decide
			// whether files are written; only --dry-run does. The payload is
			// encoded after the write loop so a write failure exits without
			// emitting JSON a consumer would read as success.
			emitJSON := func() {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]interface{}{
					"specs":       result.Specs,
					"diagnostics": result.Diagnostics,
					"summary":     result.Summary,
				})
			}

			for _, d := range result.Diagnostics {
				fmt.Fprintf(os.Stderr, "%s [%s] %s\n", d.Severity, d.Kind, d.Message)
			}

			if result.Summary.SpecsGenerated == 0 {
				if jsonOutput {
					emitJSON()
				} else {
					fmt.Println("No specs generated. Check diagnostics above.")
				}
				return errSilent
			}

			// C-18: under --json, stdout carries the payload and nothing else,
			// so the per-spec lines go to stderr.
			specOut := os.Stdout
			if jsonOutput {
				specOut = os.Stderr
			}

			for _, gs := range result.Specs {
				if dryRun {
					// Under --json the payload already carries every spec's
					// YAML, so the preview would only duplicate it.
					if !jsonOutput {
						fmt.Printf("--- %s (dry-run) ---\n", gs.FileName)
						fmt.Println(gs.YAML)
					}
					for _, w := range gs.Warnings {
						fmt.Fprintf(os.Stderr, "  warning: %s\n", w)
					}
					continue
				}

				outPath := filepath.Join(outputDir, gs.FileName)

				// Skip existing files unless --overwrite is set
				if _, existErr := os.Stat(outPath); existErr == nil && !overwrite {
					fmt.Fprintf(specOut, "SKIPPED %s (already exists, use --overwrite to replace)\n", outPath)
					continue
				}

				if mkErr := os.MkdirAll(filepath.Dir(outPath), 0755); mkErr != nil {
					fmt.Fprintf(os.Stderr, "error creating output directory: %v\n", mkErr)
					return errSilent
				}
				if wErr := os.WriteFile(outPath, []byte(gs.YAML), 0644); wErr != nil {
					fmt.Fprintf(os.Stderr, "error writing %s: %v\n", outPath, wErr)
					return errSilent
				}
				fmt.Fprintf(specOut, "GENERATED %s — %s@%s (%d constraints, %d ACs)\n",
					outPath, gs.Spec.ID, gs.Spec.Version,
					len(gs.Spec.Constraints), len(gs.Spec.AcceptanceCriteria))
				for _, w := range gs.Warnings {
					fmt.Fprintf(os.Stderr, "  warning: %s\n", w)
				}
			}

			// AC-19: both human-facing lines below are suppressed under
			// --json, so stdout carries the payload and nothing else. The
			// writes above already happened; C-18 separates the two.
			if jsonOutput {
				emitJSON()
				return nil
			}

			// spec-reverse 1.3.0 C-13: single-line summary after the
			// per-spec output. Pluralizes naturally (constraint vs
			// constraints) to read like English.
			gapCount := result.Summary.GapsDetected
			fmt.Printf("\nFound %d %s, %d %s, %d %s across %d %s.\n",
				result.Summary.ConstraintsFound, pluralize("constraint", result.Summary.ConstraintsFound),
				result.Summary.AssertionsFound, pluralize("assertion", result.Summary.AssertionsFound),
				gapCount, pluralize("gap", gapCount),
				result.Summary.SpecsGenerated, pluralize("file", result.Summary.SpecsGenerated))

			// C-14: single-line handoff pointing at `specter explain
			// <first-spec-id>`. It must name something explain can do. It said
			// "triage gaps" for three releases while internal/explain had no
			// gap handling; explain lists criteria with coverage status, so
			// the line says review.
			if len(result.Specs) > 0 {
				firstID := result.Specs[0].Spec.ID
				fmt.Printf("Run `specter explain %s` to review the criteria in each generated draft.\n", firstID)
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	cmd.Flags().StringVar(&adapterName, "adapter", "", "Language adapter (typescript, python, go). Auto-detects if omitted")
	cmd.Flags().StringVarP(&outputDir, "output", "o", "specs", "Output directory for generated .spec.yaml files")
	cmd.Flags().StringVar(&groupBy, "group-by", "file", "Grouping strategy: file or directory")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview output without writing files")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "Overwrite existing spec files (default: skip)")
	cmd.Flags().StringArrayVar(&excludes, "exclude", nil, "Exclude paths matching pattern (can be repeated)")

	return cmd
}

// --- Manifest Helpers ---

func findManifest() (manifestPath string, projectRoot string) {
	dir, err := os.Getwd()
	if err != nil {
		return "", ""
	}
	for {
		candidate := filepath.Join(dir, "specter.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", ""
}

// loadManifest finds and parses the nearest specter.yaml. Always returns a
// non-nil Manifest — Defaults() if no file exists or parse fails — so library
// helpers (noSpecsMessage, discoverSpecs) can safely deref. Returns a non-nil
// error when a manifest IS present but fails to parse; RunE handlers must
// check the error and fail-fast (per GH #76 — silent fallback to Defaults()
// on parse error swallowed every typo'd settings key).
func loadManifest() (*manifest.Manifest, string, error) {
	path, root := findManifest()
	if path == "" {
		return manifest.Defaults(), "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest.Defaults(), "", fmt.Errorf("read %s: %w", path, err)
	}
	m, err := manifest.ParseManifest(string(data))
	if err != nil {
		return manifest.Defaults(), "", fmt.Errorf("invalid %s: %w", path, err)
	}
	return m, root, nil
}

// warnManifestRejected writes the two-line notice spec-manifest C-31 requires
// from a command that continues after a rejected specter.yaml. The first line
// names the file and the parser's reason, the second says which settings are
// actually in effect. Silent when the manifest is absent or valid.
//
// It binds `parse`, `resolve`, and `explain`, which dropped the error at the
// call site and ran against defaults with nothing on stderr. A manifest that
// set specs_dir and carried one bad key made `parse` report two specs from a
// recursive walk instead of the one the operator configured, and exit 0.
//
// The commands that already fail on a rejected manifest (`check`, `coverage`,
// `sync`, `init --refresh`) keep their non-zero exit and do not call this.
func warnManifestRejected() (*manifest.Manifest, string) {
	m, root, err := loadManifest()
	if err != nil {
		fmt.Fprintln(os.Stderr, "warn:", err)
		fmt.Fprintln(os.Stderr, "      the manifest was ignored; default settings are in effect")
	}
	return m, root
}

// Load once at command entry so early exits see the same notices as a full run.
// Callers keep their existing error precedence when the manifest is invalid.
func loadManifestWithNotices() (*manifest.Manifest, string, error) {
	m, root, err := loadManifest()
	if err == nil {
		for _, line := range manifestWarnings(m) {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	return m, root, err
}

// manifestWarnings returns the C-34 and C-36 notices in display order.
// These go to stderr in both formats and do not enter the check summary.
func manifestWarnings(m *manifest.Manifest) []string {
	var lines []string
	if conflict := manifest.CheckAnnotationStrictnessConflict(m); conflict != nil {
		lines = append(lines, "warn [annotation_conflict] "+conflict.Message)
	}
	for _, message := range manifest.DeprecatedTierKeys(m) {
		lines = append(lines, "warn: "+message)
	}
	return lines
}

func initCmd() *cobra.Command {
	var (
		name        string
		force       bool
		template    string
		refresh     bool
		dryRun      bool
		installHook bool
		aiTool      string
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a specter.yaml project manifest",
		Long:  "Scaffold a specter.yaml file and register the .spec.yaml files under settings.specs_dir (specs/ by default) in a default domain with sensible settings. A .spec.yaml file elsewhere under the current directory is not registered; init names it in a warning on stderr.\n\nWith --template, creates a draft .spec.yaml file instead of specter.yaml.\n\nWith --refresh, updates only domains.default.specs in an existing manifest; preserves every other field.\n\nWith --install-hook, writes a git pre-push hook that blocks pushes lacking @spec/@ac annotation deltas.\n\nWith --ai <tool>, writes an AI assistant instruction file for the given tool (claude, codex, cursor, copilot, gemini).",
		RunE: func(cmd *cobra.Command, args []string) error {
			// --install-hook and --ai are different write targets; combining
			// them silently would skip the second flag (early return). Reject
			// the combination explicitly so users see the conflict.
			if installHook && aiTool != "" {
				fmt.Fprintln(os.Stderr, "error: --install-hook and --ai are different write targets and cannot be combined; run them in separate invocations.")
				return errSilent
			}

			// --install-hook: write the git pre-push hook.
			if installHook {
				return runInitInstallHook()
			}

			// --ai <tool>: write the per-tool AI instruction file.
			if aiTool != "" {
				return runInitAI(aiTool)
			}

			// --template: create a spec file, not specter.yaml
			if template != "" {
				return runInitTemplate(template, force)
			}

			// C-21: --refresh and --force are mutually exclusive.
			if refresh && force {
				fmt.Fprintln(os.Stderr, "error: --refresh and --force are mutually exclusive. --force rewrites the entire manifest; --refresh updates only domains.default.specs.")
				return errSilent
			}

			// C-17/C-18: --refresh updates an existing manifest in place.
			if refresh {
				return runInitRefresh(dryRun)
			}

			if _, err := os.Stat("specter.yaml"); err == nil && !force {
				fmt.Println("specter.yaml already exists. Use --force to overwrite.")
				return errSilent
			}

			if name == "" {
				dir, _ := os.Getwd()
				name = filepath.Base(dir)
			}

			// C-45: register only specs under the specs directory that the
			// written manifest names, which is where every later command
			// looks. Spec files elsewhere are named on stderr, not parsed.
			planned, perr := manifest.ParseManifest(manifest.ScaffoldManifest(name, "", nil))
			if perr != nil {
				fmt.Fprintf(os.Stderr, "error scaffolding specter.yaml: %v\n", perr)
				return errSilent
			}
			specFiles := discoverSpecs(discoveryConfig{manifest: planned, root: "."})
			outside := specFilesOutside(planned.SpecsDir())
			var specIDs []string
			var initParseErrors []coverage.ParseErrorEntry
			for _, file := range specFiles {
				data, err := os.ReadFile(file)
				if err != nil {
					initParseErrors = append(initParseErrors, coverage.ParseErrorEntry{File: file, Type: "io", Message: err.Error()})
					continue
				}
				result := parseCLI(data)
				if result.OK {
					specIDs = append(specIDs, result.Value.ID)
				} else {
					for _, pe := range result.Errors {
						initParseErrors = append(initParseErrors, coverage.ParseErrorEntry{
							File: file, Path: pe.Path, Type: pe.Type, Message: pe.Message, Line: pe.Line, Column: pe.Column,
						})
					}
				}
			}

			yamlStr := manifest.ScaffoldManifestWithContext(name, "", specIDs, len(specFiles))
			if err := os.WriteFile("specter.yaml", []byte(yamlStr), 0644); err != nil {
				fmt.Fprintf(os.Stderr, "error writing specter.yaml: %v\n", err)
				return errSilent
			}

			fmt.Printf("Created specter.yaml with %d spec(s) in system %q\n", len(specIDs), name)

			// C-40: create the specs directory the manifest names, so the
			// first `init --template` and `parse` have somewhere to look.
			if scaffolded, perr := manifest.ParseManifest(yamlStr); perr == nil {
				specsDir := scaffolded.SpecsDir()
				if _, statErr := os.Stat(specsDir); os.IsNotExist(statErr) {
					if mkErr := os.MkdirAll(specsDir, 0755); mkErr != nil {
						fmt.Fprintf(os.Stderr, "error creating %s/: %v\n", specsDir, mkErr)
						return errSilent
					}
					fmt.Printf("Created %s/ for your .spec.yaml files\n", specsDir)
				}
			}
			// The path comes from the repository, so it is Go-quoted: a newline
			// cannot forge a second line and an escape cannot reach the terminal.
			outsideDir := filepath.ToSlash(filepath.Clean(planned.SpecsDir()))
			for _, path := range outside {
				fmt.Fprintf(os.Stderr, "warn: %s is outside %s/ and was not registered; move it into %s/ to include it\n", strconv.Quote(path), outsideDir, outsideDir)
			}

			unparsedFiles := len(specFiles) - len(specIDs)
			if unparsedFiles > 0 {
				fmt.Println()
				fmt.Printf("Warning: %d spec file(s) were discovered but could not be parsed:\n", unparsedFiles)
				patterns := coverage.SummarizeParseErrors(initParseErrors)
				if len(patterns) > 0 {
					if top := coverage.SharedParseErrorPattern(patterns, unparsedFiles); top != nil {
						pathPart := ""
						if top.Path != "" {
							pathPart = fmt.Sprintf(" at %q", top.Path)
						}
						fmt.Printf("  Every failing spec hit the same error: [%s]%s.\n", top.Type, pathPart)
						fmt.Println("  This is the signature of schema version drift — the specs may")
						fmt.Println("  have been written against an older Specter schema. Run `specter")
						fmt.Println("  doctor` for a full report, then fix the specs and re-run")
						fmt.Println("  `specter init --force` to populate the manifest.")
					} else {
						for _, p := range patterns {
							pathPart := ""
							if p.Path != "" {
								pathPart = fmt.Sprintf(" at %q", p.Path)
							}
							fmt.Printf("  [%s]%s — %d occurrence(s) across %d file(s)\n", p.Type, pathPart, p.Count, len(p.Files))
						}
					}
				}
				fmt.Println()
				fmt.Println("The manifest was still written with an empty default domain as a")
				fmt.Println("placeholder. Add your spec IDs under `domains.default.specs` once")
				fmt.Println("the parse errors are resolved.")
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "System name (defaults to directory name)")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing specter.yaml")
	cmd.Flags().StringVar(&template, "template", "", "Create a spec file from a template (api-endpoint, service, auth, data-model)")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Update domains.default.specs in an existing specter.yaml from the current on-disk spec list; preserves all other fields")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "With --refresh, print the proposed change to stdout without writing the file")
	cmd.Flags().BoolVar(&installHook, "install-hook", false, "Install a git pre-push hook that blocks pushes lacking @spec/@ac annotation deltas")
	cmd.Flags().StringVar(&aiTool, "ai", "", "Write an AI assistant instruction file for the named tool (claude, codex, cursor, copilot, gemini)")

	return cmd
}

// runInitInstallHook implements `specter init --install-hook` (C-22 / AC-27..29).
// Writes .git/hooks/pre-push with mode 0755, wrapping the hook script in a
// fenced region so re-runs replace only the Specter-managed body.
func runInitInstallHook() error {
	hookDir := filepath.Join(".git", "hooks")
	// Use Lstat (not Stat) so a symlinked `.git` is detected. A workspace
	// where `.git` is a symlink to an attacker-chosen path could redirect
	// the hook write to that path, dropping mode-0755 attacker-controlled
	// shell into an arbitrary location. Refuse to write through symlinks.
	info, err := os.Lstat(".git")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: .git not found. Run `specter init --install-hook` from a git repository root.")
		return errSilent
	}
	if info.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(os.Stderr, "error: .git is a symlink; refusing to install hook through a symlink. Resolve the link or run from the actual repository root.")
		return errSilent
	}
	if !info.IsDir() {
		// `.git` can be a regular file in worktrees (it contains `gitdir: <path>`).
		// Worktree support is intentionally out of scope for the v0.11 hook
		// installer — refuse rather than guess, with a clear pointer.
		fmt.Fprintln(os.Stderr, "error: .git is not a directory (looks like a git worktree); install the hook from the primary working tree.")
		return errSilent
	}
	gitDir, err := os.OpenRoot(".git")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening .git: %v\n", err)
		return errSilent
	}
	defer func() { _ = gitDir.Close() }()
	if err := verifyHookDirectory(gitDir, info); err != nil {
		fmt.Fprintf(os.Stderr, "error opening .git: %v\n", err)
		return errSilent
	}
	hooks, err := openHooksDirectory(gitDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening %s: %v\n", hookDir, err)
		return errSilent
	}
	defer func() { _ = hooks.Close() }()
	hookPath := filepath.Join(hookDir, "pre-push")
	existing, err := readInstalledHook(hooks)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading %s: %v\n", hookPath, err)
		return errSilent
	}

	// PrePushHookScript() returns the full fenced template (shebang + markers
	// + body). Extract the body so ReplaceFencedRegion adds exactly one set
	// of markers around it. Hook uses shell-comment markers — HTML-comment
	// markers would be a syntax error in sh.
	hookMarkers := manifest.ShellMarkers("v1")
	hookBody := extractFencedBody(manifest.PrePushHookScript(), hookMarkers)
	body, err := manifest.ReplaceFencedRegion(existing, hookMarkers, hookBody)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error rendering hook: %v\n", err)
		return errSilent
	}
	// Ensure the file starts with a shebang. ReplaceFencedRegion preserves
	// out-of-fence content, so a previously-written shebang survives; if
	// existing was empty we need to prepend.
	if !strings.HasPrefix(body, "#!") {
		body = "#!/bin/sh\n" + body
	}

	if err := replaceInstalledHook(hooks, body); err != nil {
		fmt.Fprintf(os.Stderr, "error writing %s: %v\n", hookPath, err)
		return errSilent
	}

	fmt.Printf("Installed git pre-push hook at %s\n", hookPath)
	fmt.Println("Hook blocks pushes that change implementation files without @spec/@ac annotation deltas.")
	fmt.Println("Bypass with: git push --no-verify")
	return nil
}

// runInitAI implements `specter init --ai <tool>` (C-23 / AC-30..36).
// Writes the per-tool instruction file with the v0.11 fenced template.
func runInitAI(tool string) error {
	target, err := manifest.AITargetPath(tool)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return errSilent
	}

	// Only import a team file that already contains the Specter guide.
	importGuide, explainInline := false, false
	if tool == "claude" {
		info, statErr := os.Lstat("AGENTS.md")
		if statErr == nil && info.Mode().IsRegular() {
			data, readErr := os.ReadFile("AGENTS.md")
			importGuide = readErr == nil && manifest.HasAIGuide(string(data))
		}
		explainInline = !importGuide && !os.IsNotExist(statErr)
	}

	rendered, err := manifest.RenderAIInstructions(tool, importGuide)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return errSilent
	}

	// If the target already exists, replace only the fenced region; preserve
	// out-of-fence content byte-for-byte (AC-35).
	existing := ""
	if data, err := os.ReadFile(target); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "error reading %s: %v\n", target, err)
		return errSilent
	}
	// Extract the body from the freshly-rendered template (which is fully
	// fenced with markdown markers) and apply it via ReplaceFencedRegion to
	// the existing file.
	mdMarkers := manifest.MarkdownMarkers("v1")
	body := extractFencedBody(rendered, mdMarkers)
	final, err := manifest.ReplaceFencedRegion(existing, mdMarkers, body)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return errSilent
	}

	// Create parent dir if needed (AC-32 / AC-33).
	if dir := filepath.Dir(target); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "error creating %s: %v\n", dir, err)
			return errSilent
		}
	}

	if err := os.WriteFile(target, []byte(final), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error writing %s: %v\n", target, err)
		return errSilent
	}

	fmt.Printf("Wrote %s instruction file at %s (%d bytes)\n", tool, target, len(final))
	if importGuide {
		fmt.Println("Detected existing AGENTS.md — CLAUDE.md uses @AGENTS.md import to avoid duplicating the template.")
	} else if explainInline {
		fmt.Println("No usable Specter guide in AGENTS.md. Wrote inline instructions in CLAUDE.md.")
	}
	return nil
}

// extractFencedBody pulls the in-fence body out of a freshly-rendered template,
// stripping the begin/end markers so the body can be re-applied via
// ReplaceFencedRegion to a target that may already have its own out-of-fence
// content.
func extractFencedBody(fenced string, markers manifest.FencedMarkers) string {
	bIdx := strings.Index(fenced, markers.Begin)
	eIdx := strings.Index(fenced, markers.End)
	if bIdx < 0 || eIdx < 0 || eIdx < bIdx {
		return fenced
	}
	body := fenced[bIdx+len(markers.Begin) : eIdx]
	return strings.Trim(body, "\n")
}

// runInitRefresh implements `specter init --refresh` (C-17 through C-21).
// Reads the existing specter.yaml, rescans the specs directory for
// parseable spec IDs, and updates only domains.default.specs. Every other
// manifest field is preserved. In dry-run mode, prints the proposed diff
// and exits without writing.
func runInitRefresh(dryRun bool) error {
	data, err := os.ReadFile("specter.yaml")
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "error: specter.yaml not found. Use `specter init` (without --refresh) to create one.")
			return errSilent
		}
		fmt.Fprintf(os.Stderr, "error reading specter.yaml: %v\n", err)
		return errSilent
	}
	existing, err := manifest.ParseManifest(string(data))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: specter.yaml failed to parse: %v\n", err)
		return errSilent
	}

	// Rescan specs directory for parseable IDs. Same discovery + parse
	// flow as greenfield `specter init`.
	specFiles := discoverSpecs()
	var specIDs []string
	var parseErrors []coverage.ParseErrorEntry
	for _, file := range specFiles {
		fdata, rerr := os.ReadFile(file)
		if rerr != nil {
			parseErrors = append(parseErrors, coverage.ParseErrorEntry{File: file, Type: "io", Message: rerr.Error()})
			continue
		}
		result := parseCLI(fdata)
		if result.OK {
			specIDs = append(specIDs, result.Value.ID)
		} else {
			for _, pe := range result.Errors {
				parseErrors = append(parseErrors, coverage.ParseErrorEntry{
					File: file, Path: pe.Path, Type: pe.Type, Message: pe.Message, Line: pe.Line, Column: pe.Column,
				})
			}
		}
	}

	// C-17: refuse, in both modes, before proposing or writing anything when
	// the default domain is shared through a YAML anchor or alias.
	if path, _ := manifest.SharedDefaultPath(data); path != "" {
		fmt.Fprintf(os.Stderr, "error: specter.yaml uses a YAML anchor or alias at %s; refresh cannot edit it safely, so edit domains.default.specs by hand\n", path)
		return errSilent
	}

	updated, diff := manifest.RefreshManifestDomains(existing, specIDs)

	if dryRun {
		fmt.Println("Dry run — no changes will be written.")
		fmt.Println()
		if len(diff.Added) == 0 && len(diff.Removed) == 0 {
			fmt.Println("No changes needed: domains.default.specs already reflects the on-disk spec set.")
			return nil
		}
		fmt.Println("Proposed changes to domains.default.specs:")
		for _, id := range diff.Added {
			fmt.Printf("  + %s\n", id)
		}
		for _, id := range diff.Removed {
			fmt.Printf("  - %s\n", id)
		}
		fmt.Println()
		fmt.Println("Run `specter init --refresh` (without --dry-run) to apply.")
		return nil
	}

	// C-17: rewrite only domains.default.specs in the file as written, so
	// every other key keeps its declared value and no parse-time default
	// is added.
	out, err := manifest.RewriteDefaultSpecs(data, updated.Domains["default"].Specs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error updating specter.yaml: %v\n", err)
		return errSilent
	}
	if werr := os.WriteFile("specter.yaml", out, 0644); werr != nil {
		fmt.Fprintf(os.Stderr, "error writing specter.yaml: %v\n", werr)
		return errSilent
	}

	fmt.Printf("updated specter.yaml: +%d added, -%d removed\n", len(diff.Added), len(diff.Removed))
	if len(parseErrors) > 0 {
		fmt.Println()
		fmt.Printf("Warning: %d spec file(s) were discovered but could not be parsed:\n", len(parseErrors))
		patterns := coverage.SummarizeParseErrors(parseErrors)
		for _, p := range patterns {
			pathPart := ""
			if p.Path != "" {
				pathPart = fmt.Sprintf(" at %q", p.Path)
			}
			fmt.Printf("  [%s]%s — %d occurrence(s)\n", p.Type, pathPart, p.Count)
		}
		fmt.Println("Run `specter doctor` for a full report.")
	}
	return nil
}

// runInitTemplate creates a draft .spec.yaml from a named template.
//
// C-40: the file goes into the specs directory, which is the nearest
// manifest's settings.specs_dir resolved against that manifest's directory,
// or specs/ under the current directory when there is no manifest. Under a
// manifest, discovery walks only specs_dir, so a file written anywhere else
// is invisible to parse and check.
func runInitTemplate(templateType string, force bool) error {
	content, err := manifest.SpecTemplate(templateType)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return errSilent
	}

	m, root, mErr := loadManifest()
	if mErr != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", mErr)
		fmt.Fprintln(os.Stderr, "       fix specter.yaml first; no template was written")
		return errSilent
	}
	specsDir := m.SpecsDir()
	if root != "" {
		specsDir = filepath.Join(root, specsDir)
	}
	outFile := filepath.Join(specsDir, templateType+".spec.yaml")
	if cwd, cwdErr := os.Getwd(); cwdErr == nil {
		if rel, relErr := filepath.Rel(cwd, outFile); relErr == nil {
			outFile = rel
		}
	}

	if _, statErr := os.Stat(outFile); statErr == nil && !force {
		fmt.Printf("%s already exists. Use --force to overwrite.\n", outFile)
		return errSilent
	}
	if err := os.MkdirAll(filepath.Dir(outFile), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "error creating %s: %v\n", filepath.Dir(outFile), err)
		return errSilent
	}

	if err := os.WriteFile(outFile, []byte(content), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error writing %s: %v\n", outFile, err)
		return errSilent
	}

	fmt.Printf("Created %s (template: %s)\n", outFile, templateType)
	// C-41: name the command the init --ai body sends an agent to first.
	fmt.Println("Edit the file to replace placeholder values, then run: specter check --concrete")
	return nil
}

// doctorCmd implements the specter doctor pre-flight health checker.
//
// @spec spec-doctor
func doctorCmd() *cobra.Command {
	var fix, dryRun, yes, jsonOutput bool
	var baselinePath string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Run pre-flight project health checks",
		Long:  "Checks project readiness before running the full sync pipeline. Reports PASS/WARN/FAIL for each check so developers know exactly what needs attention.\n\nWith --fix, applies known-safe schema-drift rewrites to spec files (initial table: strip trust_level removed in v0.6.5). Add --dry-run to preview without writing.",
		RunE: func(cmd *cobra.Command, args []string) error {
			anyFail := false
			diff := cmd.Flags().Changed("diff")
			structured := jsonOutput || diff
			if structured && (fix || dryRun || yes) {
				return fmt.Errorf("doctor --json and --diff are read-only and cannot be combined with repair flags")
			}
			var baseline []doctorFinding
			if diff {
				var err error
				baseline, err = readDoctorBaseline(baselinePath)
				if err != nil {
					return fmt.Errorf("read doctor baseline: %w", err)
				}
			}
			report := doctorReport{Format: doctorReportFormat, Findings: []doctorFinding{}}
			var output io.Writer = cmd.OutOrStdout()
			if structured {
				output = io.Discard
			}

			// Helper: print an aligned check result line.
			printCheck := func(name, status, msg string) {
				if structured {
					report.Checks = append(report.Checks, doctorCheck{name, status, msg})
					// Parse and per-spec coverage errors each have individual findings.
					if status != "PASS" && !(status == "FAIL" && (name == "parse" || name == "coverage")) {
						report.Findings = append(report.Findings, doctorFinding{Rule: name, Message: msg})
					}
				}
				fmt.Fprintf(output, "  %-12s [%s]  %s\n", name, status, msg)
			}

			fmt.Fprintln(output, "specter doctor")
			fmt.Fprintln(output)

			// C-08: run ALL checks regardless of failures

			// --- Check 1: Manifest presence and validity (C-01, C-18) ---
			//
			// C-18: the three manifest states are distinct and each gets its
			// own verdict. Absent is WARN, present and valid is PASS, present
			// and rejected is FAIL naming the parser's reason. Reporting PASS
			// for a file the same run rejects told the operator the opposite
			// thing twice. The remaining checks run against defaults, which
			// loadManifest already returns on a rejection.
			manifestPath, _ := findManifest()
			m, root, mErr := loadManifest()
			switch {
			case manifestPath == "":
				printCheck("manifest", "WARN", "No specter.yaml found — run `specter init` to scaffold one (optional)")
			case mErr != nil:
				printCheck("manifest", "FAIL", mErr.Error())
				anyFail = true
			default:
				printCheck("manifest", "PASS", "specter.yaml found at "+manifestPath)
			}

			// --- Check 2: .spec.yaml files present (C-02, AC-03) ---
			specFiles := discoverSpecs()
			if len(specFiles) == 0 {
				printCheck("spec-files", "FAIL", "No .spec.yaml files found — create at least one spec to get started")
				anyFail = true
			} else {
				printCheck("spec-files", "PASS", fmt.Sprintf("%d spec file(s) discovered", len(specFiles)))
			}

			// --- Check 3: All specs parse cleanly (C-03, AC-04) ---
			parseOK := true
			parseErrors := 0
			var allParseErrs []coverage.ParseErrorEntry
			var specs []schema.SpecAST
			filesByID := make(map[string]string)
			for _, f := range specFiles {
				data, err := os.ReadFile(f)
				if err != nil {
					parseOK = false
					parseErrors++
					allParseErrs = append(allParseErrs, coverage.ParseErrorEntry{File: f, Type: "io", Message: err.Error()})
					continue
				}
				result := parseCLI(data)
				if result.OK {
					specs = append(specs, *result.Value)
					filesByID[result.Value.ID] = doctorFile(f, root)
				} else {
					parseOK = false
					parseErrors++
					for _, pe := range result.Errors {
						fmt.Fprintf(output, "    %s: %s\n", f, pe.Message)
						allParseErrs = append(allParseErrs, coverage.ParseErrorEntry{
							File: f, Path: pe.Path, Type: pe.Type, Message: pe.Message, Line: pe.Line, Column: pe.Column,
						})
					}
				}
			}
			if structured {
				for _, e := range allParseErrs {
					report.Findings = append(report.Findings, doctorFinding{File: doctorFile(e.File, root), Rule: e.Type, Path: e.Path, Message: e.Message, Line: e.Line})
				}
			}
			if !parseOK {
				printCheck("parse", "FAIL", fmt.Sprintf("%d spec file(s) have parse errors (see above)", parseErrors))
				anyFail = true
				// AC-09 (spec-doctor v1.1.0): when parse fails, name the
				// widespread pattern. If the same (type, path) hits every
				// discovered spec, that's schema drift, not N bugs.
				patterns := coverage.SummarizeParseErrors(allParseErrs)
				if len(patterns) > 0 && len(specFiles) > 0 {
					fmt.Fprintln(output)
					fmt.Fprintln(output, "  Pattern analysis:")
					if top := coverage.SharedParseErrorPattern(patterns, len(specFiles)); top != nil {
						pathPart := ""
						if top.Path != "" {
							pathPart = fmt.Sprintf(" at %q", top.Path)
						}
						fmt.Fprintf(output, "    Every %d discovered spec hit the same failure: [%s]%s.\n", len(specFiles), top.Type, pathPart)
						fmt.Fprintln(output, "    This pattern is the signature of schema version drift —")
						fmt.Fprintln(output, "    your specs may have been written against an older Specter")
						fmt.Fprintln(output, "    schema. Check the spec-parse changelog and migrate each file.")
					} else {
						for _, p := range patterns {
							pathPart := ""
							if p.Path != "" {
								pathPart = fmt.Sprintf(" at %q", p.Path)
							}
							fmt.Fprintf(output, "    [%s]%s — %d occurrence(s) across %d file(s)\n", p.Type, pathPart, p.Count, len(p.Files))
							if len(patterns) > 3 {
								break
							}
						}
					}
				}
			} else if len(specFiles) > 0 {
				printCheck("parse", "PASS", "All specs parse cleanly")
			} else {
				printCheck("parse", "WARN", "No specs to parse")
			}

			// --- Check 4: @spec/@ac annotations in test files (C-04, AC-05) ---
			testFiles := selectTestFiles("", discoveryConfig{manifest: m})
			annotationCount := 0
			for _, f := range testFiles {
				data, ok := readAnnotationFile(f)
				if !ok {
					continue
				}
				annotations := coverage.ExtractAnnotations(string(data), f)
				annotationCount += len(annotations)
			}
			if annotationCount == 0 {
				printCheck("annotations", "WARN", "No @spec/@ac annotations found in test files — add annotations to track coverage")
			} else {
				printCheck("annotations", "PASS", fmt.Sprintf("%d annotation(s) found across %d test file(s)", annotationCount, len(testFiles)))
			}

			// --- Check 5: Coverage meets tier thresholds (C-05, AC-06) ---
			//
			// C-18: this check used to abort the run when the manifest was
			// rejected, which left the operator without a coverage verdict
			// and with the reason printed below a PASS line. It now reuses
			// the manifest loaded by check 1, which is Defaults() on a
			// rejection, and the FAIL verdict there carries the exit code.
			if len(specFiles) > 0 {
				if !parseOK {
					printCheck("coverage", "WARN", "Skipping coverage check — specs have parse errors")
				} else {
					var allAnnotations []coverage.AnnotationMatch
					for _, f := range testFiles {
						data, ok := readAnnotationFile(f)
						if !ok {
							continue
						}
						allAnnotations = append(allAnnotations, coverage.ExtractAnnotations(string(data), f)...)
					}
					resolved := resolveDisplayCoverage(m, specs, allAnnotations)
					if resolved.MissingResults {
						hint := resolved.MissingResultsHint(false, m.Settings.Annotation != nil)
						printCheck("coverage", "FAIL", hint)
						report.Findings = append(report.Findings, doctorFinding{Rule: "coverage", Message: hint})
						anyFail = true
					} else {
						covReport := resolved.Report
						covered, total := coverageCounts(covReport)
						if covReport.Summary.Failing > 0 {
							printCheck("coverage", "FAIL", fmt.Sprintf("%d spec(s) below tier coverage threshold (%d/%d ACs covered)", covReport.Summary.Failing, covered, total))
							for _, e := range covReport.Entries {
								if !e.PassesThreshold {
									report.Findings = append(report.Findings, doctorFinding{Rule: "coverage.threshold", File: filesByID[e.SpecID], Path: e.SpecID, Message: "Coverage is below the required threshold"})
									fmt.Fprintf(output, "    %s: %s coverage (T%d requires %d%%)\n", e.SpecID, coverage.FormatCoveragePct(e.CoveragePct), e.Tier, e.Threshold)
								}
							}
							anyFail = true
						} else {
							printCheck("coverage", "PASS", fmt.Sprintf("All %d spec(s) meet coverage thresholds (%d/%d ACs covered)", len(covReport.Entries), covered, total))
						}
					}
				}
			} else {
				printCheck("coverage", "WARN", "No specs to check coverage for")
			}

			fmt.Fprintln(output)

			// spec-doctor C-11/12/13 (v0.12 / GH-via-feat-doctor-fix):
			// after the diagnostic checks complete, if --fix is on, apply
			// the known-safe rewrite table and print a summary. Exit code
			// under --fix reflects the fix action only (0 on success, even
			// no-op; non-zero only if the rewrite mechanism errored).
			// Diagnostic check failures still appear in the output above
			// but do not drive the exit code under --fix — operator runs
			// `specter doctor` (no --fix) for a pure health-based exit.
			if fix {
				// spec-doctor C-16 (v1.7.0): BETA gate. Print warning + prompt
				// for confirmation unless --yes is set or --dry-run is in use
				// (preview is read-only, no warning needed).
				if !dryRun && !yes {
					proceed, err := confirmFixWithUser(os.Stdin, stdinIsTTY(), os.Stderr)
					if err != nil {
						fmt.Fprintln(os.Stderr, "error:", err)
						return errSilent
					}
					if !proceed {
						fmt.Fprintln(output, "Aborted. No files modified.")
						return nil
					}
				}
				applied, unhandled, err := runDoctorFix(allParseErrs, dryRun)
				if err != nil {
					fmt.Fprintln(os.Stderr, "error:", err)
					return errSilent
				}
				printDoctorFixSummary(applied, unhandled, dryRun)
				return nil
			}

			if structured {
				if err := renderDoctorReport(cmd.OutOrStdout(), report, baseline, jsonOutput); err != nil {
					return err
				}
			}
			// C-06: exit 0 if all PASS/WARN, exit 1 if any FAIL
			if anyFail {
				fmt.Fprintln(output, "Result: FAIL — fix the issues above before running `specter sync`")
				return errSilent
			}
			fmt.Fprintln(output, "Result: OK — project is ready for `specter sync`")
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Write a versioned diagnostic report or baseline comparison as JSON")
	cmd.Flags().StringVar(&baselinePath, "diff", "", "Compare current findings with a saved doctor --json report")
	cmd.Flags().BoolVar(&fix, "fix", false, "Apply known-safe schema-drift rewrites to spec files in place (BETA — see --yes to bypass interactive confirmation)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "With --fix, print what would change without writing to disk (skips BETA prompt)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip the --fix BETA confirmation prompt (for non-interactive use)")
	return cmd
}

// stdinIsTTY checks for a character device before the fix prompt reads stdin.
// A null device also passes this check but returns EOF on its first read.
var stdinIsTTY = func() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// confirmFixWithUser refuses piped input before reading it. On a character
// device, any bytes read form an answer, even if EOF ends the line (C-16).
func confirmFixWithUser(stdin io.Reader, isTTY bool, stderr io.Writer) (bool, error) {
	fmt.Fprintln(stderr, "[BETA] specter doctor --fix")
	fmt.Fprintln(stderr)
	fmt.Fprintln(stderr, "  This command rewrites your .spec.yaml files in place to repair known")
	fmt.Fprintln(stderr, "  schema drift (currently: strip the v0.6.5-removed `trust_level` field).")
	fmt.Fprintln(stderr)
	fmt.Fprintln(stderr, "  Recommended:")
	fmt.Fprintln(stderr, "    - Commit your spec files BEFORE running so changes can be diffed.")
	fmt.Fprintln(stderr, "    - Use --dry-run to preview changes without writing.")
	fmt.Fprintln(stderr, "    - Use --yes (or -y) for non-interactive (CI) runs.")
	fmt.Fprintln(stderr)
	fmt.Fprintf(stderr, "Continue? (y/N): ")

	if isTTY {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && err != io.EOF {
			return false, fmt.Errorf("read stdin: %w", err)
		}
		if len(line) > 0 {
			answer := strings.ToLower(strings.TrimSpace(line))
			return answer == "y" || answer == "yes", nil
		}
	}

	fmt.Fprintln(stderr)
	return false, errors.New("--fix requires interactive confirmation; run with --yes (or -y) for non-interactive use, or run interactively")
}

// doctorFixApplied is one (file, rewrites) tuple produced by runDoctorFix.
// Used by printDoctorFixSummary to emit the C-13 rewritten-files block.
type doctorFixApplied struct {
	File     string
	Rewrites []string
}

// doctorFixUnhandled is one (file, rewrite, reason) tuple produced by
// runDoctorFix when migrate.Apply refused a structurally unsafe shape.
// Used by printDoctorFixSummary to emit the C-15 needs-manual-edit block.
type doctorFixUnhandled struct {
	File    string
	Rewrite string
	Reason  string
}

// runDoctorFix applies the migrate package's rewrite table to every spec
// file with parse errors and canonicalizes specter.yaml when present.
// Returns:
//   - applied: (file, rewrites) tuples where at least one rewrite fired
//   - unhandled: (file, rewrite, reason) tuples where a rewrite predicate
//     matched but migrate.Apply refused due to unsafe YAML shape (C-15).
//
// Under dryRun the on-disk content is left unchanged; both return slices
// still reflect what would have been rewritten / would have been refused
// so the summary can name them.
func runDoctorFix(parseErrors []coverage.ParseErrorEntry, dryRun bool) ([]doctorFixApplied, []doctorFixUnhandled, error) {
	// Group parse errors by file so each file's rewrite table is consulted
	// once with all relevant errors.
	errsByFile := map[string][]coverage.ParseErrorEntry{}
	var fileOrder []string
	for _, e := range parseErrors {
		if _, seen := errsByFile[e.File]; !seen {
			fileOrder = append(fileOrder, e.File)
		}
		errsByFile[e.File] = append(errsByFile[e.File], e)
	}

	var applied []doctorFixApplied
	var unhandled []doctorFixUnhandled
	for _, file := range fileOrder {
		content, err := os.ReadFile(file)
		if err != nil {
			// Read failure already surfaced in the doctor parse check; skip
			// rewrite rather than double-error.
			continue
		}
		result, err := migrate.Apply(content, errsByFile[file])
		if err != nil {
			return nil, nil, fmt.Errorf("rewrite %s: %w", file, err)
		}
		// Surface refusals first so the operator sees them in the summary
		// regardless of whether other rewrites on the same file applied.
		for _, u := range result.Unhandled {
			unhandled = append(unhandled, doctorFixUnhandled{
				File:    file,
				Rewrite: u.Rewrite,
				Reason:  u.Reason,
			})
		}
		if len(result.Applied) == 0 {
			continue
		}
		if !dryRun {
			if err := os.WriteFile(file, result.Content, 0644); err != nil {
				return nil, nil, fmt.Errorf("write %s: %w", file, err)
			}
		}
		applied = append(applied, doctorFixApplied{File: file, Rewrites: result.Applied})
	}

	// spec-doctor C-14 (v0.12): canonicalize specter.yaml when present and
	// missing schema_version. Silent no-op when the file doesn't exist —
	// `specter init` is the right command for that path.
	if manifestApplied, err := canonicalizeManifest(dryRun); err != nil {
		return nil, nil, err
	} else if manifestApplied != nil {
		applied = append(applied, *manifestApplied)
	}

	return applied, unhandled, nil
}

// canonicalizeManifest implements spec-doctor C-14 (v0.12). Returns a
// doctorFixApplied entry with rewrite name "add-schema-version" when the
// manifest existed but lacked a schema_version line. Returns nil if no
// rewrite was needed (manifest absent, OR already declares schema_version).
// Under dryRun, the in-memory result is computed but no file is written.
func canonicalizeManifest(dryRun bool) (*doctorFixApplied, error) {
	manifestPath, _ := findManifest()
	if manifestPath == "" {
		return nil, nil // no manifest → silent no-op (AC-18)
	}
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}
	// Already declares schema_version? byte-unchanged (AC-17). Match a
	// `schema_version:` key at the start of any line — guards against
	// matching a string literal containing the substring elsewhere.
	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "schema_version:") {
			return nil, nil
		}
	}
	// Missing → prepend the canonical line, preserving original bytes
	// after it (AC-16). Use plain string concat so existing comments,
	// formatting, and trailing whitespace are byte-preserved.
	newContent := []byte("schema_version: 1\n" + string(content))
	if !dryRun {
		if err := os.WriteFile(manifestPath, newContent, 0644); err != nil {
			return nil, fmt.Errorf("write %s: %w", manifestPath, err)
		}
	}
	return &doctorFixApplied{
		File:     manifestPath,
		Rewrites: []string{"add-schema-version"},
	}, nil
}

// printDoctorFixSummary emits the spec-doctor summary blocks. Two blocks:
//   - C-13 rewritten: `N file(s) rewritten` (or `would be rewritten` under
//     dry-run), one line per applied rewrite. When N=0 AND no manual-edit
//     entries exist, prints `no changes`.
//   - C-15 needs-manual-edit: `N file(s) need manual edit`, one line per
//     refused rewrite naming the file and reason. Skipped when empty.
func printDoctorFixSummary(applied []doctorFixApplied, unhandled []doctorFixUnhandled, dryRun bool) {
	fmt.Println()
	if len(applied) == 0 && len(unhandled) == 0 {
		fmt.Println("doctor --fix: no changes")
		return
	}
	if len(applied) > 0 {
		totalVerb := "rewritten"
		itemVerb := "rewrite"
		if dryRun {
			totalVerb = "would be rewritten"
			itemVerb = "would rewrite"
		}
		fmt.Printf("doctor --fix: %d file(s) %s\n", len(applied), totalVerb)
		for _, a := range applied {
			for _, name := range a.Rewrites {
				fmt.Printf("  %s %s (%s)\n", itemVerb, a.File, name)
			}
		}
	}
	if len(unhandled) > 0 {
		// Distinct files only — multiple unhandled rewrites on one file
		// still count as one file in the summary header.
		seenFiles := map[string]bool{}
		for _, u := range unhandled {
			seenFiles[u.File] = true
		}
		fmt.Printf("doctor --fix: %d file(s) need manual edit\n", len(seenFiles))
		for _, u := range unhandled {
			fmt.Printf("  skip %s — %s\n", u.File, u.Reason)
		}
	}
}

// explainCmd shows coverage status and annotation examples for a spec's ACs.
//
// @spec spec-explain
func explainCmd() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "explain <spec-id>[:<ac-id>] | annotation | schema [<field-path>]",
		Short: "Read-only diagnostic surfaces: AC coverage, annotation reference, schema reference",
		Long: "Read-only verb with four surfaces:\n" +
			"  explain <spec-id>[:<ac-id>]  show AC coverage and annotation examples (default)\n" +
			"  explain annotation           print the test-annotation reference\n" +
			"  explain schema               print the full schema field reference\n" +
			"  explain schema <field-path>  print detail on one field (e.g., spec.acceptance_criteria.items.approval_gate)\n",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Dispatch on first arg: reference keyword or spec-id.
			switch args[0] {
			case "annotation":
				if jsonOutput {
					return fmt.Errorf("--json is supported for spec and criterion lookups")
				}
				if len(args) != 1 {
					return fmt.Errorf("explain annotation takes no arguments")
				}
				fmt.Print(explain.AnnotationReference())
				return nil
			case "schema":
				if jsonOutput {
					return fmt.Errorf("--json is supported for spec and criterion lookups")
				}
				schemaJSON, err := parser.SchemaBytes()
				if err != nil {
					return fmt.Errorf("load schema: %w", err)
				}
				if len(args) == 1 {
					out, err := explain.RenderSchemaReference(schemaJSON)
					if err != nil {
						return err
					}
					fmt.Print(out)
					return nil
				}
				out, err := explain.RenderSchemaField(schemaJSON, args[1])
				if err != nil {
					fmt.Fprintln(os.Stderr, "error:", err.Error())
					return errSilent
				}
				fmt.Print(out)
				return nil
			}
			scope := strings.Join(args, " ")
			target, err := parseTarget(args)
			report := explainScope{Scope: scope}
			if err != nil {
				report.Lookup = "invalid"
				return report.refuseExplainLookup(jsonOutput, 0, err.Error())
			}
			specID, acID := target.SpecID, target.ACID

			m, root := warnManifestRejected()
			discovery := discoveryConfig{manifest: m, root: root, testRoot: root}
			specFiles := discoverSpecs(discovery)
			inputs, specs, _ := parseAllSpecs(specFiles)
			var targetSpec *schema.SpecAST
			for i := range specs {
				if specs[i].ID == specID {
					targetSpec = &specs[i]
					break
				}
			}
			report.Target, report.Lookup, _ = locateTarget(inputs, *target, root)
			if report.Target == nil {
				message := fmt.Sprintf("spec %q not found", specID)
				if targetSpec != nil {
					message = fmt.Sprintf("%s not found in spec %q", acID, specID)
				}
				if report.Lookup == "ambiguous" {
					message = fmt.Sprintf("target %q is ambiguous", scope)
				}
				details := []string{fmt.Sprintf("  searched %d spec files", len(specFiles))}
				if report.Lookup == "not_found" {
					if targetSpec != nil {
						ids := make([]string, 0, len(targetSpec.AcceptanceCriteria))
						for _, ac := range targetSpec.AcceptanceCriteria {
							ids = append(ids, ac.ID)
						}
						details = append(details, "  available ACs: "+strings.Join(ids, " "))
					} else if len(specs) > 0 {
						ids := make([]string, 0, len(specs))
						for _, spec := range specs {
							ids = append(ids, spec.ID)
						}
						details = append(details, "  available specs: "+strings.Join(ids, " "))
					}
				}
				return report.refuseExplainLookup(jsonOutput, len(specFiles), message, details...)
			}

			// Discover test files and build coverage
			testFiles := selectTestFiles("", discovery)
			var allAnnotations []coverage.AnnotationMatch
			for _, f := range testFiles {
				data, ok := readAnnotationFile(f)
				if !ok {
					continue
				}
				allAnnotations = append(allAnnotations, coverage.ExtractAnnotations(string(data), filepath.ToSlash(discovery.testPath(f)))...)
			}

			results, resultsErr := readSelectedResults(root)
			if resultsErr != nil {
				fmt.Fprintf(os.Stderr, "warn: could not parse .specter-results.json: %v\n", resultsErr)
			}
			resolved := coverage.Resolve(m, "", nil, []schema.SpecAST{*targetSpec}, allAnnotations, m.CoverageThresholds(), results)
			var rows []coverage.CriterionRow
			var hint string
			if resolved.MissingResults {
				hint = resolved.MissingResultsHint(false, resolved.Mode.AnnotationDeclared)
				rows = make([]coverage.CriterionRow, 0, len(resolved.Verdicts))
				for _, v := range resolved.Verdicts {
					rows = append(rows, v.Row(resolved.Mode, true))
				}
			} else {
				rows = resolved.Report.Entries[0].Criteria
			}
			var selected *schema.AcceptanceCriterion
			if acID != "" {
				for i := range targetSpec.AcceptanceCriteria {
					if targetSpec.AcceptanceCriteria[i].ID == acID {
						selected = &targetSpec.AcceptanceCriteria[i]
						rows = rows[i : i+1]
						break
					}
				}
				report.Implementation = implementationEvidence(root, targetSpec, acID, testFiles, discovery)
			}
			if jsonOutput {
				doc := struct {
					explainScope
					SpecID   string                  `json:"spec_id"`
					Criteria []coverage.CriterionRow `json:"criteria"`
					Hint     string                  `json:"hint,omitempty"`
				}{report, specID, rows, hint}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(doc)
			}
			report.print()
			if selected == nil {
				return explainListMode(targetSpec, resolved, rows, hint, testFiles)
			}
			return explainDetailMode(targetSpec, selected, rows[0], hint, testFiles, detectAnnotationLanguages(testFiles))
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Write a spec card or criterion detail as JSON")
	return cmd
}

// explainListMode renders the spec card: tier, coverage %, and per-AC status
// with the test file(s) covering each AC.
func explainListMode(spec *schema.SpecAST, resolved coverage.Resolution, rows []coverage.CriterionRow, hint string, testFiles []string) error {
	if resolved.MissingResults {
		fmt.Printf("  Tier: %d    Coverage: NO RESULTS\n%s\n\n", spec.Tier, hint)
	} else {
		entry := resolved.Report.Entries[0]
		fmt.Printf("  Tier: %d    Coverage: %s (%d/%d ACs)\n\n", spec.Tier, coverage.FormatCoveragePct(entry.CoveragePct), len(entry.CoveredACs), entry.TotalACs)
	}
	fmt.Printf("  %-8s %-8s  %-40s  %s\n", "Status", "AC", "Description", "Test files")
	fmt.Println("  " + strings.Repeat("-", 90))

	for i, ac := range spec.AcceptanceCriteria {
		row := rows[i]
		status := explainStatus(row.Status)
		files := strings.Join(row.Files, ", ")
		desc := textfmt.Truncate(ac.Description, maxDescLen, "...")
		fmt.Printf("  %-8s %-8s  %-40s  %s\n", status, ac.ID, desc, files)
	}

	fmt.Printf("\n  Scanned %d test file(s)\n", len(testFiles))
	fmt.Printf("  Run `specter explain %s:<ac-id>` for annotation examples\n", spec.ID)
	return nil
}

// explainDetailMode shows full details and annotation example for one AC.
func explainDetailMode(spec *schema.SpecAST, targetAC *schema.AcceptanceCriterion, row coverage.CriterionRow, hint string, testFiles, langs []string) error {
	acID := targetAC.ID
	files := row.Files
	fmt.Printf("  Spec:   %s (v%s, tier %d)\n", spec.ID, spec.Version, spec.Tier)
	fmt.Printf("  %s:  %s\n", acID, targetAC.Description)

	status := explainStatus(row.Status)
	fmt.Printf("  Status: %s\n\n", status)
	if hint != "" {
		fmt.Println(hint)
	}
	if len(files) > 0 {
		if status == "COVERED" {
			fmt.Println("  Covered in:")
		} else {
			fmt.Println("  Annotated in:")
		}
		for _, f := range files {
			fmt.Printf("    %s\n", f)
		}
	} else {
		fmt.Println("  To cover this AC, add annotations in your test file:")
		fmt.Println()
		for _, lang := range langs {
			fmt.Printf("  %s:\n", lang)
			switch lang {
			case "Python":
				// spec-explain C-13 (v0.12 / GH #77): Python's source-comment
				// pattern alone fails coverage --strict because pytest's JUnit
				// XML doesn't include source-file scans — only runtime emission
				// via system-out reaches `specter ingest`. Teach the dual-channel
				// pattern: source comments + pytest.mark.spec decorator +
				// conftest autouse fixture (emits Convention B into system-out)
				// + pytest.ini settings (junit_logging = system-out plus marker
				// registration).
				funcName := "test_" + sanitizeID(spec.ID) + "_" + strings.ToLower(strings.ReplaceAll(acID, "-", "_"))
				fmt.Printf("    # Test (carries both Convention B source comments AND pytest.mark.spec):\n")
				fmt.Printf("    # @spec %s\n", spec.ID)
				fmt.Printf("    # @ac %s\n", acID)
				fmt.Printf("    @pytest.mark.spec(%q, %q)\n", spec.ID, acID)
				fmt.Printf("    def %s():\n", funcName)
				fmt.Printf("        # %s\n", targetAC.Description)
				fmt.Printf("        ...\n")
				fmt.Println()
				fmt.Printf("    # conftest.py — emits Convention B into JUnit <system-out>\n")
				fmt.Printf("    # so `specter ingest` sees the (spec_id, ac_id) pair:\n")
				fmt.Printf("    import pytest\n")
				fmt.Printf("\n")
				fmt.Printf("    @pytest.fixture(autouse=True)\n")
				fmt.Printf("    def specter_emit_annotations(request):\n")
				fmt.Printf("        marker = request.node.get_closest_marker(\"spec\")\n")
				fmt.Printf("        if marker:\n")
				fmt.Printf("            spec_id, *ac_ids = marker.args\n")
				fmt.Printf("            print(f\"// @spec {spec_id}\")\n")
				fmt.Printf("            for ac_id in ac_ids:\n")
				fmt.Printf("                print(f\"// @ac {ac_id}\")\n")
				fmt.Printf("        yield\n")
				fmt.Println()
				fmt.Printf("    # pytest.ini — registers the marker and routes prints to JUnit:\n")
				fmt.Printf("    [pytest]\n")
				fmt.Printf("    markers =\n")
				fmt.Printf("        spec: Specter SDD spec/AC mapping\n")
				fmt.Printf("    junit_logging = system-out\n")
			case "TypeScript / JavaScript":
				fmt.Printf("    // @spec %s\n", spec.ID)
				fmt.Printf("    // @ac %s\n", acID)
				fmt.Printf("    it('%s/%s', () => {\n", spec.ID, acID)
				fmt.Printf("      // test implementation\n")
				fmt.Printf("    });\n")
			default: // Go / generic
				fmt.Printf("    // @spec %s\n", spec.ID)
				fmt.Printf("    // @ac %s\n", acID)
				funcName := "Test" + toCamelCase(spec.ID) + "_" + strings.ReplaceAll(acID, "-", "")
				fmt.Printf("    func %s(t *testing.T) {\n", funcName)
				fmt.Printf("        t.Run(%q, func(t *testing.T) {\n", spec.ID+"/"+acID)
				fmt.Println("            // test implementation")
				fmt.Println("        })")
				fmt.Printf("    }\n")
			}
			fmt.Println()
		}
		// AC-13: when test discovery returned nothing, detectAnnotationLanguages
		// fell back to the Go default. Note the dual-channel requirement
		// explicitly so the developer is not led down the source-only path.
		if len(testFiles) == 0 {
			fmt.Println("  Note: source comments alone do not satisfy `coverage --strict`.")
			fmt.Println("  Tests must produce a runner-visible signal (Convention A: spec-id/AC-NN")
			fmt.Println("  in the test name, OR Convention B: emit `// @spec`/`// @ac` lines via")
			fmt.Println("  test stdout). Run `specter explain annotation` for the full reference.")
			fmt.Println()
		}
	}

	fmt.Printf("  Scanned %d test file(s)\n", len(testFiles))
	return nil
}

// detectAnnotationLanguages returns the annotation language labels for a set of test files.
//
// C-08: detect from file extensions.
func detectAnnotationLanguages(testFiles []string) []string {
	hasGo, hasPy, hasTS := false, false, false
	for _, f := range testFiles {
		switch {
		case strings.HasSuffix(f, ".go"):
			hasGo = true
		case strings.HasSuffix(f, ".py"):
			hasPy = true
		case strings.HasSuffix(f, ".ts") || strings.HasSuffix(f, ".tsx") ||
			strings.HasSuffix(f, ".js") || strings.HasSuffix(f, ".jsx"):
			hasTS = true
		}
	}
	// Default to Go/generic if nothing detected
	if !hasGo && !hasPy && !hasTS {
		return []string{"Go / generic"}
	}
	var langs []string
	if hasGo {
		langs = append(langs, "Go / generic")
	}
	if hasPy {
		langs = append(langs, "Python")
	}
	if hasTS {
		langs = append(langs, "TypeScript / JavaScript")
	}
	return langs
}

func sanitizeID(id string) string {
	return strings.ReplaceAll(id, "-", "_")
}

func toCamelCase(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// watchCmd re-runs the sync pipeline whenever spec or test files change.
//
// @spec spec-watch
func watchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Re-run sync pipeline on file changes",
		Long:  "Watches .spec.yaml and test files for changes and re-runs the full sync pipeline. Press Ctrl+C to stop.",
		RunE: func(cmd *cobra.Command, args []string) error {
			m, _, mErr := loadManifest()
			if mErr != nil {
				fmt.Fprintln(os.Stderr, "error:", mErr)
				return errSilent
			}

			specsDir := m.SpecsDir()
			fmt.Printf("specter watch\n\n")
			fmt.Printf("  Watching: %s, test files\n", specsDir)
			fmt.Printf("  Press Ctrl+C to stop\n\n")

			watcher, err := fsnotify.NewWatcher()
			if err != nil {
				return fmt.Errorf("failed to start file watcher: %w", err)
			}
			defer func() { _ = watcher.Close() }()

			tree := watchTree{watcher: watcher}
			tree.configure(m)

			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			defer signal.Stop(sig)

			// C-06: run once immediately on startup
			runWatchCycle(m)

			// Debounce: coalesce rapid successive events into one cycle.
			var debounce <-chan time.Time

			for {
				select {
				case <-sig:
					fmt.Println("\nstopped")
					return nil
				case event, ok := <-watcher.Events:
					if !ok {
						return nil
					}
					if tree.changed(event) {
						debounce = time.After(watchDebounce)
					}
				case err, ok := <-watcher.Errors:
					if !ok {
						return nil
					}
					fmt.Fprintf(os.Stderr, "watch error: %v\n", err)
				case <-debounce:
					debounce = nil
					next, _, err := loadManifest()
					if err != nil {
						fmt.Printf("[%s] FAIL  manifest  (%s)\n", time.Now().Format("15:04:05"), err)
						continue
					}
					if m.SpecsDir() != next.SpecsDir() || !slices.Equal(m.Settings.TestsGlob, next.Settings.TestsGlob) ||
						!slices.Equal(m.ExcludePatterns(), next.ExcludePatterns()) {
						tree.configure(next)
					}
					m = next
					runWatchCycle(m)
				}
			}
		},
	}
	return cmd
}

// runWatchCycle executes the full sync pipeline and prints a compact summary line.
//
// C-03: timestamped summary, C-07: continues on FAIL.
func runWatchCycle(m *manifest.Manifest) {
	specFiles := discoverSpecs()
	testFiles := selectTestFiles("", discoveryConfig{manifest: m})

	timestamp := time.Now().Format("15:04:05")

	if len(specFiles) == 0 {
		fmt.Printf("[%s] WARN  no spec files found\n", timestamp)
		return
	}

	inputs, specs, hasErrors := parseAllSpecs(specFiles)
	if hasErrors {
		fmt.Printf("[%s] FAIL  parse\n", timestamp)
		return
	}

	// Resolve — detect cycles, dangling refs, version mismatches
	graph := resolver.ResolveSpecs(inputs)
	resolverFail := false
	for _, d := range graph.Diagnostics {
		if d.Severity == "error" {
			resolverFail = true
			break
		}
	}
	if resolverFail {
		fmt.Printf("[%s] FAIL  resolve  (%d issue(s))\n", timestamp, len(graph.Diagnostics))
		return
	}

	// Check — structural rules
	opts := &checker.CheckOptions{
		Strict:      m.Settings.Strict,
		WarnOnDraft: m.Settings.WarnOnDraft,
	}
	checkResult := checker.CheckSpecs(graph, opts)
	if checkResult.Summary.Errors > 0 {
		fmt.Printf("[%s] FAIL  check  (%d error(s))\n", timestamp, checkResult.Summary.Errors)
		return
	}

	// Coverage
	var allAnnotations []coverage.AnnotationMatch
	for _, f := range testFiles {
		data, ok := readAnnotationFile(f)
		if !ok {
			continue
		}
		allAnnotations = append(allAnnotations, coverage.ExtractAnnotations(string(data), f)...)
	}

	resolved := resolveDisplayCoverage(m, specs, allAnnotations)
	if resolved.MissingResults {
		fmt.Printf("[%s] FAIL  coverage  (%s)\n", timestamp, resolved.MissingResultsHint(false, m.Settings.Annotation != nil))
		return
	}
	report := resolved.Report
	coveredACs, totalACs := coverageCounts(report)

	passing := report.Summary.Passing
	failing := report.Summary.Failing

	status := "PASS"
	if failing > 0 {
		status = "FAIL"
	}

	fmt.Printf("[%s] %-4s  %d spec(s)  %d/%d ACs covered  (%d passing, %d failing)\n",
		timestamp, status, len(specs), coveredACs, totalACs, passing, failing)
}

// modsChanged returns true if any file's modification time differs between snapshots.
func modsChanged(prev, curr map[string]time.Time) bool {
	if len(prev) != len(curr) {
		return true
	}
	for f, t := range curr {
		if prev[f] != t {
			return true
		}
	}
	return false
}

// @spec spec-diff
func diffCmd() *cobra.Command {
	// C-14: opt-in. The default stays 0 because `diff` is a documented
	// diagnostic surface, and changing an exit code silently breaks every
	// existing caller.
	var exitCode bool
	cmd := &cobra.Command{
		Use:   "diff <path>[@<ref>] <path>[@<ref>]",
		Short: "Polymorphic diff — spec (default) or coverage",
		Long: `Show a semantic diff between two snapshots:

  specter diff <path>[@ref] <path>[@ref]   — spec kind (default; backward compat with v1.x)
  specter diff coverage <baseline.json> <current.json>  — coverage kind (per-spec AC delta)

For the spec kind, each path argument is either:
  path            — read from disk
  path@ref        — read from git (e.g. specs/foo.spec.yaml@HEAD~1)

Example (spec kind):
  specter diff specs/engine.spec.yaml@HEAD~5 specs/engine.spec.yaml

Example (coverage kind):
  specter diff coverage baseline-coverage.json current-coverage.json`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			warned := make(map[string]bool)
			v1, err := readSpecAtRef(args[0], warned)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading %s: %v\n", args[0], err)
				return errSilent
			}
			v2, err := readSpecAtRef(args[1], warned)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading %s: %v\n", args[1], err)
				return errSilent
			}

			d := specdiff.DiffSpecs(*v1, *v2)

			if d.Class == specdiff.ChangeUnchanged {
				fmt.Printf("spec %s %s → %s: no changes\n", d.SpecID, d.OldVersion, d.NewVersion)
				return nil
			}

			// C-14: the failing exit is applied after the report, so the
			// operator always sees what failed before the process leaves.
			defer func() {
				if exitCode && d.Class == specdiff.ChangeBreaking {
					os.Exit(exitDiffBreaking)
				}
			}()

			fmt.Printf("spec %s %s → %s [%s]\n", d.SpecID, d.OldVersion, d.NewVersion, d.Class)
			fmt.Println()

			if d.OldTier != d.NewTier {
				fmt.Printf("  ~tier: %d → %d\n", d.OldTier, d.NewTier)
			}
			for _, c := range d.ACChanges {
				switch c.Kind {
				case "added":
					fmt.Printf("  +%s: %s\n", c.ID, c.Description)
				case "removed":
					fmt.Printf("  -%s: %s\n", c.ID, c.Description)
				case "changed":
					// C-03: a criterion changes in two ways and the line says
					// which. An identical description on both sides of an
					// arrow tells the reader nothing.
					switch {
					case c.OldDesc != c.Description && len(c.ChangedFields) > 0:
						fmt.Printf("  ~%s: %s → %s (also %s)\n",
							c.ID, c.OldDesc, c.Description, strings.Join(c.ChangedFields, ", "))
					case c.OldDesc != c.Description:
						fmt.Printf("  ~%s: %s → %s\n", c.ID, c.OldDesc, c.Description)
					default:
						fmt.Printf("  ~%s: %s changed (description unchanged)\n",
							c.ID, strings.Join(c.ChangedFields, ", "))
					}
				}
			}
			for _, c := range d.ConstraintChanges {
				switch c.Kind {
				case "added":
					fmt.Printf("  +%s: %s\n", c.ID, c.Description)
				case "removed":
					fmt.Printf("  -%s: %s\n", c.ID, c.Description)
				case "changed":
					if c.OldDesc != c.Description {
						fmt.Printf("  ~%s: %s → %s\n", c.ID, c.OldDesc, c.Description)
					}
					if c.OldEnforcement != c.NewEnforcement {
						fmt.Printf("  ~%s: enforcement: %s → %s\n", c.ID, c.OldEnforcement, c.NewEnforcement)
					}
				}
			}
			for _, dc := range d.DepChanges {
				fmt.Printf("  ~depends_on %s: %s → %s\n", dc.SpecID, dc.OldRange, dc.NewRange)
			}
			return nil
		},
	}

	// v0.13 C3: register the coverage kind as a subcommand. Cobra
	// dispatches to it when invoked as `specter diff coverage ...`.
	// The parent diffCmd's RunE handles the implicit spec kind for
	// backward-compat with v1.x callers (`specter diff <path1> <path2>`).
	cmd.AddCommand(diffCoverageCmd())
	cmd.Flags().BoolVar(&exitCode, "exit-code", false,
		"Exit with code 10 when the change is breaking (default: always exit 0)")

	return cmd
}

// diffCoverageCmd is the `specter diff coverage` subcommand (spec-diff
// 2.0.0 C-10). Reads two `coverage --json` files and emits the per-spec
// AC delta (gained / lost ACs, coverage_pct change, specs added/removed).
func diffCoverageCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "coverage <baseline.json> <current.json>",
		Short: "Diff two coverage --json snapshots (per-spec AC delta)",
		Long: `Read two CoverageReport JSON files and emit the per-spec AC delta.

Each argument is a path to a ` + "`coverage --json`" + ` output. Useful for tracking
AC coverage drift between CI runs.

Output:
  +spec spec-bar               — spec added in current
  -spec spec-stale             — spec removed in current
  +spec-foo/AC-02              — AC GAINED coverage in current
  -spec-foo/AC-03              — AC LOST coverage in current
  ~spec-foo coverage_pct: 50.0 → 100.0 (passes_threshold: false → true)

Exit code 0 always — this is a diagnostic surface, not a gate.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			baseline, err := readCoverageReportFromFile(args[0])
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading %s: %v\n", args[0], err)
				return errSilent
			}
			current, err := readCoverageReportFromFile(args[1])
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading %s: %v\n", args[1], err)
				return errSilent
			}

			diff := specdiff.DiffCoverageReports(*baseline, *current)
			if diff.IsEmpty() {
				fmt.Println("coverage reports are identical")
				return nil
			}

			for _, spec := range diff.SpecsAdded {
				fmt.Printf("+spec %s\n", spec)
			}
			for _, spec := range diff.SpecsRemoved {
				fmt.Printf("-spec %s\n", spec)
			}
			for _, change := range diff.SpecChanges {
				for _, ac := range change.GainedACs {
					fmt.Printf("+%s/%s\n", change.SpecID, ac)
				}
				for _, ac := range change.LostACs {
					fmt.Printf("-%s/%s\n", change.SpecID, ac)
				}
				if change.BaselineCoveragePct != change.CurrentCoveragePct ||
					change.BaselinePassesThreshold != change.CurrentPassesThreshold {
					fmt.Printf("~%s coverage_pct: %.1f → %.1f (passes_threshold: %v → %v)\n",
						change.SpecID,
						change.BaselineCoveragePct, change.CurrentCoveragePct,
						change.BaselinePassesThreshold, change.CurrentPassesThreshold)
				}
			}
			return nil
		},
	}
}

// readCoverageReportFromFile parses a coverage --json output file.
//
// spec-diff C-12 (v2.1.0): MaxCoverageReportBytes (16 MiB) caps the
// input size BEFORE json.Unmarshal allocates. A malicious or
// accidentally huge JSON file would otherwise buffer fully into memory
// and could OOM the process. The size check uses os.Stat to avoid
// reading even one byte of an oversized file.
func readCoverageReportFromFile(path string) (*coverage.CoverageReport, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat: %w", err)
	}
	if info.Size() > coverage.MaxCoverageReportBytes {
		return nil, fmt.Errorf("coverage report %s exceeds %d byte limit (got %d bytes)",
			path, coverage.MaxCoverageReportBytes, info.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	var rep coverage.CoverageReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}
	return &rep, nil
}

// readSpecAtRef reads and parses a spec from disk or from a git ref.
// The argument format is path[@ref]. If no @ref, reads from disk.
func readSpecAtRef(arg string, warned map[string]bool) (*schema.SpecAST, error) {
	// Split on the last '@' to get path and ref
	path, ref := arg, ""
	if idx := strings.LastIndex(arg, "@"); idx > 0 {
		path, ref = arg[:idx], arg[idx+1:]
	}

	var content []byte
	if ref == "" {
		// Read from disk
		var err error
		content, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	} else {
		// Read from git: git show <ref>:<path>
		// Normalize path to be repo-relative
		out, err := gitShow(ref, path)
		if err != nil {
			return nil, fmt.Errorf("git show failed: %w", err)
		}
		content = out
	}

	pr := parser.ParseSpec(string(content))
	if !pr.OK {
		return nil, fmt.Errorf("parse failed: %v", pr.Errors)
	}
	for _, msg := range pr.Warnings {
		if !warned[msg] {
			printParseWarnings([]string{msg})
			warned[msg] = true
		}
	}
	return pr.Value, nil
}

// validGitRef matches the characters that appear in valid git refs:
// branch names, tags, commit SHAs, and revision qualifiers like HEAD~1.
var validGitRef = regexp.MustCompile(`^[a-zA-Z0-9_.~^/\-]+$`)

// gitShow runs `git show <ref>:<path>` and returns the output.
// The path is resolved to be repo-root-relative so git show works
// regardless of the working directory within the repo.
func gitShow(ref, path string) ([]byte, error) {
	if !validGitRef.MatchString(ref) {
		return nil, fmt.Errorf("invalid git ref %q: must match [a-zA-Z0-9_.~^/\\-]+", ref)
	}
	// Get the repo root
	rootBytes, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}
	root := strings.TrimSpace(string(rootBytes))

	// Resolve path to absolute, then make it relative to root
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	relPath, err := filepath.Rel(root, absPath)
	if err != nil {
		return nil, err
	}

	return exec.Command("git", "show", ref+":"+relPath).Output()
}
