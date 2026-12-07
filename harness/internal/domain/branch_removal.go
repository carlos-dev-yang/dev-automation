package domain

type BranchRemoval struct {
	Resource    Resource         `json:"resource"`
	ExpectedTip string           `json:"expected_tip"`
	Integration LocalIntegration `json:"integration"`
}
