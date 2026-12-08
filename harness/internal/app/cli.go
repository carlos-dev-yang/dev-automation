package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"io"
	"os"
	"path/filepath"
)

func RunCLI(ctx context.Context, args []string, input io.Reader, output, logs io.Writer) int {
	if len(args) == 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	if args[0] == "validate-skills" {
		return runSkillValidation(args[1:], output, logs)
	}
	if args[0] == "admin" {
		return runAdmin(ctx, args[1:], input, output, logs)
	}
	if args[0] == "serve" {
		return runServe(ctx, args[1:], input, output, logs)
	}
	if args[0] == "run" {
		return runControl(ctx, args[1:], input, output, logs)
	}
	if args[0] == "mcp" {
		return runMCP(ctx, args[1:], input, output, logs)
	}
	if args[0] == "version" {
		return writeCLI(output, api.Response{SchemaVersion: "v2", Result: map[string]string{"version": "v2.4-dev", "capabilities": "standalone-guide-read,mcp-stdio-preview,daemon-client,mcp-daemon-proxy,user-run-controls,serve-darwin"}}, 0)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(logs)
	endpoint := flags.String("endpoint", os.Getenv("RD_ENDPOINT"), "authenticated daemon URL")
	tokenEnv := flags.String("token-env", "RD_OPERATOR_TOKEN", "operator token environment reference")
	root := flags.String("skills-root", os.Getenv("RD_SKILLS_ROOT"), "skill catalog root for unapproved preview")
	requestPath := flags.String("request", "-", "JSON request file; - reads stdin")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	request, err := readRequest(input, *requestPath)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	if *endpoint != "" {
		client, err := remoteClient(*endpoint, *tokenEnv)
		if err != nil {
			return writeCLI(output, api.ErrorResponse(request.CommandID, err), 2)
		}
		defer client.Close()
		response, err := client.Invoke(ctx, args[0], request)
		if err != nil {
			return writeCLI(output, api.ErrorResponse(request.CommandID, err), 2)
		}
		code := 0
		if response.Error != nil {
			code = 2
		}
		return writeCLI(output, response, code)
	}
	var catalog *skillset.Catalog
	if args[0] == "guide" || args[0] == "read" {
		catalog, err = loadPreview(ctx, *root)
		if err != nil {
			return writeCLI(output, api.ErrorResponse(request.CommandID, err), 2)
		}
	}
	result, err := api.NewPreview(catalog).Invoke(ctx, args[0], request, localPrincipal())
	if err != nil {
		return writeCLI(output, api.ErrorResponse(request.CommandID, err), 2)
	}
	return writeCLI(output, api.Response{SchemaVersion: "v2", CommandID: request.CommandID, Result: result}, 0)
}
func readRequest(input io.Reader, path string) (request api.Request, err error) {
	err = readJSON(input, path, &request)
	return request, err
}
func readJSON(input io.Reader, path string, value any) (outErr error) {
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { outErr = errors.Join(outErr, file.Close()) }()
		input = file
	}
	raw, err := io.ReadAll(io.LimitReader(input, (1<<20)+1))
	if err != nil {
		return err
	}
	return domain.DecodeStrict(raw, value)
}

func loadPreview(ctx context.Context, path string) (catalog *skillset.Catalog, outErr error) {
	if path == "" {
		return nil, domain.ErrInvalidRequest
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	source, err := skillset.OpenLocal(absolute)
	if err != nil {
		return nil, err
	}
	defer func() { outErr = errors.Join(outErr, source.Close()) }()
	return skillset.Load(ctx, source)
}
func writeCLI(output io.Writer, response api.Response, code int) int {
	if err := json.NewEncoder(output).Encode(response); err != nil {
		return 2
	}
	return code
}

func localPrincipal() api.Principal {
	if token := os.Getenv("RD_ATTEMPT_TOKEN"); token != "" {
		return api.Principal{AttemptToken: token}
	}
	return api.Principal{Actor: "local"}
}
