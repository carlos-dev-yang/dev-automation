package capability

import (
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

// routeGuideIntent deterministically chooses the internal stage/domain when external callers
// use the narrow `guide` door without specifying an explicit stage.
func routeGuideIntent(stage, mode, intent string) (skillset.Domain, string, error) {
	st := strings.ToLower(strings.TrimSpace(stage))
	if st != "" && st != "auto" {
		d, err := skillset.NormalizeDomain(st)
		if err != nil {
			return "", "", err
		}
		return d, "explicit-stage:" + string(d), nil
	}

	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "gate0", "blueprint", "architect":
		return skillset.DomainDesign, "mode-route:" + m, nil
	case "golden-a", "golden-b", "review", "compliance", "release":
		return skillset.DomainVerify, "mode-route:" + m, nil
	case "triage", "remediation", "evolve":
		return skillset.DomainEvolve, "mode-route:" + m, nil
	}

	text := strings.ToLower(strings.TrimSpace(intent))
	if text == "" {
		return skillset.DomainDev, "default-stage:dev", nil
	}

	designSignals := []string{
		"설계", "아키텍처", "청사진", "기획", "명세", "스키마 설계", "데이터 모델", "화면 설계", "gate0", "gate 0",
		"design", "architect", "architecture", "blueprint", "spec", "wireframe", "erd", "data model",
	}
	verifySignals := []string{
		"리뷰", "검증", "골든셋", "감사", "품질 검사", "pr 체크", "배포 전", "실기 검증",
		"review", "verify", "verification", "audit", "golden", "release gate", "qa",
	}
	evolveSignals := []string{
		"스킬 개선", "스킬 진화", "스킬 교정", "교정 지시", "트리아지", "피드백 정리",
		"remediation", "skill evolution", "triage", "beta feedback",
	}

	designHits := countKeywordHits(text, designSignals)
	verifyHits := countKeywordHits(text, verifySignals)
	evolveHits := countKeywordHits(text, evolveSignals)

	switch {
	case evolveHits > 0 && evolveHits >= designHits && evolveHits >= verifyHits:
		return skillset.DomainEvolve, "intent-route:evolve", nil
	case verifyHits > 0 && verifyHits >= designHits:
		return skillset.DomainVerify, "intent-route:verify", nil
	case designHits > 0:
		return skillset.DomainDesign, "intent-route:design", nil
	default:
		return skillset.DomainDev, "intent-route:dev", nil
	}
}

// classifySubmitKind deterministically routes external `submit` payloads to the right internal pipeline.
func classifySubmitKind(kind, title, body string, payload map[string]any) (resolvedKind, pipeline, reason string) {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case "task":
		return "task", "orchestrator-queue", "explicit-kind:task"
	case "result":
		return "result", "result-intake", "explicit-kind:result"
	case "remediation":
		return "remediation", "stage-4-remediation", "explicit-kind:remediation"
	case "report", "feedback", "bug":
		return "report", "feedback-inbox", "explicit-kind:report"
	}

	combined := strings.ToLower(title + " " + body)
	if countKeywordHits(combined, []string{"제보", "불편", "개선 제안", "cli 버그", "mcp 버그", "cli 오류", "mcp 오류", "ux friction", "skill gap", "bug report"}) > 0 {
		return "report", "feedback-inbox", "auto-classified:report"
	}
	if countKeywordHits(combined, []string{"remediation", "교정", "golden set fail", "검증 실패", "회귀 실패"}) > 0 {
		return "remediation", "stage-4-remediation", "auto-classified:remediation"
	}
	if payload != nil {
		if _, hasResult := payload["result"]; hasResult {
			return "result", "result-intake", "auto-classified:result-payload"
		}
		if _, hasPassed := payload["passed"]; hasPassed {
			return "result", "result-intake", "auto-classified:check-result-payload"
		}
	}
	return "task", "orchestrator-queue", "auto-classified:task"
}

// classifyReport auto-infers target (cli|mcp|skill|harness), category, severity, and domain for frictionless reporting.
func classifyReport(in ReportInput) (target, category, severity, domain string) {
	msg := strings.ToLower(strings.TrimSpace(firstNonEmpty(in.Message, in.Symptom)))
	cmd := strings.ToLower(strings.TrimSpace(in.CommandOrTool))
	combined := cmd + " " + msg + " " + strings.ToLower(in.Evidence) + " " + strings.ToLower(in.Proposal)

	target = strings.ToLower(strings.TrimSpace(in.Target))
	if target == "" || target == "auto" {
		switch {
		case strings.HasPrefix(cmd, "rd_") || countKeywordHits(combined, []string{"mcp", "json-rpc", "tool schema", "streamable", "rd_guide", "rd_check", "rd_submit", "rd_read", "rd_report"}) > 0:
			target = "mcp"
		case strings.Contains(cmd, "rd-harness") || countKeywordHits(combined, []string{"cli", "커맨드", "플래그", "옵션", "exit code", "stdout", "stderr", "rd-harness", "터미널", "명령어"}) > 0:
			target = "cli"
		case countKeywordHits(combined, []string{"스킬", "규칙", "가이드", "skill", "rule", "playbooks", "frontmatter", "reference"}) > 0:
			target = "skill"
		default:
			target = "harness"
		}
	}

	category = strings.ToLower(strings.TrimSpace(in.Category))
	if category == "" || category == "auto" {
		switch {
		case countKeywordHits(combined, []string{"충돌", "모순", "conflict", "contradict"}) > 0:
			category = "rule_conflict"
		case countKeywordHits(combined, []string{"린트", "훅", "가드레일", "lint", "hook", "guardrail"}) > 0:
			category = "guardrail_missing"
		case countKeywordHits(combined, []string{"불편", "번거", "헷갈", "사용성", "ux", "friction", "ergonomic", "confusing"}) > 0:
			category = "ux_friction"
		case countKeywordHits(combined, []string{"버그", "오류", "에러", "크래시", "패닉", "안됨", "안 됨", "실패", "bug", "error", "crash", "panic", "broken"}) > 0:
			category = "bug"
		case target == "skill":
			category = "skill_gap"
		default:
			category = "feature_request"
		}
	}

	severity = strings.ToLower(strings.TrimSpace(in.Severity))
	if severity == "" || severity == "auto" {
		switch {
		case countKeywordHits(combined, []string{"크래시", "패닉", "차단", "불가", "데이터 유실", "보안", "crash", "panic", "blocker", "security", "corrupt"}) > 0:
			severity = "high"
		case countKeywordHits(combined, []string{"제안", "사소", "개선하면 좋", "nice to have", "typo", "오타"}) > 0:
			severity = "low"
		default:
			severity = "medium"
		}
	}

	domain = strings.ToLower(strings.TrimSpace(in.Domain))
	if domain == "" {
		if d, _, err := routeGuideIntent("auto", "", combined); err == nil {
			domain = string(d)
		} else {
			domain = string(skillset.DomainDev)
		}
	}
	return target, category, severity, domain
}

func countKeywordHits(text string, keywords []string) int {
	hits := 0
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			hits++
		}
	}
	return hits
}
