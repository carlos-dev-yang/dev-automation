package domain

import "encoding/hex"

const MaxArtifactBytes int64 = 64 << 20

type ArtifactRef struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

func (r ArtifactRef) Valid() bool {
	b, err := hex.DecodeString(r.Hash)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == r.Hash && r.ID == "sha256:"+r.Hash && r.Size >= 0 && r.Size <= MaxArtifactBytes
}

type StagedArtifact struct {
	ID  string
	Ref ArtifactRef
}
