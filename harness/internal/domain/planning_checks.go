package domain

import (
	"crypto/sha256"
	"encoding/hex"
)

func BlueprintCheckSpec() CheckSpec {
	sum := sha256.Sum256([]byte("harness.blueprint:blueprint-v1:bounded-schema-graph-scope-required-evidence-v2"))
	return CheckSpec{ID: "blueprint-schema", Version: "2", Command: "harness.blueprint", Args: []string{}, TimeoutMillis: 1000, Required: true, DefinitionHash: hex.EncodeToString(sum[:])}
}
func FrameCheckSpec() CheckSpec {
	sum := sha256.Sum256([]byte("harness.frame:frame-v1:bounded-planning-input-v1"))
	return CheckSpec{ID: "frame-schema", Version: "1", Command: "harness.frame", Args: []string{}, TimeoutMillis: 1000, Required: true, DefinitionHash: hex.EncodeToString(sum[:])}
}
