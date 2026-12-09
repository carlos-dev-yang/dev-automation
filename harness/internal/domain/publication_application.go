package domain

type PublicationActivationCommand struct {
	CommandID          string `json:"command_id"`
	PublicationID      string `json:"publication_id"`
	ExpectedGeneration int64  `json:"expected_generation"`
	Reason             string `json:"reason"`
}
type PublicationActivation struct {
	Command    PublicationActivationCommand `json:"command"`
	Activation Activation                   `json:"activation"`
}
type PublicationResumeCommand struct {
	CommandID            string `json:"command_id"`
	PublicationID        string `json:"publication_id"`
	RunID                RunID  `json:"run_id"`
	ExpectedRunVersion   int64  `json:"expected_run_version"`
	ActivationGeneration int64  `json:"activation_generation"`
	Reason               string `json:"reason"`
}
type PublicationResume struct {
	Command          PublicationResumeCommand `json:"command"`
	Actor            string                   `json:"actor"`
	PreviousRevision int64                    `json:"previous_revision"`
	Revision         int64                    `json:"revision"`
	RunVersion       int64                    `json:"run_version"`
	CreatedAt        int64                    `json:"created_at"`
}
