package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

type fixtureReplySender struct {
	sends atomic.Int32
	send  func(context.Context, domain.ChannelReply) (domain.ChannelDeliveryObservation, error)
}

func (*fixtureReplySender) CheckReply(domain.ChannelReply) error { return nil }
func (s *fixtureReplySender) SendReply(ctx context.Context, r domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
	s.sends.Add(1)
	return s.send(ctx, r)
}

type lostReplyReceipt struct{ ports.ChannelReplyAuthority }

func (lostReplyReceipt) RecordChannelReply(context.Context, string, string, domain.ChannelDeliveryObservation) (domain.ChannelReply, error) {
	return domain.ChannelReply{}, domain.ErrEvidenceUnavailable
}

func TestReplyDispatchOwnsOneRightAndDoesNotRepeatUnrecordedWrite(t *testing.T) {
	for _, lost := range []bool{false, true} {
		t.Run(map[bool]string{false: "recorded", true: "lost_receipt"}[lost], func(t *testing.T) {
			state, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			registerProject(t, state, "owner", "project", "repo")
			svc := testService(state, kernel.WithOperators([]string{"owner"}))
			bindChannel(t, svc, channelScope())
			u := receptionUpdate()
			u.Envelope.Text = "/cancel missing"
			if _, err := svc.RejectUnadmittedChannelUpdate(t.Context(), "owner", u); err != nil {
				t.Fatal(err)
			}
			r, err := svc.ReadChannelReply(t.Context(), "owner", domain.ChannelReplyID(u.Envelope.MessageKey()))
			if err != nil {
				t.Fatal(err)
			}
			sender := &fixtureReplySender{send: func(ctx context.Context, claim domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
				stored, err := svc.ReadChannelReply(ctx, "owner", claim.ID)
				if err != nil || stored.Status != "sending" || stored.ClaimID != claim.ClaimID {
					t.Error("send preceded claim", stored, err)
				}
				return domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "sent", ExternalMessageID: "reply-1"}, nil
			}}
			var authority ports.ChannelReplyAuthority = svc
			if lost {
				authority = lostReplyReceipt{svc}
			}
			driver, err := channels.NewReplyDriver(authority, sender)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			var successes atomic.Int32
			for range 6 {
				wg.Go(func() {
					_, err := driver.DispatchReply(t.Context(), "owner", r.ID, r.Version)
					if err == nil {
						successes.Add(1)
					} else if !errors.Is(err, domain.ErrConflict) && (!lost || !errors.Is(err, domain.ErrEvidenceUnavailable)) {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			if sender.sends.Load() != 1 || !lost && successes.Load() != 1 || lost && successes.Load() != 0 {
				t.Fatal("duplicate or fake success", sender.sends.Load(), successes.Load())
			}
			stored, err := svc.ReadChannelReply(t.Context(), "owner", r.ID)
			if err != nil || lost && stored.Status != "sending" || !lost && stored.Status != "sent" {
				t.Fatal(stored, err)
			}
			if _, err := driver.DispatchReply(t.Context(), "owner", r.ID, stored.Version); !errors.Is(err, domain.ErrConflict) || sender.sends.Load() != 1 {
				t.Fatal("unrecorded write resent", err)
			}
		})
	}
}
