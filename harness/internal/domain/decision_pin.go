package domain

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode/utf8"
)

type DecisionPin struct {
	ProposalID  string `json:"proposal_id,omitempty"`
	ReviewID    string `json:"review_id,omitempty"`
	ID          string `json:"id"`
	Project     string `json:"project"`
	Path        string `json:"path"`
	OID         string `json:"oid"`
	FileHash    string `json:"file_hash,omitempty"`
	SectionHash string `json:"section_hash,omitempty"`
}

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Extract selects the marker and body through the next marker or Markdown heading.
func (p *DecisionPin) Extract(data []byte) (string, error) {
	if !utf8.Valid(data) || p.OID == "" || p.ID == "" {
		return "", ErrInvalidRequest
	}
	lines := strings.Split(string(data), "\n")
	section := ""
	for i, line := range lines {
		if !strings.HasPrefix(line, "<!-- rd-decision ") {
			continue
		}
		j := i + 1
		for j < len(lines) && !strings.HasPrefix(lines[j], "<!-- rd-decision ") && !strings.HasPrefix(lines[j], "#") {
			j++
		}
		raw := strings.TrimRight(strings.Join(lines[i:j], "\n"), "\n")
		h, e := ReadDecision(raw)
		if e != nil {
			return "", e
		}
		if h.ID != p.ID {
			continue
		}
		if section != "" || h.Project != p.Project || h.Source != p.Path {
			return "", ErrConflict
		}
		section = raw
	}
	file, part := Digest(data), Digest([]byte(section))
	if section == "" || p.FileHash != "" && file != p.FileHash || p.SectionHash != "" && part != p.SectionHash {
		return "", ErrConflict
	}
	p.FileHash, p.SectionHash = file, part
	return section, nil
}

type Correction struct {
	ScopeConfirmed bool            `json:"scope_confirmed,omitempty"`
	Sequence       int64           `json:"sequence"`
	ID             string          `json:"id"`
	Revision       int64           `json:"revision"`
	Step           StepID          `json:"step"`
	Details        DecisionDetails `json:"details"`
	Answer         string          `json:"answer"`
}
