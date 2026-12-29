package rexplugin

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// PipesEnv is the environment variable in which Rex names the control
// channel: the descriptor to read, a comma, and the descriptor to write.
const PipesEnv = "REX_PLUGIN_PIPES"

// ErrNoPipes means Rex did not start this program: PipesEnv is empty.
var ErrNoPipes = errors.New("rexplugin: " + PipesEnv + " is not set")

// firstPipe is the lowest descriptor a control pipe can have, since the ones
// below it are stdin, stdout and stderr.
const firstPipe = 3

// OpenPipes opens the control channel that value, the content of PipesEnv,
// names. Programs the plugin starts do not inherit it: a child that held the
// pipes open would hide the plugin's exit from the server.
func OpenPipes(value string) (in, out *os.File, err error) {
	if value == "" {
		return nil, nil, ErrNoPipes
	}
	readText, writeText, ok := strings.Cut(value, ",")
	if !ok {
		return nil, nil, fmt.Errorf("rexplugin: %s=%q: want two descriptors", PipesEnv, value)
	}
	// Check both before opening one: a file that is dropped again closes its
	// descriptor, whatever that descriptor was.
	readFD, readErr := pipeFD(readText)
	writeFD, writeErr := pipeFD(writeText)
	if err := errors.Join(readErr, writeErr); err != nil {
		return nil, nil, fmt.Errorf("rexplugin: %s=%q: %w", PipesEnv, value, err)
	}
	return openPipe(readFD, "rex-plugin-in"), openPipe(writeFD, "rex-plugin-out"), nil
}

func pipeFD(text string) (int, error) {
	fd, err := strconv.Atoi(text)
	if err != nil {
		return 0, err
	}
	if fd < firstPipe {
		return 0, fmt.Errorf("%d is no control pipe", fd)
	}
	return fd, nil
}

func openPipe(fd int, name string) *os.File {
	syscall.CloseOnExec(fd)
	return os.NewFile(uintptr(fd), name)
}
