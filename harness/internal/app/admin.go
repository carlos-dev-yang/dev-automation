package app

import (
	"context"
	"flag"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
	"os"
)

func runAdmin(ctx context.Context, args []string, input io.Reader, output, logs io.Writer) int {
	if os.Getenv("RD_ATTEMPT_TOKEN") != "" {
		return writeCLI(output, api.ErrorResponse("", domain.ErrUnauthorized), 2)
	}
	if len(args) == 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	flags := flag.NewFlagSet("admin "+args[0], flag.ContinueOnError)
	flags.SetOutput(logs)
	endpoint := flags.String("endpoint", os.Getenv("RD_ENDPOINT"), "authenticated daemon URL")
	tokenEnv := flags.String("token-env", "RD_OPERATOR_TOKEN", "operator token environment reference")
	path := flags.String("request", "-", "JSON admin request file")
	skills := flags.String("skills-root", "", "local catalog to import without activation")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
	}
	var request api.AdminRequest
	if *skills != "" {
		if args[0] != "import-skills" || *path != "-" {
			return writeCLI(output, api.ErrorResponse("", domain.ErrInvalidRequest), 2)
		}
		catalog, err := loadPreview(ctx, *skills)
		if err != nil {
			return writeCLI(output, api.ErrorResponse("", err), 2)
		}
		request = api.AdminRequest{SchemaVersion: "v2", Skills: catalog.Package()}
	} else if err := readJSON(input, *path, &request); err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	client, err := remoteClient(*endpoint, *tokenEnv)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	defer client.Close()
	response, err := client.Admin(ctx, args[0], request)
	if err != nil {
		return writeCLI(output, api.ErrorResponse("", err), 2)
	}
	code := 0
	if response.Error != nil {
		code = 2
	}
	return writeCLI(output, response, code)
}
