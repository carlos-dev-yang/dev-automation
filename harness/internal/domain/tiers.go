package domain

import (
	"slices"
	"strings"
)

type Tier string

const Light Tier = "CHAT.LIGHT"

type Profile struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}
type TierPolicy struct {
	Version  string    `json:"version"`
	Provider string    `json:"provider"`
	CLI      string    `json:"cli_version"`
	Tiers    TierTable `json:"tiers"`
	Revoked  []string  `json:"revoked_versions,omitempty"`
}
type ChatBinding struct {
	ID      string `json:"id"`
	Root    string `json:"root"`
	Version string `json:"version"`
	Tier    Tier   `json:"tier"`
	Review  Tier   `json:"review"`
	Design  Tier   `json:"design"`
}

func (t Tier) Family() string { family, _, _ := strings.Cut(string(t), "."); return family }
func (t Tier) Grade() string {
	_, level, _ := strings.Cut(string(t), ".")
	return map[string]string{"LIGHT": "lean", "STANDARD": "standard", "DEEP": "deep"}[level]
}
func (p TierPolicy) Valid() bool {
	if !scopeName.MatchString(p.Version) || p.Provider != "codex" || p.CLI == "" || p.Tiers[Light].Model == "" || slices.Contains(p.Revoked, p.Version) {
		return false
	}
	for k, v := range p.Tiers {
		if (k != Light && !slices.Contains([]string{"READ", "ANALYSIS", "DESIGN", "WORK", "REVIEW"}, k.Family())) || k.Grade() == "" || v.Model == "" || v.Effort == "" {
			return false
		}
	}
	return true
}
func (p TierPolicy) Supported(c ExecutorCapability) error {
	if !p.Valid() || c.Version != p.CLI {
		return ErrUnsupported
	}
	for _, v := range p.Tiers {
		if !slices.Contains(c.Models, v.Model) || !slices.Contains(c.Efforts, v.Effort) {
			return ErrUnsupported
		}
	}
	return nil
}
func (b ChatBinding) For(mode string) Tier {
	switch mode {
	case "evaluate":
		if b.Review.Family() == "REVIEW" {
			return b.Review
		}
	case "plan":
		if b.Design.Family() == "DESIGN" {
			return b.Design
		}
	case "inquiry":
		if b.Tier.Family() == "READ" || b.Tier.Family() == "ANALYSIS" {
			return b.Tier
		}
	case "work":
		if b.Tier.Family() == "WORK" {
			return b.Tier
		}
	}
	return ""
}
func (p TierPolicy) Assign(w WorkflowSettings, b *ChatBinding) (WorkflowSettings, error) {
	if b == nil {
		return w, nil
	}
	if b.Version != p.Version {
		return w, ErrConflict
	}
	w.Roles = slices.Clone(w.Roles)
	for i, r := range w.Roles {
		v, ok := p.Tiers[b.For(r.Mode)]
		if !ok || r.Adapter != "local" && r.Adapter != "" {
			return w, ErrUnsupported
		}
		w.Roles[i].Model = v.Model
		w.Roles[i].Effort = v.Effort
	}
	return w, nil
}

// TierTable keeps role identifiers as values so object members retain strict snake_case.
type TierTable map[Tier]Profile
type assignment struct {
	Tier    Tier    `json:"tier"`
	Profile Profile `json:"profile"`
}

func (m TierTable) MarshalJSON() ([]byte, error) {
	var keys []Tier
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	rows := make([]assignment, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, assignment{k, m[k]})
	}
	return EncodeStrict(rows)
}
func (m *TierTable) UnmarshalJSON(raw []byte) error {
	var rows []assignment
	if err := DecodeStrict(raw, &rows); err != nil {
		return err
	}
	table := TierTable{}
	for _, r := range rows {
		if _, exists := table[r.Tier]; exists {
			return ErrInvalidRequest
		}
		table[r.Tier] = r.Profile
	}
	*m = table
	return nil
}
