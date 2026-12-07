package terminal

import (
	"io"
	"os"

	"github.com/charmbracelet/x/term"
)

// IsOutput reports whether output is a terminal that supports interactive formatting.
func IsOutput(output io.Writer) bool {
	file, ok := output.(*os.File)
	return ok && os.Getenv("TERM") != "dumb" && term.IsTerminal(file.Fd())
}
