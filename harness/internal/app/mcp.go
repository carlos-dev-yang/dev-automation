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
	root := flags.String("skills-root", os.Getenv("RD_SKILLS_ROOT"), "unapproved standalone skill preview root")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	catalog, err := loadPreview(ctx, *root)
	if err != nil {
		fmt.Fprintln(logs, "MCP skill source unavailable")
		return 2
	}
	reader, ok := input.(io.ReadCloser)
	if !ok {
		reader = io.NopCloser(input)
	}
	server := harnessmcp.New(api.NewPreview(catalog), api.Principal{Actor: "local", AttemptToken: os.Getenv("RD_ATTEMPT_TOKEN")}, logs)
	if err := server.Run(ctx, reader, borrowedWriter{output}); err != nil {
		fmt.Fprintln(logs, "MCP transport stopped with an error")
		return 2
	}
	return 0
}
