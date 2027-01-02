package cli

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

// checkPipe returns a usage error when stdin is a terminal; mode names the
// command in the message.
func checkPipe(stdin io.Reader, mode string) error {
	if isTerminal(stdin) {
		return fmt.Errorf("%w: stdin is a terminal; pipe card messages in: producer | box %s",
			ErrUsage, mode)
	}
	return nil
}

// isTerminal reports whether r is a terminal rather than a pipe or a file.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
