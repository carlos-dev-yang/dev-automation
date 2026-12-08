package domain

import "embed"

//go:embed schemas/*.json
var reportSchemas embed.FS

// ReportSchema supplies versioned output instructions. Kernel validation remains
// authoritative; a provider's schema-constrained output is not evidence of PASS.
func ReportSchema(name string) ([]byte, error) {
	if name != "worker-v2" && name != "evaluation-v2" && name != "plan-v1" {
		return nil, ErrUnsupported
	}
	return reportSchemas.ReadFile("schemas/" + name + ".json")
}

// PlanningArtifactSchema describes the JSON inside plan-v1 artifact.content.
// The native check also enforces trusted identity, scope and graph constraints.
func PlanningArtifactSchema(name string) ([]byte, error) {
	if name != "frame-v1" && name != "blueprint-v1" {
		return nil, ErrUnsupported
	}
	return reportSchemas.ReadFile("schemas/" + name + ".json")
}
