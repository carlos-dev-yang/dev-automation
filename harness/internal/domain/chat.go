package domain

const MaxChatTurns = 16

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
	Actor    string           `json:"actor"`
	Project  string           `json:"project"`
	Source   string           `json:"source"`
	Parent   string           `json:"parent"`
	Original ArtifactRef      `json:"original"`
	Sources  []TrustSourceRef `json:"sources"`
	Binding  ChatBinding      `json:"binding"`
	Call     Call             `json:"call"`
	Decision ChatDecision     `json:"decision"`
	Status   string           `json:"status"`
	Proposal *GoalProposal    `json:"proposal"`
	Run      RunID            `json:"run"`
}
type ChatResponse struct {
	ID       string        `json:"chat_id"`
	Status   string        `json:"status"`
	Decision ChatDecision  `json:"decision"`
	Proposal *GoalProposal `json:"proposal,omitempty"`
	Run      RunID         `json:"run_id,omitempty"`
	Ledger   Ledger        `json:"ledger"`
}
