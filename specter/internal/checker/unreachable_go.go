// Go reachability projects independent testing records under spec-check C-10/C-23.
package checker

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"unicode"
)

// scanGoFile implements the C-10 contract for Go test files using
// the Go AST. See package doc above for the algorithm.
func scanGoFile(path, content string, strictness string) []CheckDiagnostic {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, content, parser.ParseComments)
	if err != nil {
		// File can't be parsed — fall back to _unknown for every @ac
		// rather than producing a false-positive unreachable_annotation.
		// Use the language-neutral comment scanner since the AST is unusable.
		return emitUnknownForAllAcs(path, content)
	}

	// Pass 1: collect @spec / @ac annotations from comments, with
	// their absolute line numbers from the token.FileSet. Block-comment
	// markers (e.g., `/*\n@ac AC-01\n*/`) get the line of the marker,
	// not the line of `/*`.
	comments := collectAstAnnotations(fset, file)

	// Pass 2: collect every Go test function declaration with its
	// AST node (we need the body later) and its line span.
	funcs := collectAstGoTestFuncs(fset, file)

	// Pass 3: build a comment-to-FuncDecl association via ast.CommentMap.
	// This is what closes the "free-floating @ac above a non-test func"
	// false-positive class — CommentMap respects Go's comment-attachment
	// rules (a CommentGroup belongs to the immediately following decl,
	// not to a decl line-distance away).
	cmap := ast.NewCommentMap(fset, file, file.Comments)
	// Build reverse index: for each test FuncDecl, the set of comment
	// lines its CommentGroups own.
	commentOwner := make(map[int]*astGoTestFunc) // line → test func
	for node, cgs := range cmap {
		fn, ok := node.(*ast.FuncDecl)
		if !ok {
			continue
		}
		var tf *astGoTestFunc
		for i := range funcs {
			if funcs[i].decl == fn {
				tf = &funcs[i]
				break
			}
		}
		if tf == nil {
			// CommentGroup belongs to a non-test FuncDecl (e.g.,
			// helper(), TestMain, or a method with the wrong signature).
			// Mark each comment line as "owned by non-test" so we route
			// to _unknown instead of attributing to the next test.
			for _, cg := range cgs {
				for _, c := range cg.List {
					emitCommentLines(fset, c, func(line int, _ string) {
						commentOwner[line] = nil // explicit non-test owner
					})
				}
			}
			continue
		}
		for _, cg := range cgs {
			for _, c := range cg.List {
				emitCommentLines(fset, c, func(line int, _ string) {
					commentOwner[line] = tf
				})
			}
		}
	}

	// Pass 4: for each @ac, decide reachability.
	var diags []CheckDiagnostic
	for _, ac := range comments.acs {
		specID := comments.activeSpecAt(ac.line)

		// Resolve which test function the @ac belongs to.
		// Priority:
		//   1. CommentMap attributes the @ac to a test FuncDecl → use it.
		//   2. CommentMap attributes the @ac to a non-test decl
		//      (helper, etc.) → _unknown (avoid the false-positive
		//      "attached to next test" trap).
		//   3. The @ac line is INSIDE a test function's body (a comment
		//      inside the body isn't owned by the FuncDecl's CommentGroup;
		//      check line containment).
		//   4. Otherwise → _unknown.
		var fn *astGoTestFunc
		if owner, mapped := commentOwner[ac.line]; mapped {
			if owner == nil {
				// Owned by a non-test decl — route to _unknown.
				diags = append(diags, CheckDiagnostic{
					Kind:     "unreachable_annotation_unknown",
					Severity: "warning",
					Message:  formatUnknownMessage(path, ac.line, ac.id),
				})
				continue
			}
			fn = owner
		} else {
			// Not in CommentMap — check inside-body containment.
			fn = funcs.containing(ac.line)
		}
		if fn == nil || specID == "" {
			diags = append(diags, CheckDiagnostic{
				Kind:     "unreachable_annotation_unknown",
				Severity: "warning",
				Message:  formatUnknownMessage(path, ac.line, ac.id),
			})
			continue
		}

		reach := goRecordVerdict(fn.decl, fset, ac.line, specID, ac.id)
		switch reach {
		case reachable:
			continue
		case ambiguous:
			// Body contains a .Run-shaped call whose first arg is not
			// a string literal (variable, concatenation, struct-field
			// reference). We can't statically determine reachability;
			// emit _unknown rather than a false-positive unreachable.
			diags = append(diags, CheckDiagnostic{
				Kind:     "unreachable_annotation_unknown",
				Severity: "warning",
				Message:  formatUnknownMessage(path, ac.line, ac.id),
			})
		case unreachable:
			sev, suppress := routeSeverity(strictness)
			if suppress {
				continue
			}
			diags = append(diags, CheckDiagnostic{
				Kind:     "unreachable_annotation",
				Severity: sev,
				Message:  formatUnreachableMessage(path, ac.line, ac.id, specID),
			})
		}
	}

	return diags
}

