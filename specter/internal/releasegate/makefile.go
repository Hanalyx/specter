package releasegate

import (
	"fmt"
	"regexp"
	"strings"
)

// makeRule is one rule line of a Makefile.
//
// conditional is set when the line sits inside an ifeq, ifneq, ifdef or
// ifndef block, in any branch.
type makeRule struct {
	line        int
	targets     []string
	prereqs     []string
	recipe      []makeRecipeLine
	conditional bool
}

type makeRecipeLine struct {
	line        int
	text        string
	conditional bool
}

// makeAssign is one variable assignment, global or target-specific.
type makeAssign struct {
	line        int
	name        string
	op          string
	value       string
	conditional bool
}

// makeDirective is a directive line such as `export MAKEFLAGS`, kept so a
// conditional one is visible.
type makeDirective struct {
	line        int
	text        string
	conditional bool
}

type makefile struct {
	rules      []*makeRule
	assigns    []makeAssign
	directives []makeDirective
	// recipePrefix records a .RECIPEPREFIX assignment, which changes what a
	// recipe line is and so defeats this reading of the file.
	recipePrefix bool
}

var (
	assignRe = regexp.MustCompile(`^((?:(?:override|export|private)\s+)*)([^\s:#=]+)\s*(:::=|::=|:=|\+=|\?=|!=|=)(.*)$`)
	// maskedEndRe is C-07's list of recipe endings that discard a failure.
	maskedEndRe = regexp.MustCompile(`(\|\|\s*(true|:)|;\s*true)\s*$`)
)

// parseMakefile reads the rule and assignment structure of a Makefile the
// way GNU make does for the forms C-07 names: backslash continuations are
// joined, comments are dropped outside recipes, prerequisites accumulate
// across every rule line of a target, and a tab-led line belongs to the most
// recent rule. Conditionals are not evaluated: each line records whether it
// sits inside a conditional block, and checkMakefile rejects the lines C-07
// cares about there. `define` bodies are skipped. It does not expand
// variables.
func parseMakefile(data string) *makefile {
	mf := &makefile{}
	var current *makeRule
	inDefine := 0
	condDepth := 0

	physical := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	for i := 0; i < len(physical); i++ {
		start := i + 1
		logical := physical[i]
		for endsWithContinuation(logical) && i+1 < len(physical) {
			i++
			logical = logical[:len(logical)-1] + " " + strings.TrimLeft(physical[i], " \t")
		}

		trimmed := strings.TrimSpace(logical)
		if inDefine > 0 {
			switch {
			case strings.HasPrefix(trimmed, "endef"):
				inDefine--
			case isDefine(trimmed):
				inDefine++
			}
			continue
		}

		if strings.HasPrefix(logical, "\t") {
			if current != nil {
				current.recipe = append(current.recipe, makeRecipeLine{line: start, text: logical[1:], conditional: condDepth > 0})
			}
			continue
		}

		text := strings.TrimSpace(stripComment(logical))
		if text == "" {
			continue
		}
		if isDefine(text) {
			inDefine++
			current = nil
			continue
		}
		if word := firstWord(text); isConditionalOpen(word) {
			condDepth++
			continue
		} else if word == "endif" {
			if condDepth > 0 {
				condDepth--
			}
			continue
		} else if word == "else" {
			continue
		}
		if isDirective(text) {
			mf.directives = append(mf.directives, makeDirective{line: start, text: text, conditional: condDepth > 0})
			continue
		}

		if m := assignRe.FindStringSubmatch(text); m != nil {
			mf.addAssign(start, m[2], m[3], m[4], condDepth > 0)
			current = nil
			continue
		}

		colon := ruleColon(text)
		if colon < 0 {
			current = nil
			continue
		}
		targets := strings.Fields(text[:colon])
		rest := strings.TrimLeft(text[colon:], ":")
		rest = strings.TrimPrefix(rest, "&")

		// A target-specific assignment such as `prerelease: MAKEFLAGS += -i`.
		if m := assignRe.FindStringSubmatch(strings.TrimSpace(rest)); m != nil && !strings.Contains(strings.SplitN(rest, "=", 2)[0], ";") {
			mf.addAssign(start, m[2], m[3], m[4], condDepth > 0)
			current = nil
			continue
		}

		rule := &makeRule{line: start, targets: targets, conditional: condDepth > 0}
		prereqPart := rest
		if semi := strings.Index(rest, ";"); semi >= 0 {
			prereqPart = rest[:semi]
			rule.recipe = append(rule.recipe, makeRecipeLine{line: start, text: rest[semi+1:], conditional: condDepth > 0})
		}
		for _, p := range strings.Fields(prereqPart) {
			if p != "|" {
				rule.prereqs = append(rule.prereqs, p)
			}
		}
		mf.rules = append(mf.rules, rule)
		current = rule
	}
	return mf
}

func (mf *makefile) addAssign(line int, name, op, value string, conditional bool) {
	mf.assigns = append(mf.assigns, makeAssign{line: line, name: name, op: op, value: strings.TrimSpace(value), conditional: conditional})
	if name == ".RECIPEPREFIX" {
		mf.recipePrefix = true
	}
}

func endsWithContinuation(s string) bool {
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

// stripComment removes a `#` comment that is not escaped as `\#`.
func stripComment(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && (i == 0 || s[i-1] != '\\') {
			return s[:i]
		}
	}
	return s
}

