// @spec spec-sync
package checker

import (
	"fmt"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"github.com/Hanalyx/specter/internal/annotation"
)

// GoSubtests binds each source link to literal named registrations within its
// own Go test function. A runtime event is still required for every returned name.
func GoSubtests(path, source, specID, acID string) ([]string, error) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, path, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	annotations := collectAstAnnotations(fs, file)
	funcs := collectAstGoTestFuncs(fs, file)
	want := annotation.Pair{specID, acID}
	names := map[string]bool{}
	for _, marker := range annotations.acs {
		if marker.id != acID || annotations.activeSpecAt(marker.line) != specID {
			continue
		}
		var owner *astGoTestFunc
		for i := range funcs {
			fn := &funcs[i]
			first := fn.startLine
			if fn.decl.Doc != nil {
				first = fs.Position(fn.decl.Doc.Pos()).Line
			}
			if first <= marker.line && marker.line <= fn.endLine {
				owner = fn
				break
			}
		}
		if owner == nil {
			return nil, fmt.Errorf("%s:%d: annotation has no supported Go test", path, marker.line)
		}
		root := projectGo(owner.decl, fs)
		search := root
		for {
			child := slices.IndexFunc(search.children, func(c *runnerRecord) bool { return c.start <= marker.line && marker.line <= c.end })
			if child < 0 {
				break
			}
			search = search.children[child]
		}
		var matches []string
		if err := collectSelectedSubtests(search, want, &matches); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, marker.line, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("%s:%d: no literal Go subtest name matches %s:%s", path, marker.line, specID, acID)
		}
		slices.Sort(matches)
		for i, name := range matches {
			if i > 0 && name == matches[i-1] {
				return nil, fmt.Errorf("%s:%d: duplicate Go subtest name %s", path, marker.line, name)
			}
			names[name] = true
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s: no supported Go annotation for %s:%s", path, specID, acID)
	}
	var out []string
	for name := range names {
		out = append(out, name)
	}
	slices.Sort(out)
	return out, nil
}
func collectSelectedSubtests(record *runnerRecord, want annotation.Pair, names *[]string) error {
	pairs := annotation.GoName(record.name).Pairs
	if len(pairs) > 0 && pairs[0] == want {
		if record.unsupported || strings.Contains(record.name, "//") || strings.HasSuffix(record.name, "/") {
			return fmt.Errorf("ambiguous Go registration %q", record.name)
		}
		*names = append(*names, record.name)
		return nil
	}
	if record.unknownGoRegistration {
		return fmt.Errorf("cannot enumerate dynamic Go registrations in %s", record.name)
	}
	for _, child := range record.children {
		if err := collectSelectedSubtests(child, want, names); err != nil {
			return err
		}
	}
	return nil
}