// emitCommentLines walks the lines of an *ast.Comment, calling visit
// for each line with its absolute line number. Block comments
// (`/* ... */`) may span multiple lines; line-comments (`//`) are
// single-line. This is what gets the correct line for an `@ac`
// marker inside a multi-line `/* ... */` block.
func emitCommentLines(fset *token.FileSet, c *ast.Comment, visit func(line int, text string)) {
	start := fset.Position(c.Pos()).Line
	text := c.Text
	switch {
	case strings.HasPrefix(text, "//"):
		visit(start, text)
	case strings.HasPrefix(text, "/*"):
		body := strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		for i, line := range strings.Split(body, "\n") {
			visit(start+i, line)
		}
	}
}

// containing returns the test function whose body line range contains
// the given line (strictly inside the func declaration → end-of-body).
// Returns nil if no test function contains the line.
func (fs astGoTestFuncs) containing(line int) *astGoTestFunc {
	for i := range fs {
		if line >= fs[i].startLine && line <= fs[i].endLine {
			return &fs[i]
		}
	}
	return nil
}

// reachVerdict is the per-(@ac, function) reachability outcome.
type reachVerdict int

const (
	unreachable reachVerdict = iota
	reachable
	// ambiguous means the function contains a subtest-shaped call
	// whose first argument is not a bare string literal. We cannot
	// statically determine whether the runner-visible name will
	// carry spec-id/AC-NN, so we route to _unknown rather than risk
	// a false positive.
	ambiguous
)

// astAnnotations holds @spec and @ac source-comment positions
// collected from a parsed Go file.
type astAnnotations struct {
	specs []specComment
	acs   []acComment
}

// activeSpecAt returns the most-recent @spec id declared at or
// before the given line.
func (a *astAnnotations) activeSpecAt(line int) string {
	var current string
	for _, s := range a.specs {
		if s.line > line {
			break
		}
		current = s.id
	}
	return current
}

// collectAstAnnotations walks the file's CommentGroups and pulls
// out every @spec / @ac marker, paired with the token.FileSet-resolved
// line number. Multi-line block comments (/* ... */) get the line of
// the marker, not the line of the opening /*. Multi-line string
// concerns don't apply: comments are already distinct from string
// literals in the AST.
func collectAstAnnotations(fset *token.FileSet, file *ast.File) astAnnotations {
	var out astAnnotations
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			emitCommentLines(fset, c, func(line int, text string) {
				appendSource(&out.specs, &out.acs, line, text)
			})
		}
	}
	return out
}

// astGoTestFunc captures the AST node and line span of one test
// function declaration.
type astGoTestFunc struct {
	name      string
	decl      *ast.FuncDecl
	startLine int
	endLine   int
}

// astGoTestFuncs is a typed slice with a helper to attach an
// @ac comment to a test function by line position.
type astGoTestFuncs []astGoTestFunc

// collectAstGoTestFuncs returns every Go test function in the file.
// Accepts both regular tests (func TestXxx(t *testing.T)) and
// pointer-receiver method tests (e.g., testify suites: func (s *Suite)
// TestXxx(t *testing.T)). Generic test functions (Go 1.18+) work
// natively because go/ast handles type-parameter lists.
//
// TestMain(*testing.M) is excluded — it's the package test entrypoint,
// not a runtime-visible test function from a coverage perspective.
func collectAstGoTestFuncs(fset *token.FileSet, file *ast.File) astGoTestFuncs {
	var out astGoTestFuncs
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fn.Name.Name

		// Test functions start with "Test" followed by a non-lowercase
		// (uppercase letter or digit per Go convention) OR end-of-name.
		if !strings.HasPrefix(name, "Test") {
			continue
		}
		// Exclude TestMain explicitly — its first parameter is *testing.M.
		if name == "TestMain" {
			continue
		}

		// The first parameter must be *testing.T for Go's `go test`
		// to consider this a test function.
		if fn.Type == nil || fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
			continue
		}
		firstParam := fn.Type.Params.List[0]
		if !isTestingTParam(firstParam) {
			continue
		}

		startLine := fset.Position(fn.Pos()).Line
		endLine := fset.Position(fn.End()).Line
		out = append(out, astGoTestFunc{
			name:      name,
			decl:      fn,
			startLine: startLine,
			endLine:   endLine,
		})
	}
	return out
}

// isTestingTParam reports whether a function parameter has type
// *testing.T (with any identifier name). Recognizes the form
// `name *testing.T` plus `*testing.T` (bare type, no parameter name).
func isTestingTParam(field *ast.Field) bool {
	if field == nil {
		return false
	}
	star, ok := field.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return pkg.Name == "testing" && sel.Sel != nil && sel.Sel.Name == "T"
}

