//go:build !darwin

package daemonlock

import "github.com/carlos-dev-yang/dev-automation/harness/internal/domain"

type Lock struct{}

func Acquire(string) (*Lock, error) { return nil, domain.ErrUnsupported }
func (*Lock) Close() error          { return nil }
