package skillset

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Channel controls which skill lifecycle statuses are eligible for delivery.
// Default during testing/internal dogfooding is ChannelDev (includes draft);
// switching to ChannelProd restricts delivery strictly to official skills.
type Channel string

const (
	ChannelDev  Channel = "dev"
	ChannelProd Channel = "prod"
)

// Domain represents a coarse-grained orchestration capability unit.
type Domain string

const (
	DomainDesign Domain = "design"
	DomainDev    Domain = "dev"
	DomainVerify Domain = "verify"
	DomainEvolve Domain = "evolve"
)

// DetailLevel controls how much skill body text is included in a ComposedBundle.
type DetailLevel string

const (
	DetailCompact DetailLevel = "compact"
	DetailFull    DetailLevel = "full"
)

var (
	ErrInvalidDomain        = errors.New("invalid domain (expected design|dev|verify|evolve)")
	ErrInvalidChannel       = errors.New("invalid channel (expected dev|prod)")
	ErrInvalidDetail        = errors.New("invalid detail level (expected compact|full)")
	ErrSkillNotFound        = errors.New("skill not found")
	ErrInvalidReferencePath = errors.New("invalid reference path")
	ErrReferenceNotFound    = errors.New("reference file not found")
)

func NormalizeChannel(raw string) (Channel, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return ChannelDev, nil
	}
	switch Channel(v) {
	case ChannelDev, ChannelProd:
		return Channel(v), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidChannel, raw)
	}
}

func NormalizeDomain(raw string) (Domain, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch Domain(v) {
	case DomainDesign, DomainDev, DomainVerify, DomainEvolve:
		return Domain(v), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidDomain, raw)
	}
}

func NormalizeDetailLevel(raw string) (DetailLevel, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return DetailCompact, nil
	}
	switch DetailLevel(v) {
	case DetailCompact, DetailFull:
		return DetailLevel(v), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidDetail, raw)
	}
}

// ReferenceMeta describes an on-demand reference file under skills/<name>/references/.
type ReferenceMeta struct {
	Skill string `json:"skill"`
	File  string `json:"file"`
	Title string `json:"title"`
}

// Skill is the parsed in-memory representation of a single skills/<name>/SKILL.md file.
type Skill struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Status      string          `json:"status"`
	Version     string          `json:"version"`
	Stages      []string        `json:"stages,omitempty"`
	Scopes      []string        `json:"scopes,omitempty"`
	Roles       []string        `json:"roles,omitempty"`
	Headings    []string        `json:"headings,omitempty"`
	Body        string          `json:"-"`
	CompactBody string          `json:"-"`
	References  []ReferenceMeta `json:"references,omitempty"`
	FilePath    string          `json:"-"`
}

// SkillSummary is a lightweight metadata projection used in Catalog responses.
type SkillSummary struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Status         string   `json:"status"`
	Version        string   `json:"version"`
	Stages         []string `json:"stages,omitempty"`
	Scopes         []string `json:"scopes,omitempty"`
	Roles          []string `json:"roles,omitempty"`
	ReferenceCount int      `json:"reference_count"`
}

// DeliverRequest specifies the context for deterministic skill selection and composition.
type DeliverRequest struct {
	Domain      Domain      `json:"domain"`
	Channel     Channel     `json:"channel,omitempty"`
	Project     string      `json:"project,omitempty"`
	ServiceType string      `json:"service_type,omitempty"`
	Stacks      []string    `json:"stacks,omitempty"`
	Query       string      `json:"query,omitempty"`
	Mode        string      `json:"mode,omitempty"`
	Detail      DetailLevel `json:"detail,omitempty"`
	MaxSkills   int         `json:"max_skills,omitempty"`
}

// ResolvedContext echoes the normalized inputs used to construct a ComposedBundle.
type ResolvedContext struct {
	Project     string   `json:"project,omitempty"`
	ServiceType string   `json:"service_type,omitempty"`
	Stacks      []string `json:"stacks,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	Detail      string   `json:"detail"`
}

// AppliedSkill explains why a skill was selected into a ComposedBundle.
type AppliedSkill struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
	Tier    string `json:"tier"`
	Reason  string `json:"reason"`
	Score   int    `json:"score"`
}

// ExcludedSummary reports deterministic filter counts for observability and debugging.
type ExcludedSummary struct {
	Deprecated    int `json:"deprecated"`
	DraftFiltered int `json:"draft_filtered"`
	ScopeMismatch int `json:"scope_mismatch"`
	StageMismatch int `json:"stage_mismatch"`
}

// ComposedBundle is the structured deliverable returned to CLI/MCP/HTTP callers.
type ComposedBundle struct {
	BundleID            string          `json:"bundle_id"`
	Domain              Domain          `json:"domain"`
	Channel             Channel         `json:"channel"`
	ResolvedContext     ResolvedContext `json:"resolved_context"`
	SkillsApplied       []AppliedSkill  `json:"skills_applied"`
	ComposedMarkdown    string          `json:"composed_markdown"`
	AvailableReferences []ReferenceMeta `json:"available_references,omitempty"`
	ExcludedSummary     ExcludedSummary `json:"excluded_summary"`
	Warnings            []string        `json:"warnings,omitempty"`
	ResolvedAt          time.Time       `json:"resolved_at"`
}

// Catalog summarizes available domains, stacks, projects, and skills for a channel.
type Catalog struct {
	Channel           Channel        `json:"channel"`
	TotalSkills       int            `json:"total_skills"`
	Domains           []Domain       `json:"domains"`
	AvailableStacks   []string       `json:"available_stacks,omitempty"`
	AvailableProjects []string       `json:"available_projects,omitempty"`
	Skills            []SkillSummary `json:"skills"`
	Warnings          []string       `json:"warnings,omitempty"`
}
