package domain

type RuntimeCleanup struct {
	Check                     *CheckResult
	Resource                  Resource
	Attempt                   Attempt
	Input, Output, Transcript ArtifactRef
}
