package app

import (
	"context"
	"flag"
	"io"
	"os"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func runServe(ctx context.Context, args []string, input io.Reader, output, logs io.Writer) int {
	if os.Getenv("RD_ATTEMPT_TOKEN") != "" {
		return writeCLI(output, api.ErrorResponse("", domain.ErrUnauthorized), 2)
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(logs)
	path := flags.String("config", "", "strict runtime configuration file; - reads stdin")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *path == "" {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	var config RuntimeConfig
	if err := readJSON(input, *path, &config); err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	runtime, err := openRuntime(ctx, config, logs)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	if err := runtime.serve(ctx, nil); err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	return 0
}
