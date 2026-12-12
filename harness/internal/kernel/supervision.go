package kernel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"regexp"
	"strings"
	"time"
)

var publicLabel = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// ReadSupervision returns an owner-authorized Markdown export. No request,
// report, command, feedback body, raw event payload or credentials are copied.
func (s *Service) ReadSupervision(ctx context.Context, id domain.RunID, actor string) (string, error) {
	var out strings.Builder
	var attempt domain.Attempt
	var proof managedProof
	var required bool
	var observed domain.Run
	applied := map[string]domain.DecisionHeader{}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		observed = run
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		fmt.Fprintf(&out, "# 실행 %s\n\n%s UTC · %s · 계획 %d\n", id, s.now().UTC().Format(time.DateTime), run.Status, run.PlanRevision)
		if run.WaitReason != "" {
			fmt.Fprintf(&out, "\n대기 사유 %s\n", run.WaitReason)
		}
		for _, src := range run.TrustSources {
			if src.Kind == "settings" {
				fmt.Fprintf(&out, "\n설정 %d · %s\n", src.Generation, src.Snapshot.Hash)
			}
		}
		for _, step := range steps {
			fmt.Fprintf(&out, "\n- 단계 %d · %s\n", step.Ordinal+1, step.Status)
			for _, req := range step.Spec.Requirements {
				h, e := domain.ReadDecision(req)
				if e == nil && publicLabel.MatchString(h.ID) && publicLabel.MatchString(h.Version) {
					applied[domain.Digest([]byte(req))] = h
					fmt.Fprintf(&out, "- 적용 결정 %s · %s\n", h.ID, h.Version)
				}
			}
			if step.CurrentBatchID != "" {
				b, e := tx.ReadBatch(ctx, step.CurrentBatchID)
				if e != nil {
					return e
				}
				if b.Status == "finished" {
					fmt.Fprintf(&out, "- 검증 %s · %s\n", b.Result.Result, b.ID)
				}
			}
			if run.Request.Goal == domain.GoalAnswer && step.CurrentAttemptID != "" {
				required = step.Spec.ManagedProof
				attempt, err = tx.ReadAttempt(ctx, step.CurrentAttemptID)
				if err != nil {
					return err
				}
				proof, err = readManagedProof(ctx, tx, attempt)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	s.describeInquiry(ctx, &out, attempt, proof, required)
	if err := s.describeHistory(ctx, id, &out); err != nil {
		return "", err
	}
	if err := s.describeEffects(ctx, observed, &out, applied); err != nil {
		return "", err
	}
	out.WriteString("\n운영 승격 및 사용자 수용 여부는 별도 확인이 필요합니다.\n")
	return out.String(), nil
}
func toolObservation(ok, failed bool) string {
	if ok {
		return "성공"
	}
	if failed {
		return "제공자 실패 기록"
	}
	return "미관측"
}

// Provider failures explain missing receipts but can never establish success.
func (s *Service) failedTools(ctx context.Context, a domain.Attempt) map[string]bool {
	if a.TranscriptRef == "" || s.evidence == nil {
		return nil
	}
	var ref domain.ArtifactRef
	if err := s.store.Transact(ctx, func(tx ports.StateTx) error { var e error; ref, e = tx.ReadArtifact(ctx, a.TranscriptRef); return e }); err != nil {
		return nil
	}
	raw, err := s.evidence.Read(ctx, ref)
	var transcript domain.ExecutionTranscript
	if err != nil || json.Unmarshal(raw, &transcript) != nil || transcript.OperationKey != "attempt:"+string(a.ID) {
		return nil
	}
	failed := map[string]bool{}
	for _, line := range bytes.Split(transcript.Stdout, []byte("\n")) {
		var e struct {
			Type string
			Item struct{ Type, Server, Tool, Status string }
		}
		if json.Unmarshal(line, &e) == nil && e.Type == "item.completed" && e.Item.Type == "mcp_tool_call" && e.Item.Server == "rd_harness" && e.Item.Status == "failed" {
			failed[e.Item.Tool] = true
		}
	}
	return failed
}

func (s *Service) describeInquiry(ctx context.Context, out *strings.Builder, attempt domain.Attempt, proof managedProof, required bool) {
	if attempt.ID != "" {
		failed := s.failedTools(ctx, attempt)
		fmt.Fprintf(out, "\n시도 %s · rd_guide %s · rd_submit %s\n", attempt.ID, toolObservation(proof.guide, failed["rd_guide"]), toolObservation(proof.submit, failed["rd_submit"]))
		switch {
		case !required:
			out.WriteString("\n이 계획에 필수 호출 판정이 기록되지 않았습니다.\n")
		case !proof.complete():
			out.WriteString("\n관리 경로 인수 미충족. 파일만으로 완료할 수 없습니다.\n")
		default:
			out.WriteString("\n같은 시도의 필수 호출이 확인됐습니다.\n")
		}
		if !attempt.Usage.InputTokens.Known || !attempt.Usage.OutputTokens.Known {
			out.WriteString("\n토큰 합계 미상\n")
		}
		if !attempt.Usage.CostMicros.Known {
			out.WriteString("\n금액 미상\n")
		}
	}
}
