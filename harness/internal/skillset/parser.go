package skillset

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"go.yaml.in/yaml/v3"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxFileBytes = 1 << 20

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Metadata struct {
	Status       string               `yaml:"status" json:"status"`
	Version      string               `yaml:"version" json:"version"`
	Scopes       []string             `yaml:"scopes" json:"scopes"`
	Roles        []string             `yaml:"roles" json:"roles"`
	Stages       []string             `yaml:"stages" json:"stages"`
	ServiceTypes []string             `yaml:"service_types" json:"service_types"`
	Extra        map[string]yaml.Node `yaml:",inline" json:"-"`
}
type Skill struct {
	Name          string   `yaml:"name" json:"name"`
	Description   string   `yaml:"description" json:"description"`
	License       string   `yaml:"license" json:"license,omitempty"`
	Compatibility string   `yaml:"compatibility" json:"compatibility,omitempty"`
	AllowedTools  []string `yaml:"allowed-tools" json:"allowed_tools,omitempty"`
	Metadata      Metadata `yaml:"metadata" json:"metadata"`
	Body          string   `yaml:"-" json:"body"`
	Hash          string   `yaml:"-" json:"hash"`
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func Parse(name string, raw []byte) (Skill, error) {
	var skill Skill
	if len(raw) > maxFileBytes || !utf8.Valid(raw) || !namePattern.MatchString(name) {
		return skill, domain.ErrInvalidRequest
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return skill, domain.ErrInvalidRequest
	}
	end := strings.Index(content[4:], "\n---\n")
	if end < 0 {
		return skill, domain.ErrInvalidRequest
	}
	end += 4
	header := []byte(content[4:end])
	var node yaml.Node
	if err := yaml.Unmarshal(header, &node); err != nil {
		return skill, errors.Join(domain.ErrInvalidRequest, err)
	}
	if err := validateYAMLNode(&node, 0); err != nil {
		return skill, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(header))
	decoder.KnownFields(true)
	if err := decoder.Decode(&skill); err != nil {
		return skill, errors.Join(domain.ErrInvalidRequest, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return skill, domain.ErrInvalidRequest
	}
	skill.Body = strings.TrimSpace(content[end+5:])
	skill.Hash = hash(raw)
	if skill.Name != name || skill.Description == "" || skill.Metadata.Version == "" || len(skill.Metadata.Scopes) == 0 || skill.Body == "" {
		return Skill{}, domain.ErrInvalidRequest
	}
	if skill.Metadata.Status != "official" && skill.Metadata.Status != "draft" && skill.Metadata.Status != "deprecated" {
		return Skill{}, domain.ErrInvalidRequest
	}
	return skill, nil
}
func validateYAMLNode(node *yaml.Node, depth int) error {
	if depth > 32 || node.Kind == yaml.AliasNode || node.Anchor != "" {
		return domain.ErrInvalidRequest
	}
	if node.Kind == yaml.MappingNode {
		keys := map[string]bool{}
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || keys[key.Value] {
				return domain.ErrInvalidRequest
			}
			keys[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := validateYAMLNode(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}
