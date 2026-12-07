package app

import (
	"context"
	"flag"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	harnessmcp "github.com/carlos-dev-yang/dev-automation/harness/internal/mcp"
	"io"
	"os"
)

type borrowedWriter struct{ io.Writer }

func (borrowedWriter) Close() error { return nil }
func runMCP(ctx context.Context, args []string, input io.Reader, output, logs io.Writer) int {
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(logs)
	endpoint := flags.String("endpoint", os.Getenv("RD_ENDPOINT"), "authenticated daemon URL")
	tokenEnv := flags.String("token-env", "RD_OPERATOR_TOKEN", "operator token environment reference")
	root := flags.String("skills-root", os.Getenv("RD_SKILLS_ROOT"), "unapproved standalone skill preview root")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	var service harnessmcp.Invoker
	if *endpoint != "" {
		client, err := remoteClient(*endpoint, *tokenEnv)
		if err != nil {
			fmt.Fprintln(logs, "MCP daemon connection configuration unavailable")
			return 2
		}
		defer client.Close()
		service = remoteInvoker{client: client}
	} else {
		catalog, err := loadPreview(ctx, *root)
		if err != nil {
			fmt.Fprintln(logs, "MCP skill source unavailable")
			return 2
		}
		service = api.NewPreview(catalog)
	}
	reader, ok := input.(io.ReadCloser)
	if !ok {
		reader = io.NopCloser(input)
	}
	server := harnessmcp.New(service, localPrincipal(), logs)
	if err := server.Run(ctx, reader, borrowedWriter{output}); err != nil {
		fmt.Fprintln(logs, "MCP transport stopped with an error")
		return 2
	}
	return 0
}
