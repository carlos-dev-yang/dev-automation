package protocol

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type eventReader interface {
	ReadRunEvents(context.Context, domain.RunID, domain.RunEventQuery, api.Principal) (domain.RunEventPage, error)
}

// CloseEventStreams drains subscribers without canceling commands or Run work.
// It is terminal for this handler; constructing a new daemon creates a new handler.
func (h *Handler) CloseEventStreams() { h.stopStreams() }

func eventCursor(raw string) (int64, error) {
	if raw == "" {
		return 0, domain.ErrInvalidRequest
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, domain.ErrInvalidRequest
		}
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, domain.ErrInvalidRequest
	}
	return value, nil
}

func streamQuery(r *http.Request) (domain.RunID, domain.RunEventQuery, error) {
	var query domain.RunEventQuery
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		return "", query, domain.ErrInvalidRequest
	}
	for key, items := range values {
		if (key != "run_id" && key != "after") || len(items) != 1 {
			return "", query, domain.ErrInvalidRequest
		}
	}
	id := domain.RunID(values.Get("run_id"))
	if id == "" || len(id) > 256 {
		return "", query, domain.ErrInvalidRequest
	}
	if values.Has("after") {
		query.AfterSequence, err = eventCursor(values.Get("after"))
		if err != nil {
			return "", query, err
		}
	}
	last := r.Header.Values("Last-Event-ID")
	if len(last) > 1 {
		return "", query, domain.ErrInvalidRequest
	}
	if len(last) == 1 {
		query.AfterSequence, err = eventCursor(last[0])
		if err != nil {
			return "", query, err
		}
	}
	return id, query, nil
}

func (h *Handler) streamEvents(w http.ResponseWriter, r *http.Request, principal api.Principal) {
	id, query, err := streamQuery(r)
	if err != nil {
		write(w, api.ErrorResponse("", err), http.StatusBadRequest)
		return
	}
	reader, ok := h.service.(eventReader)
	if !ok {
		write(w, api.ErrorResponse("", domain.ErrUnsupported), http.StatusUnprocessableEntity)
		return
	}
	if h.streams.Err() != nil {
		write(w, api.ErrorResponse("", api.ErrKernelUnavailable), http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	stop := context.AfterFunc(h.streams, cancel)
	defer stop()
	page, err := reader.ReadRunEvents(ctx, id, query, principal)
	if err != nil {
		failure := api.ErrorResponse("", err)
		write(w, failure, statusFor(failure.Error.Code))
		return
	}
	controller := http.NewResponseController(w)
	// Require bounded writes rather than silently accepting an unsupported wrapper.
	if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		write(w, api.ErrorResponse("", domain.ErrUnsupported), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := writeEventFrame(w, controller, ": connected\n\n"); err != nil {
		return
	}
	h.sendEventPages(ctx, w, controller, reader, principal, id, page)
}

func (h *Handler) sendEventPages(ctx context.Context, w http.ResponseWriter, controller *http.ResponseController, reader eventReader, principal api.Principal, id domain.RunID, page domain.RunEventPage) {
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		for _, event := range page.Events {
			if ctx.Err() != nil {
				return
			}
			raw, err := json.Marshal(event)
			if err != nil {
				return
			}
			if err := writeEventFrame(w, controller, fmt.Sprintf("id: %d\nevent: run_event\ndata: %s\n\n", event.Sequence, raw)); err != nil {
				return
			}
		}
		if !page.HasMore {
			select {
			case <-ctx.Done():
				return
			case <-heartbeat.C:
				if err := writeEventFrame(w, controller, ": heartbeat\n\n"); err != nil {
					return
				}
			case <-poll.C:
			}
		}
		var err error
		page, err = reader.ReadRunEvents(ctx, id, domain.RunEventQuery{AfterSequence: page.NextSequence}, principal)
		if err != nil {
			return
		}
	}
}

func writeEventFrame(w http.ResponseWriter, controller *http.ResponseController, frame string) error {
	if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	if _, err := fmt.Fprint(w, frame); err != nil {
		return err
	}
	if err := controller.Flush(); err != nil {
		return err
	}
	// An expired deadline cannot be extended. Clear it before idle polling, and
	// restore a finite deadline for each write/flush, including heartbeat frames.
	return controller.SetWriteDeadline(time.Time{})
}
