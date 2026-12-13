package domain

type ChatDecision struct {
	Action  string `json:"action"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
	Tier    Tier   `json:"tier"`
	Review  Tier   `json:"review"`
	Design  Tier   `json:"design"`
	Risk    string `json:"risk"`
	Size    string `json:"size"`
}
type ChatTurn struct {
	Actor, Project, Source, Parent string
	Original                       ArtifactRef
	Sources                        []TrustSourceRef
	Binding                        ChatBinding
	Call                           Call
	Decision                       ChatDecision
	Status                         string
	Proposal                       *GoalProposal
	Run                            RunID
}
type ChatResponse struct {
	ID       string        `json:"chat_id"`
	Status   string        `json:"status"`
	Decision ChatDecision  `json:"decision"`
	Proposal *GoalProposal `json:"proposal,omitempty"`
	Run      RunID         `json:"run_id,omitempty"`
	Ledger   Ledger        `json:"ledger"`
}