func aggregateGo(r *runnerRecord, spec, ac string) reachVerdict {
	v := r.verdict(spec, ac)
	for _, c := range r.children {
		w := aggregateGo(c, spec, ac)
		if w == reachable {
			return reachable
		}
		if w == ambiguous && v != reachable {
			v = ambiguous
		}
	}
	return v
}
func goRecordVerdict(decl *ast.FuncDecl, fs *token.FileSet, line int, spec, ac string) reachVerdict {
	r := projectGo(decl, fs)
	var owner *runnerRecord
	var find func(*runnerRecord)
	find = func(p *runnerRecord) {
		for _, c := range p.children {
			if line >= c.start && line <= c.end {
				owner = c
				find(c)
			}
		}
	}
	find(r)
	if owner != nil {
		return owner.verdict(spec, ac)
	}
	return aggregateGo(r, spec, ac)
}
func projectGo(decl *ast.FuncDecl, fs *token.FileSet) *runnerRecord {
	root := &runnerRecord{name: decl.Name.Name, goName: true}
	receiver := "t"
	if len(decl.Type.Params.List) > 0 && len(decl.Type.Params.List[0].Names) > 0 {
		receiver = decl.Type.Params.List[0].Names[0].Name
	}
	var walk func(*runnerRecord, ast.Node, string, bool)
	walk = func(r *runnerRecord, n ast.Node, recv string, conditional bool) {
		ast.Inspect(n, func(node ast.Node) bool {
			if node == nil {
				return false
			}
			switch q := node.(type) {
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if node != n {
					walk(r, node, recv, true)
					return false
				}
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				sel, ok := q.Fun.(*ast.SelectorExpr)
				obj := ""
				method := ""
				if ok {
					method = sel.Sel.Name
					if id, yes := sel.X.(*ast.Ident); yes {
						obj = id.Name
					}
				}
				if obj == recv && method == "Run" {
					name, lit := stringLiteralArg(q, 0)
					var cb *ast.FuncLit
					if len(q.Args) == 2 {
						cb, _ = q.Args[1].(*ast.FuncLit)
					}
					if !lit || cb == nil || conditional {
						r.uncertain = true
					}
					if cb == nil {
						return false
					}
					name = strings.Map(func(c rune) rune {
						if unicode.IsSpace(c) {
							return '_'
						}
						return c
					}, name)
					var normalized strings.Builder
					for _, c := range name {
						if unicode.IsPrint(c) {
							normalized.WriteRune(c)
						} else {
							v := strconv.QuoteRune(c)
							normalized.WriteString(v[1 : len(v)-1])
						}
					}
					child := &runnerRecord{name: r.name + "/" + normalized.String(), goName: true, unsupported: r.unsupported || conditional || !lit}
					if fs != nil {
						child.start = fs.Position(cb.Pos()).Line
						child.end = fs.Position(cb.End()).Line
					}
					r.children = append(r.children, child)
					cr := recv
					if len(cb.Type.Params.List) > 0 && len(cb.Type.Params.List[0].Names) > 0 {
						cr = cb.Type.Params.List[0].Names[0].Name
					}
					walk(child, cb.Body, cr, false)
					child.body += "--- PASS: " + child.name + " (0.00s)\n"
					return false
				}
				supported := obj == recv && method == "Log" || obj == "fmt" && (method == "Print" || method == "Println")
				if supported {
					text, lit := stringLiteralArg(q, 0)
					if !lit || len(q.Args) != 1 || conditional {
						r.uncertain = true
						return false
					}
					if method == "Log" {
						r.body += "    source.go:1: " + strings.ReplaceAll(text, "\n", "\n        ") + "\n"
					} else {
						r.body += text
						if method == "Println" {
							r.body += "\n"
						}
					}
					return false
				}
				if obj == "fmt" && method == "Sprintf" {
					return false
				}
				// Other output forms are unknown; ordinary calls only matter with annotation-bearing literals.
				if obj == recv && (method == "Logf" || method == "Logln") || obj == "fmt" && (method == "Printf" || method == "Fprint" || method == "Fprintln" || method == "Fprintf") {
					r.uncertain = true
					return false
				}
				for i := range q.Args {
					if text, ok := stringLiteralArg(q, i); ok && materialLiteral(text, true) {
						r.uncertain = true
					}
				}
				return true
			}
			return true
		})
	}
	if decl.Body != nil {
		walk(root, decl.Body, receiver, false)
	}
	root.body += "--- PASS: " + root.name + " (0.00s)\n"
	return root
}
func stringLiteralArg(call *ast.CallExpr, idx int) (string, bool) {
	if idx >= len(call.Args) {
		return "", false
	}
	lit, ok := call.Args[idx].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}
