package domain

type RuntimeCleanup struct {
	Resource                  Resource
	Attempt                   Attempt
	Input, Output, Transcript ArtifactRef
}
