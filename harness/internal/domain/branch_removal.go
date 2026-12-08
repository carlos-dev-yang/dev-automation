package domain

type BranchRemoval struct {
	RemoteIntegration *RemoteMergeObservation `json:"remote_integration,omitempty"`
	Resource          Resource                `json:"resource"`
	ExpectedTip       string                  `json:"expected_tip"`
	Integration       LocalIntegration        `json:"integration"`
}
