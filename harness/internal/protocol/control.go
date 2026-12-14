package protocol

import "slices"

// Both HTTP peers use the same transport route set; actor and payload authority
// are still enforced by the common API service.
func validControlAction(action string) bool {
	return slices.Contains([]string{"retry_remote", "remote_retry_history", "retry_planning", "accept_pr_ready", "merge_pr", "merge_status", "cancel_merge", "observe_merge", "events", "observe_checks", "observe_server_checks", "check_observation", "publish_acceptance", "acceptance_status", "cancel_acceptance", "observe_acceptance", "status", "pause", "cancel_archive", "cancel_discard", "checkpoint", "resume_checkpoint", "publish_checkpoint", "cancel", "answer", "sync", "sync_status", "cancel_sync", "observe_sync", "observe_integration", "observe_pr", "pr_history", "create_pr", "pr_creation_status", "cancel_pr_creation", "observe_pr_creation", "grant_budget", "resume_budget", "resume_skill_review", "retry_cleanup", "retry_recovery", "integrate_local", "integration_status", "cancel_integration", "blueprint_review", "approve_blueprint"}, action)
}
