package domain

type RuntimeCleanup struct {
	RawOutput                 ArtifactRef
	Check                     *CheckResult
	Resource                  Resource
	Attempt                   Attempt
	Input, Output, Transcript ArtifactRef
}
