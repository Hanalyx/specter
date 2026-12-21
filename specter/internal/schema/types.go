// Package schema defines the canonical types for SDD micro-specs.
//
// @spec spec-parse
package schema

// SpecDocument is the top-level YAML structure (the "spec:" wrapper).
type SpecDocument struct {
	Spec SpecAST `yaml:"spec" json:"spec"`
}

// SpecAST is the validated, typed representation of a .spec.yaml file.
type SpecAST struct {
	IDLine            int    `yaml:"-" json:"-"` // One-based YAML id key line, when parsed from source.
	ID                string `yaml:"id" json:"id"`
	Version           string `yaml:"version" json:"version"`
	Title             string `yaml:"title,omitempty" json:"title,omitempty"`
	Status            string `yaml:"status" json:"status"`
	Tier              int    `yaml:"tier" json:"tier"`
	CoverageThreshold int    `yaml:"coverage_threshold,omitempty" json:"coverage_threshold,omitempty"`
	// CoverageThresholdSet records whether the document declared
	// coverage_threshold at all. A declared 0 and an absent field are
	// different inputs (spec-coverage C-36) and an int cannot tell them
	// apart. Populated by the parser from the raw document; never read from
	// YAML or JSON, so it does not widen the schema.
	CoverageThresholdSet bool                  `yaml:"-" json:"-"`
	Context              SpecContext           `yaml:"context" json:"context"`
	Objective            SpecObjective         `yaml:"objective" json:"objective"`
	Constraints          []Constraint          `yaml:"constraints" json:"constraints"`
	AcceptanceCriteria   []AcceptanceCriterion `yaml:"acceptance_criteria" json:"acceptance_criteria"`
	DependsOn            []DependencyRef       `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	Environment          *SpecEnvironment      `yaml:"environment,omitempty" json:"environment,omitempty"`
	Tags                 []string              `yaml:"tags,omitempty" json:"tags,omitempty"`
	Changelog            []ChangelogEntry      `yaml:"changelog,omitempty" json:"changelog,omitempty"`
	GeneratedFrom        *GeneratedFrom        `yaml:"generated_from,omitempty" json:"generated_from,omitempty"`
}

type SpecContext struct {
	System           string   `yaml:"system" json:"system"`
	Feature          string   `yaml:"feature,omitempty" json:"feature,omitempty"`
	Description      string   `yaml:"description,omitempty" json:"description,omitempty"`
	Dependencies     []string `yaml:"dependencies,omitempty" json:"dependencies,omitempty"`
	ExistingPatterns string   `yaml:"existing_patterns,omitempty" json:"existing_patterns,omitempty"`
	RelatedSpecs     []string `yaml:"related_specs,omitempty" json:"related_specs,omitempty"`
	Assumptions      []string `yaml:"assumptions,omitempty" json:"assumptions,omitempty"`
}

type SpecObjective struct {
	Summary string     `yaml:"summary" json:"summary"`
	Scope   *SpecScope `yaml:"scope,omitempty" json:"scope,omitempty"`
}

type SpecScope struct {
	Includes []string `yaml:"includes,omitempty" json:"includes,omitempty"`
	Excludes []string `yaml:"excludes,omitempty" json:"excludes,omitempty"`
}

type ConstraintValidation struct {
	Field string      `yaml:"field" json:"field"`
	Rule  string      `yaml:"rule" json:"rule"`
	Value interface{} `yaml:"value" json:"value"`
}

type ExampleTarget struct {
	Source string `yaml:"source" json:"source"`
	Key    string `yaml:"key" json:"key"`
}

type IntegerComparison struct {
	Target    ExampleTarget `yaml:"target" json:"target"`
	Type      string        `yaml:"type" json:"type"`
	Minimum   *int64        `yaml:"minimum,omitempty" json:"minimum,omitempty"`
	Maximum   *int64        `yaml:"maximum,omitempty" json:"maximum,omitempty"`
	AppliesTo string        `yaml:"applies_to,omitempty" json:"applies_to,omitempty"`
}

type Constraint struct {
	IDLine               int                   `yaml:"-" json:"-"`
	Comparison           *IntegerComparison    `yaml:"comparison,omitempty" json:"comparison,omitempty"`
	ID                   string                `yaml:"id" json:"id"`
	Description          string                `yaml:"description" json:"description"`
	Type                 string                `yaml:"type,omitempty" json:"type,omitempty"`
	Enforcement          string                `yaml:"enforcement,omitempty" json:"enforcement,omitempty"`
	Validation           *ConstraintValidation `yaml:"validation,omitempty" json:"validation,omitempty"`
	EvidenceRequired     *bool                 `yaml:"evidence_required,omitempty" json:"evidence_required,omitempty"`
	EvidenceWaiverReason string                `yaml:"evidence_waiver_reason,omitempty" json:"evidence_waiver_reason,omitempty"`
}

type ErrorCase struct {
	Condition        string `yaml:"condition" json:"condition"`
	ExpectedBehavior string `yaml:"expected_behavior" json:"expected_behavior"`
}

type AcceptanceCriterion struct {
	Outcome               string                 `yaml:"outcome,omitempty" json:"outcome,omitempty"`
	ComparisonLines       map[string]int         `yaml:"-" json:"-"`
	IDLine                int                    `yaml:"-" json:"-"` // One-based YAML id key line, when parsed from source.
	ID                    string                 `yaml:"id" json:"id"`
	Description           string                 `yaml:"description" json:"description"`
	Inputs                map[string]interface{} `yaml:"inputs,omitempty" json:"inputs,omitempty"`
	ExpectedOutput        map[string]interface{} `yaml:"expected_output,omitempty" json:"expected_output,omitempty"`
	ErrorCases            []ErrorCase            `yaml:"error_cases,omitempty" json:"error_cases,omitempty"`
	ReferencesConstraints []string               `yaml:"references_constraints,omitempty" json:"references_constraints,omitempty"`
	Gap                   bool                   `yaml:"gap,omitempty" json:"gap,omitempty"`
	Priority              string                 `yaml:"priority,omitempty" json:"priority,omitempty"`
	Notes                 string                 `yaml:"notes,omitempty" json:"notes,omitempty"`
	ApprovalGate          bool                   `yaml:"approval_gate,omitempty" json:"approval_gate,omitempty"`
	ApprovalDate          string                 `yaml:"approval_date,omitempty" json:"approval_date,omitempty"`
}

type DependencyRef struct {
	SpecID       string `yaml:"spec_id" json:"spec_id"`
	VersionRange string `yaml:"version_range,omitempty" json:"version_range,omitempty"`
	Relationship string `yaml:"relationship,omitempty" json:"relationship,omitempty"`
}

type ChangelogChange struct {
	Type    string `yaml:"type" json:"type"`
	Section string `yaml:"section,omitempty" json:"section,omitempty"`
	Detail  string `yaml:"detail" json:"detail"`
}

type ChangelogEntry struct {
	Version     string            `yaml:"version" json:"version"`
	Date        string            `yaml:"date" json:"date"`
	Author      string            `yaml:"author,omitempty" json:"author,omitempty"`
	Type        string            `yaml:"type,omitempty" json:"type,omitempty"`
	Description string            `yaml:"description" json:"description"`
	Changes     []ChangelogChange `yaml:"changes,omitempty" json:"changes,omitempty"`
}

type SpecEnvironment struct {
	RequiredVars      []string `yaml:"required_vars,omitempty" json:"required_vars,omitempty"`
	DeploymentTargets []string `yaml:"deployment_targets,omitempty" json:"deployment_targets,omitempty"`
}

type GeneratedFrom struct {
	SourceFile     string   `yaml:"source_file,omitempty" json:"source_file,omitempty"`
	TestFiles      []string `yaml:"test_files,omitempty" json:"test_files,omitempty"`
	ExtractionDate string   `yaml:"extraction_date,omitempty" json:"extraction_date,omitempty"`
}

// EffectiveEnforcement resolves an omitted constraint severity for this tier.
func EffectiveEnforcement(value string, tier int) string {
	if value != "" {
		return value
	}
	switch tier {
	case 1:
		return EnforcementError
	case 3:
		return EnforcementInfo
	default:
		return EnforcementWarning
	}
}
