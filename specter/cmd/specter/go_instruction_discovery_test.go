// @spec spec-manifest
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

var instructionCall = regexp.MustCompile("t\\.Run\\s*\\(\\s*(\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`)")
var instructionPair = regexp.MustCompile(`([a-z][a-z0-9-]*)/(AC-(?:[0-9]+|NN))\b`)

type discoveredInstruction struct{ path, category, name string }

func instructionNames(body string) ([]string, error) {
	var names []string
	for _, match := range instructionCall.FindAllStringSubmatch(body, -1) {
		name, err := strconv.Unquote(match[1])
		if err != nil {
			return nil, err
		}
		if instructionPair.MatchString(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// instructionExcluded applies identically to Git inventories and archive walks.
func instructionExcluded(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case ".git", ".workflow", ".claude", ".codex", ".agents", ".aws", ".idea", ".vscode",
			"node_modules", "vendor", "bin", "dist", "out", "research", "testdata", "fixtures":
			return true
		}
	}
	for _, dir := range []string{"specs", "docs/archive", "docs/context", "docs/design", "docs/reviewer", "docs/roadmap"} {
		if strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	switch rel {
	case "AGENTS.md", "CLAUDE.md", "BACKLOG.md", "docs/DOC_STYLE_GUIDE.md":
		return true
	}
	return parts[len(parts)-1] == "CHANGELOG.md"
}

func instructionFiles(root string) ([]string, error) {
	inCheckout := false
	for dir := root; ; dir = filepath.Dir(dir) {
		marker := filepath.Join(dir, ".git")
		if info, err := os.Stat(marker); err == nil {
			// A directory named .git alone need not be checkout metadata.
			// Worktree gitfiles are resolved by Git during inventory.
			if !info.IsDir() {
				inCheckout = true
				break
			}
			if _, err := os.Stat(filepath.Join(marker, "HEAD")); err == nil {
				inCheckout = true
				break
			} else if !os.IsNotExist(err) {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	var paths []string
	if inCheckout {
		cmd := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
		output, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("instruction Git inventory: %w", err)
		}
		if len(output) > 0 && output[len(output)-1] != 0 {
			return nil, fmt.Errorf("instruction Git inventory is not NUL terminated")
		}
		for _, rel := range strings.Split(string(output), "\x00") {
			if rel == "" {
				continue
			}
			if filepath.IsAbs(rel) || filepath.ToSlash(filepath.Clean(rel)) != rel || rel == ".." || strings.HasPrefix(rel, "../") {
				return nil, fmt.Errorf("instruction Git inventory path outside root: %q", rel)
			}
			if !instructionExcluded(rel) {
				paths = append(paths, rel)
			}
		}
	} else {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if entry.IsDir() {
				if instructionExcluded(rel + "/") {
					return filepath.SkipDir
				}
				return nil
			}
			if !instructionExcluded(rel) {
				paths = append(paths, rel)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(paths)
	return paths, nil
}

func discoverInstructions(root string) ([]discoveredInstruction, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	paths, err := instructionFiles(root)
	if err != nil {
		return nil, err
	}
	var found []discoveredInstruction
	previous := ""
	for _, rel := range paths {
		if rel == previous {
			continue
		}
		previous = rel
		category := ""
		if strings.HasSuffix(rel, ".md") {
			category = "documentation"
			switch {
			case strings.HasPrefix(rel, "vscode-extension/walkthrough/"):
				category = "walkthrough"
			case strings.HasPrefix(rel, "internal/explain/"):
				category = "embedded_reference"
			}
		}
		template := strings.HasPrefix(rel, "internal/manifest/") && strings.HasSuffix(rel, ".go") && strings.Contains(filepath.Base(rel), "templates") && !strings.HasSuffix(rel, "_test.go")
		if template {
			category = "templates"
		}
		if category == "" {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		within, err := filepath.Rel(root, resolved)
		if err != nil {
			return nil, err
		}
		if within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("instruction candidate outside root: %q", rel)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		bodies := []string{string(data)}
		if template {
			file, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
			if err != nil {
				return nil, err
			}
			bodies = nil
			var decodeErr error
			ast.Inspect(file, func(node ast.Node) bool {
				if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					decoded, err := strconv.Unquote(literal.Value)
					if err != nil {
						decodeErr = err
					} else {
						bodies = append(bodies, decoded)
					}
				}
				return true
			})
			if decodeErr != nil {
				return nil, decodeErr
			}
		}
		for _, body := range bodies {
			names, err := instructionNames(body)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				found = append(found, discoveredInstruction{rel, category, name})
			}
		}
	}
	return found, nil
}

func instructionViolations(names []discoveredInstruction) []string {
	var violations []string
	for _, example := range names {
		for _, pair := range instructionPair.FindAllStringIndex(example.name, -1) {
			suffix := example.name[pair[1]:]
			if len(suffix) > 0 && unicode.IsSpace([]rune(suffix)[0]) && strings.TrimSpace(suffix) != "" {
				violations = append(violations, fmt.Sprintf("%s: %q", example.path, example.name))
			}
		}
	}
	return violations
}

// @ac AC-81
func TestGoInstructionDiscovery(t *testing.T) {
	t.Run("spec-manifest/AC-81/current public instructions", func(t *testing.T) {
		names, err := discoverInstructions(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		categories := map[string]int{}
		for _, example := range names {
			categories[example.category]++
		}
		for _, category := range []string{"documentation", "walkthrough", "embedded_reference", "templates"} {
			if categories[category] == 0 {
				t.Errorf("no names inspected in %s", category)
			}
		}
		for _, violation := range instructionViolations(names) {
			t.Error(violation)
		}
	})
	t.Run("spec-manifest/AC-81/four extracted document names roundtrip", func(t *testing.T) {
		docs := []struct{ path, pair string }{
			{"docs/CLI_REFERENCE.md", "user-registration/AC-01"},
			{"docs/explainer/writing-acceptance-criteria.md", "payment-charge/AC-04"},
			{"vscode-extension/walkthrough/step3.md", "user-create/AC-01"},
			{"docs/AI_PROMPTS.md", "example-spec/AC-01"},
		}
		for _, doc := range docs {
			t.Run(doc.path, func(t *testing.T) {
				data, err := os.ReadFile(filepath.Join("..", "..", doc.path))
				if err != nil {
					t.Fatal(err)
				}
				names, err := instructionNames(string(data))
				if err != nil {
					t.Fatal(err)
				}
				matched := 0
				for i, extracted := range names {
					name := strings.Replace(extracted, "spec-id", "example-spec", 1)
					name = strings.Replace(name, "AC-NN", "AC-01", 1)
					pair := instructionPair.FindStringSubmatch(name)
					if len(pair) != 3 || pair[1]+"/"+pair[2] != doc.pair {
						continue
					}
					matched++
					t.Run(fmt.Sprintf("example-%d", i), func(t *testing.T) {
						instructionExampleRoundTrip(t, name, pair[1], pair[2], false)
					})
				}
				if matched == 0 {
					t.Errorf("missing required pair %s in extracted names %q", doc.pair, names)
				}
			})
		}
	})
}

// @ac AC-81
func TestGoInstructionDiscoveryControls(t *testing.T) {
	t.Run("spec-manifest/AC-81/new files and exclusions", func(t *testing.T) {
		check := func(t *testing.T, path, content string, wantNames int, bad bool) {
			t.Helper()
			root := t.TempDir()
			target := filepath.Join(root, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			names, err := discoverInstructions(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(names) != wantNames {
				t.Errorf("%s: want %d discovered names, got %v", path, wantNames, names)
			}
			violations := instructionViolations(names)
			if (len(violations) > 0) != bad {
				t.Errorf("%s: bad=%t, violations=%v", path, bad, violations)
			}
			if bad && len(names) == 1 && (len(violations) != 1 || !strings.Contains(violations[0], path) || !strings.Contains(violations[0], strconv.Quote(names[0].name))) {
				t.Errorf("violation must report path %q and name %q; got %v", path, names[0].name, violations)
			}
		}
		paths := []string{"NEW_GUIDE.md", "docs/new/nested/guide.md", "vscode-extension/walkthrough/new/nested/guide.md", "internal/explain/new/nested/guide.md"}
		for _, path := range paths {
			for _, pair := range []string{"guard-spec/AC-01", "spec-id/AC-NN"} {
				for _, wrapped := range []bool{false, true} {
					for _, bad := range []bool{true, false} {
						label := fmt.Sprintf("%s/%s/wrapped=%t/bad=%t", path, pair, wrapped, bad)
						t.Run(label, func(t *testing.T) {
							separator := "/"
							if bad {
								separator = " "
							}
							gap := ""
							if wrapped {
								gap = "\n  "
							}
							check(t, path, "t.Run \n ("+gap+strconv.Quote(pair+separator+"brief description")+", func(t *testing.T) {})", 1, bad)
						})
					}
				}
			}
		}
		for _, pair := range []string{"guard-spec/AC-01", "spec-id/AC-NN"} {
			for _, raw := range []bool{false, true} {
				for _, bad := range []bool{true, false} {
					t.Run(fmt.Sprintf("template/%s/raw=%t/bad=%t", pair, raw, bad), func(t *testing.T) {
						separator := "/"
						if bad {
							separator = " "
						}
						body := "t.Run (\n" + strconv.Quote(pair+separator+"brief description") + ", func(t *testing.T) {})"
						literal := strconv.Quote(body)
						if raw {
							literal = "`" + body + "`"
						}
						check(t, "internal/manifest/new/nested/new_templates_extra.go", "package fixture\nconst instruction = "+literal+"\n", 1, bad)
					})
				}
			}
		}
		for _, path := range []string{"CHANGELOG.md", "AGENTS.md", "CLAUDE.md", "docs/archive/new.md", "docs/context/new.md", "docs/nested/CHANGELOG.md", "specs/new.md", "testdata/new.md", "docs/nested/testdata/new.md", "docs/nested/fixtures/new.md", "internal/manifest/new/templates_test.go"} {
			t.Run("excluded/"+path, func(t *testing.T) {
				check(t, path, `t.Run("guard-spec/AC-01 brief description", func(t *testing.T) {})`, 0, false)
			})
		}
		t.Run("typescript and prose", func(t *testing.T) {
			check(t, "docs/new.md", "it(\"guard-spec/AC-01 brief description\", () => {})\nguard-spec/AC-01 brief description", 0, false)
		})
		t.Run("terminal AC", func(t *testing.T) {
			check(t, "docs/new.md", `t.Run("guard-spec/AC-01", func(t *testing.T) {})`, 1, false)
		})
	})
}
