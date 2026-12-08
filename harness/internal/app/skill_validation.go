package app

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillvalidate"
)

func runSkillValidation(args []string, output, logs io.Writer) int {
	flags := flag.NewFlagSet("validate-skills", flag.ContinueOnError)
	flags.SetOutput(logs)
	root := flags.String("skills-root", "skills", "skill directory to validate without runtime admission")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	absolute, err := filepath.Abs(*root)
	if err != nil {
		return 2
	}
	report, err := skillvalidate.Validate(absolute)
	if err != nil {
		if _, writeErr := fmt.Fprintln(logs, err); writeErr != nil {
			return 2
		}
		return 1
	}
	var text strings.Builder
	text.WriteString(fmt.Sprintf("Validated %d skill(s) in %s:\n", len(report.Skills), absolute))
	for _, s := range report.Skills {
		text.WriteString(fmt.Sprintf("  - %s [status=%s, lines=%d]\n", s.Name, s.Status, s.Lines))
	}
	if len(report.Warnings) > 0 {
		text.WriteString("\nWarnings:\n")
		for _, warning := range report.Warnings {
			text.WriteString("  ! " + warning + "\n")
		}
	}
	code := 0
	if len(report.Errors) > 0 {
		code = 1
		text.WriteString("\nErrors:\n")
		for _, e := range report.Errors {
			text.WriteString("  x " + e + "\n")
		}
	} else {
		text.WriteString("\nAll skills passed validation.\n")
	}
	if _, err := io.WriteString(output, text.String()); err != nil {
		return 2
	}
	return code
}
