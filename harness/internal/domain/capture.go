package domain

type CandidateCapture struct {
	Run           Run
	Step          Step
	Plan          Plan
	Attempt       Attempt
	Resource      *Resource
	Input, Report ArtifactRef
}
