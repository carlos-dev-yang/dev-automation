package kernel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// DispatchSource is a read-only scan of the state store, not another job queue.
type DispatchSource interface {
	DispatchRuns(context.Context, domain.RunID, int) ([]domain.RunID, error)
}
type DispatchConfig struct {
	PollInterval          time.Duration
	Concurrency, PageSize int
	OnError               func(domain.RunID, error)
}
type RunAdvance func(context.Context, domain.RunID, bool) (bool, error)
type Dispatcher struct {
	source  DispatchSource
	config  DispatchConfig
	advance RunAdvance
	wake    chan struct{}
	running atomic.Bool
}
type dispatchSlot struct {
	running, recovered bool
	failures           int
	eligible           time.Time
}
type dispatchCompletion struct {
	id       domain.RunID
	complete bool
	err      error
}

func NewDispatcher(source DispatchSource, config DispatchConfig, advance RunAdvance) (*Dispatcher, error) {
	if source == nil || advance == nil || config.Concurrency < 1 || config.Concurrency > 32 || config.PageSize < 1 || config.PageSize > 1000 || config.PollInterval < time.Millisecond || config.PollInterval > time.Minute {
		return nil, domain.ErrInvalidRequest
	}
	return &Dispatcher{source: source, config: config, advance: advance, wake: make(chan struct{}, 1)}, nil
}
func (d *Dispatcher) Wake() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}
func (d *Dispatcher) Run(ctx context.Context) error {
	if !d.running.CompareAndSwap(false, true) {
		return domain.ErrConflict
	}
	defer d.running.Store(false)
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	defer workers.Wait()
	// Cancel before joining even when a database scan fails.
	defer cancel()
	completions := make(chan dispatchCompletion, d.config.Concurrency)
	slots := map[domain.RunID]*dispatchSlot{}
	ticker := time.NewTicker(d.config.PollInterval)
	defer ticker.Stop()
	var cursor domain.RunID
	active := 0
	scan := func() error {
		if work.Err() != nil {
			return work.Err()
		}
		if active >= d.config.Concurrency {
			return nil
		}
		ids, err := d.source.DispatchRuns(work, cursor, d.config.PageSize)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			cursor = ""
			return nil
		}
		for _, id := range ids {
			if active >= d.config.Concurrency {
				break
			}
			cursor = id
			slot := slots[id]
			if slot == nil {
				slot = &dispatchSlot{}
				slots[id] = slot
			}
			if slot.running || time.Now().Before(slot.eligible) {
				continue
			}
			slot.running = true
			active++
			recoverRun := !slot.recovered
			workers.Go(func() {
				complete, err := d.advance(work, id, recoverRun)
				completions <- dispatchCompletion{id, complete, err}
			})
		}
		return nil
	}
	if err := scan(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case done := <-completions:
			active--
			slot := slots[done.id]
			slot.running = false
			if done.complete && done.err == nil {
				delete(slots, done.id)
			} else {
				if done.err == nil {
					slot.recovered = true
					slot.failures = 0
					slot.eligible = time.Now().Add(d.config.PollInterval)
				} else {
					slot.failures = min(slot.failures+1, 6)
					slot.eligible = time.Now().Add(time.Second * time.Duration(1<<uint(slot.failures-1)))
				}
			}
			if done.err != nil && !errors.Is(done.err, context.Canceled) && d.config.OnError != nil {
				d.config.OnError(done.id, done.err)
			}
		case <-ticker.C:
			if err := scan(); err != nil {
				return err
			}
		case <-d.wake:
			if err := scan(); err != nil {
				return err
			}
		}
	}
}