func isDefine(s string) bool {
	f := strings.Fields(s)
	for len(f) > 0 && (f[0] == "override" || f[0] == "export" || f[0] == "private") {
		f = f[1:]
	}
	return len(f) > 0 && f[0] == "define"
}

func isDirective(s string) bool {
	f := strings.Fields(s)
	if len(f) == 0 {
		return false
	}
	switch f[0] {
	case "include", "-include", "sinclude", "vpath", "unexport":
		return true
	case "export":
		// `export VAR` and a bare `export`; `export VAR = x` is an assignment
		// and is matched before this point.
		return !strings.ContainsAny(s, "=:")
	}
	return false
}

func firstWord(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func isConditionalOpen(word string) bool {
	switch word {
	case "ifeq", "ifneq", "ifdef", "ifndef":
		return true
	}
	return false
}

// ruleColon returns the index of the colon that separates targets from
// prerequisites, or -1. Colons inside $(...) are not separators.
func ruleColon(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '{':
			if i > 0 && s[i-1] == '$' {
				depth++
			}
		case ')', '}':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// ignoresErrors reports whether a MAKEFLAGS value turns on -i. MAKEFLAGS may
// carry the flag as `-i`, inside a cluster such as `-ki`, as
// `--ignore-errors`, or as a first word of bare flag letters.
func ignoresErrors(value string) bool {
	words := strings.Fields(value)
	for i, w := range words {
		switch {
		case w == "--ignore-errors":
			return true
		case strings.HasPrefix(w, "--"):
		case strings.HasPrefix(w, "-"):
			if isFlagCluster(w[1:]) && strings.Contains(w[1:], "i") {
				return true
			}
		case i == 0 && !strings.ContainsAny(w, "=$") && isFlagCluster(w) && strings.Contains(w, "i"):
			return true
		}
	}
	return false
}

func isFlagCluster(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// checkMakefile applies C-07's Makefile rules.
func checkMakefile(data string) []string {
	mf := parseMakefile(data)
	var violations []string

	if mf.recipePrefix {
		violations = append(violations, "sets .RECIPEPREFIX, so recipe lines cannot be read structurally")
	}

	var prereqs []string
	var gateRules []*makeRule
	for _, r := range mf.rules {
		for _, t := range r.targets {
			// C-07 accepts these rules only outside conditionals. Make is not
			// evaluated here, so a rule in any branch could be one that never
			// applies. Such a rule neither satisfies the prerequisite nor
			// counts as the gate's recipe.
			if r.conditional && (t == "prerelease" || t == "release-gate" || t == ".IGNORE") {
				violations = append(violations, fmt.Sprintf("line %d: a %s rule inside a conditional block", r.line, t))
				if t != ".IGNORE" {
					continue
				}
			}
			switch t {
			case ".IGNORE":
				if len(r.prereqs) == 0 {
					violations = append(violations, fmt.Sprintf("line %d: a bare .IGNORE target ignores errors in every recipe", r.line))
				} else {
					violations = append(violations, fmt.Sprintf("line %d: .IGNORE target (%s) ignores recipe errors", r.line, strings.Join(r.prereqs, " ")))
				}
			case "prerelease":
				prereqs = append(prereqs, r.prereqs...)
			case "release-gate":
				gateRules = append(gateRules, r)
			}
		}
	}

	for _, d := range mf.directives {
		if d.conditional && strings.Contains(d.text, "MAKEFLAGS") {
			violations = append(violations, fmt.Sprintf("line %d: a MAKEFLAGS line inside a conditional block", d.line))
		}
	}
	for _, a := range mf.assigns {
		if a.name == "MAKEFLAGS" && a.conditional {
			violations = append(violations, fmt.Sprintf("line %d: a MAKEFLAGS line inside a conditional block", a.line))
		}
		if a.name == "MAKEFLAGS" && a.op != "?=" && ignoresErrors(a.value) {
			violations = append(violations, fmt.Sprintf("line %d: MAKEFLAGS %s %s turns on --ignore-errors", a.line, a.op, a.value))
		}
	}

	if !contains(prereqs, "release-gate") {
		violations = append(violations, "release-gate is not a prerequisite of prerelease")
	}
	if len(gateRules) == 0 {
		violations = append(violations, "no release-gate rule")
	}
	recipeLines := 0
	for _, r := range gateRules {
		for _, rl := range r.recipe {
			text := strings.TrimSpace(rl.text)
			if text == "" {
				continue
			}
			recipeLines++
			if rl.conditional {
				violations = append(violations, fmt.Sprintf("line %d: a release-gate recipe line inside a conditional block", rl.line))
			}
			prefix := strings.TrimLeft(rl.text, " \t")
			lead := prefix[:len(prefix)-len(strings.TrimLeft(prefix, "@+- \t"))]
			if strings.Contains(lead, "-") {
				violations = append(violations, fmt.Sprintf("line %d: release-gate recipe line starts with `-`, which ignores its failure", rl.line))
			}
			if maskedEndRe.MatchString(text) {
				violations = append(violations, fmt.Sprintf("line %d: release-gate recipe line ends in a form that discards its exit code", rl.line))
			}
		}
	}
	if len(gateRules) > 0 && recipeLines == 0 {
		violations = append(violations, "the release-gate rule has no recipe")
	}
	return violations
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
