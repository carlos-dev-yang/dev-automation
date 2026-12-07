package app

import (
	"context"
	"flag"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"io"
	"os"
)

func remoteClient(endpoint, tokenEnv string) (*protocol.Client, error) {
	token := os.Getenv("RD_ATTEMPT_TOKEN")
	if token == "" {
		if !environmentName.MatchString(tokenEnv) {
			return nil, domain.ErrInvalidRequest
		}
		token = os.Getenv(tokenEnv)
	}
	return protocol.NewClient(endpoint, token)
}

func runControl(ctx context.Context, args []string, input io.Reader, output, logs io.Writer) int {
	if os.Getenv("RD_ATTEMPT_TOKEN") != "" {
		return writeCLI(output, api.ErrorResponse("", domain.ErrUnauthorized), 2)
	}
	if len(args) == 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	if args[0] == "cleanup" {
		if len(args) < 2 {
			return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
		}
		action := ""
		switch args[1] {
		case "status":
			action = "status"
		case "retry":
			action = "retry_cleanup"
		default:
			return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
		}
		args = append([]string{action}, args[2:]...)
	}
	flags := flag.NewFlagSet("run "+args[0], flag.ContinueOnError)
	flags.SetOutput(logs)
	endpoint := flags.String("endpoint", os.Getenv("RD_ENDPOINT"), "authenticated daemon URL")
	tokenEnv := flags.String("token-env", "RD_OPERATOR_TOKEN", "operator token environment reference")
	requestPath := flags.String("request", "-", "JSON control request file; - reads stdin")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	if *endpoint == "" {
		return writeCLI(output, api.ErrorResponse("", api.ErrKernelUnavailable), 2)
	}
	var request api.ControlRequest
	if err := readJSON(input, *requestPath, &request); err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	client, err := remoteClient(*endpoint, *tokenEnv)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	defer client.Close()
	response, err := client.Control(ctx, args[0], request)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	code := 0
	if response.Error != nil {
		code = 2
	}
	return writeCLI(output, response, code)
}

type remoteInvoker struct{ client *protocol.Client }

func (r remoteInvoker) Invoke(ctx context.Context, command string, request api.Request, _ api.Principal) (any, error) {
	response, err := r.client.Invoke(ctx, command, request)
	if err != nil {
		return nil, err
	}
	if response.Error != nil {
		return nil, response.Error
	}
	return response.Result, nil
}
