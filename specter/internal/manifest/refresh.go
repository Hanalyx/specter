package manifest

import (
	"bytes"
	"fmt"
	"sort"

	"gopkg.in/yaml.v3"
)

// RefreshDiff describes the change that `specter init --refresh` would apply
// to `domains.default.specs`.
type RefreshDiff struct {
	Added   []string // discovered on disk, not previously in domains.default.specs
	Removed []string // previously in domains.default.specs, no longer discoverable
}

// RefreshManifestDomains computes the non-destructive update that `specter
// init --refresh` applies. Given an existing manifest and the set of spec
// IDs currently discoverable on disk, it returns (modified manifest, diff)
// where:
//
//   - `domains.default.specs` is replaced with the deduplicated union of
//     (existing default.specs ∩ discovered) + (discovered not claimed by
//     any non-default domain).
//   - Every other field of the manifest is preserved — including custom
//     domains (anything under `domains.*` that isn't `default`), settings,
//     registry entries, tier overrides, system metadata.
//   - Specs that are in a non-default domain are NOT added to default
//     even if they were discovered on disk. A spec belongs to one domain.
//
// Pure: does not mutate the input manifest. Returns a copy with the
// updated default-domain specs list, plus a diff describing the change.
func RefreshManifestDomains(existing *Manifest, discoveredIDs []string) (*Manifest, RefreshDiff) {
	// Dedupe + index discovered IDs.
	discovered := make(map[string]bool, len(discoveredIDs))
	for _, id := range discoveredIDs {
		discovered[id] = true
	}

	// Collect IDs claimed by non-default domains so we don't migrate them.
	claimedByCustom := make(map[string]bool)
	existingDefault := []string{}
	for domainName, cfg := range existing.Domains {
		if domainName == "default" {
			existingDefault = append(existingDefault, cfg.Specs...)
			continue
		}
		for _, id := range cfg.Specs {
			claimedByCustom[id] = true
		}
	}

	// Compute the new default list: every discovered ID that isn't in a
	// custom domain. Sorted for stability.
	newDefault := make([]string, 0, len(discovered))
	for id := range discovered {
		if !claimedByCustom[id] {
			newDefault = append(newDefault, id)
		}
	}
	sort.Strings(newDefault)

	// Compute diff against the pre-existing default list.
	existingDefaultSet := make(map[string]bool, len(existingDefault))
	for _, id := range existingDefault {
		existingDefaultSet[id] = true
	}
	newDefaultSet := make(map[string]bool, len(newDefault))
	for _, id := range newDefault {
		newDefaultSet[id] = true
	}

	var diff RefreshDiff
	for _, id := range newDefault {
		if !existingDefaultSet[id] {
			diff.Added = append(diff.Added, id)
		}
	}
	for _, id := range existingDefault {
		if !newDefaultSet[id] {
			diff.Removed = append(diff.Removed, id)
		}
	}
	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)

	// Build a copy of the manifest with only the default-domain specs
	// changed.
	out := *existing // shallow copy of top-level
	out.Domains = make(map[string]DomainConfig, len(existing.Domains))
	for name, cfg := range existing.Domains {
		if name == "default" {
			cfg.Specs = newDefault
		}
		out.Domains[name] = cfg
	}
	// If there was no `default` domain at all, create one. The scaffolder
	// (C-16) already enforces `domains:` always has a default; this guard
	// is for pre-existing manifests written by other tools.
	if _, ok := out.Domains["default"]; !ok {
		// C-39: do not copy system.tier into the synthesized domain.
		out.Domains["default"] = DomainConfig{
			Description: "Default domain",
			Specs:       newDefault,
		}
	}

	return &out, diff
}

// RewriteDefaultSpecs returns the manifest text with only the value of
// `domains.default.specs` replaced by defaultSpecs, written as a block list.
// It edits the YAML node tree of the original text rather than serializing
// the parsed Manifest, so every other key keeps the value the file declares,
// even a zero, and a default applied at parse time is never written back
// (C-17). Comments and key order in the rest of the file are kept. When the
// file declares no `domains` mapping or no `default` domain, one is added
// with the same description the scaffolder uses. Pure: text in, text out.
func RewriteDefaultSpecs(original []byte, defaultSpecs []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(original, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode {
		doc = yaml.Node{Kind: yaml.DocumentNode}
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{newMappingNode()}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("specter.yaml: top level is not a mapping")
	}
	if path := sharedDefaultPath(root); path != "" {
		return nil, fmt.Errorf("specter.yaml: %s uses a YAML anchor or alias", path)
	}

	domains := ensureMappingValue(root, "domains")
	if domains == nil {
		return nil, fmt.Errorf("specter.yaml: domains is not a mapping")
	}
	def := mappingValue(domains, "default")
	if def == nil || isNullNode(def) {
		created := newMappingNode()
		setMappingValue(created, "description", newStringNode("Default domain"))
		setMappingValue(domains, "default", created)
		def = created
	}
	if def.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("specter.yaml: domains.default is not a mapping")
	}

	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, id := range defaultSpecs {
		list.Content = append(list.Content, newStringNode(id))
	}
	setMappingValue(def, "specs", list)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	// Match the four-space indentation that init writes.
	enc.SetIndent(4)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SharedDefaultPath reports the first of `domains`, `domains.default` and
// `domains.default.specs` that carries a YAML anchor or is an alias, or ""
// when none does (C-17). Refresh refuses such a file: editing a shared node
// changes every domain that aliases it, and replacing an anchored list
// leaves its aliases pointing at nothing. Anchors elsewhere in the file do
// not matter. A file that does not parse as YAML returns "" and the error.
// Pure.
func SharedDefaultPath(original []byte) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(original, &doc); err != nil {
		return "", err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", nil
	}
	return sharedDefaultPath(doc.Content[0]), nil
}

func sharedDefaultPath(root *yaml.Node) string {
	shared := func(n *yaml.Node) bool {
		return n.Anchor != "" || n.Kind == yaml.AliasNode
	}
	domains := mappingValue(root, "domains")
	if domains == nil {
		return ""
	}
	if shared(domains) {
		return "domains"
	}
	if domains.Kind != yaml.MappingNode {
		return ""
	}
	def := mappingValue(domains, "default")
	if def == nil {
		return ""
	}
	if shared(def) {
		return "domains.default"
	}
	if def.Kind != yaml.MappingNode {
		return ""
	}
	if specs := mappingValue(def, "specs"); specs != nil && shared(specs) {
		return "domains.default.specs"
	}
	return ""
}

// mappingValue returns the value node for key in a mapping node, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// setMappingValue replaces the value for key, keeping the key's position and
// comments, or appends the pair when the key is absent.
func setMappingValue(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, newStringNode(key), value)
}

// ensureMappingValue returns the mapping stored under key, adding an empty
// one when the key is absent or null. It returns nil when the key holds a
// value of another kind.
func ensureMappingValue(m *yaml.Node, key string) *yaml.Node {
	v := mappingValue(m, key)
	if v == nil || isNullNode(v) {
		created := newMappingNode()
		setMappingValue(m, key, created)
		return created
	}
	if v.Kind != yaml.MappingNode {
		return nil
	}
	return v
}

func isNullNode(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func newMappingNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

func newStringNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}
