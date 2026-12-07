package domain

type CandidateCapture struct {
	Run           Run
	Step          Step
	Plan          Plan
	Attempt       Attempt
	Resource      *Resource
	Progress      *Candidate
	Input, Report ArtifactRef
}
