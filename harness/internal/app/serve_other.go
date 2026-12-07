//go:build !darwin

package app

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
)

func runServe(_ context.Context, _ []string, _ io.Reader, output, _ io.Writer) int {
	return writeCLI(output, api.ErrorResponse("", domain.ErrUnsupported), 2)
}
