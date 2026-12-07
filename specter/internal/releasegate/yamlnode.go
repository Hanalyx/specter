package releasegate

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// The helpers here read yaml.Node trees directly. A typed struct cannot tell
// an absent key from a null, an empty mapping, a scalar or a sequence, and
// spec-release-gate C-02 depends on exactly those differences.

// deref follows alias nodes to the node they name.
func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// docRoot returns the top node of a parsed document, or nil for an empty one.
func docRoot(n *yaml.Node) *yaml.Node {
	n = deref(n)
	if n != nil && n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return nil
		}
		return deref(n.Content[0])
	}
	return n
}

// lookup returns the value of key in mapping m and how many times the key
// occurs. A key that occurs more than once is ambiguous, and callers that
// gate on it report that rather than pick one.
func lookup(m *yaml.Node, key string) (*yaml.Node, int) {
	m = deref(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, 0
	}
	var found *yaml.Node
	count := 0
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := deref(m.Content[i])
		if k != nil && k.Kind == yaml.ScalarNode && k.Value == key {
			found = m.Content[i+1]
			count++
		}
	}
	return found, count
}

// has reports whether mapping m carries key at all, whatever its value.
func has(m *yaml.Node, key string) bool {
	_, n := lookup(m, key)
	return n > 0
}

// scalar returns the value of key when it is a scalar, and false otherwise.
func scalar(m *yaml.Node, key string) (string, bool) {
	v, n := lookup(m, key)
	v = deref(v)
	if n == 0 || v == nil || v.Kind != yaml.ScalarNode || v.Tag == "!!null" {
		return "", false
	}
	return v.Value, true
}

// path walks nested mapping keys and returns the scalar at the end.
func scalarPath(m *yaml.Node, keys ...string) (string, bool) {
	cur := m
	for i, k := range keys {
		if i == len(keys)-1 {
			return scalar(cur, k)
		}
		next, n := lookup(cur, k)
		if n == 0 {
			return "", false
		}
		cur = next
	}
	return "", false
}

// isNull reports whether a resolved node is YAML null.
func isNull(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// effectiveKeyCount counts the keys a mapping really has, expanding merge
// keys (`<<: *anchor`) so that a mapping holding only a merge of an empty
// mapping counts as empty. depth bounds alias cycles.
func effectiveKeyCount(m *yaml.Node, depth int) int {
	m = deref(m)
	if m == nil || m.Kind != yaml.MappingNode || depth > 32 {
		return 0
	}
	count := 0
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := deref(m.Content[i])
		if k != nil && k.Kind == yaml.ScalarNode && (k.Tag == "!!merge" || (k.Value == "<<" && k.Style == 0)) {
			v := deref(m.Content[i+1])
			switch {
			case v == nil:
			case v.Kind == yaml.MappingNode:
				count += effectiveKeyCount(v, depth+1)
			case v.Kind == yaml.SequenceNode:
				for _, item := range v.Content {
					count += effectiveKeyCount(item, depth+1)
				}
			}
			continue
		}
		count++
	}
	return count
}

// stringList reads a scalar or a sequence of scalars, the two shapes a
// workflow `needs` value may take.
func stringList(n *yaml.Node) ([]string, bool) {
	n = deref(n)
	if n == nil {
		return nil, true
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if isNull(n) {
			return nil, true
		}
		return []string{n.Value}, true
	case yaml.SequenceNode:
		var out []string
		for _, item := range n.Content {
			item = deref(item)
			if item == nil || item.Kind != yaml.ScalarNode {
				return nil, false
			}
			out = append(out, item.Value)
		}
		return out, true
	}
	return nil, false
}

// mappingKeys returns the scalar keys of a mapping in document order.
func mappingKeys(m *yaml.Node) []string {
	m = deref(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	var out []string
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := deref(m.Content[i]); k != nil && k.Kind == yaml.ScalarNode {
			out = append(out, k.Value)
		}
	}
	return out
}

// NaturalLess orders strings so that digit runs compare by value. AC-2 sorts
// before AC-10, and zero-padded ids keep their lexical order.
func NaturalLess(a, b string) bool {
	for a != "" && b != "" {
		ad, bd := isDigit(a[0]), isDigit(b[0])
		if ad && bd {
			ai, bi := digitRun(a), digitRun(b)
			an := strings.TrimLeft(a[:ai], "0")
			bn := strings.TrimLeft(b[:bi], "0")
			if len(an) != len(bn) {
				return len(an) < len(bn)
			}
			if an != bn {
				return an < bn
			}
			if ai != bi {
				return ai < bi
			}
			a, b = a[ai:], b[bi:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digitRun(s string) int {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}
