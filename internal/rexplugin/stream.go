package rexplugin

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
)

const (
	// dataVersion is the first byte a plugin writes on a data socket.
	dataVersion = 0x01
	// tokenBytes is the length of the token that says which stream the
	// socket is for. It follows dataVersion.
	tokenBytes = 16
)

// The kinds of frame the server writes on a terminal's data socket. A frame
// is its kind, the length of its payload as 4 bytes, and the payload.
const (
	frameInput  = 0x01
	frameResize = 0x02

	frameHeaderBytes = 5
	resizeBytes      = 16 // four numbers: columns, rows, cell width and height
)

// dataHeader returns what a plugin writes first on the data socket of the
// stream token names. The output follows it with no framing.
func dataHeader(token string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, fmt.Errorf("decode the stream token: %w", err)
	}
	if len(raw) != tokenBytes {
		return nil, fmt.Errorf("the stream token has %d bytes, want %d", len(raw), tokenBytes)
	}
	return append([]byte{dataVersion}, raw...), nil
}

// stream is one terminal's data socket.
type stream struct {
	endpoint string // path of the server's unix socket
	header   []byte
	size     Size
	env      []string
	sent     atomic.Uint64 // output bytes written, without the header
}

// run connects the terminal to impl and serves it until ctx ends, the server
// closes the socket, or impl is done. It returns nil only when impl ended the
// terminal on its own and without an error.
func (s *stream) run(ctx context.Context, impl Block) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", s.endpoint)
	if err != nil {
		return fmt.Errorf("connect the terminal: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write(s.header); err != nil {
		return fmt.Errorf("write the stream header: %w", err)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	// Closing the socket ends a read or write that waits on it.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	input, inputWriter := io.Pipe()
	defer func() { _ = input.Close() }() // ends a frame reader that waits for impl
	resized := make(chan Size, 1)
	go func() {
		err := readFrames(conn, inputWriter, resized)
		cancel(err) // before input ends, or impl would seem to end first
		inputWriter.CloseWithError(err)
	}()

	err = impl.RunTerminal(ctx, Terminal{
		Size:    s.size,
		Env:     s.env,
		Input:   input,
		Output:  countingWriter{out: conn, count: &s.sent},
		Resized: resized,
	})
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// readFrames reads the server's frames until the socket ends, which it
// reports as io.EOF. Input goes to input and a new size to resized.
func readFrames(in io.Reader, input io.Writer, resized chan Size) error {
	header := make([]byte, frameHeaderBytes)
	for {
		if _, err := io.ReadFull(in, header); err != nil {
			return err
		}
		kind, length := header[0], int64(binary.BigEndian.Uint32(header[1:]))
		var err error
		switch {
		case kind == frameInput:
			_, err = io.CopyN(input, in, length)
		case kind == frameResize && length == resizeBytes:
			err = readResize(in, resized)
		default: // a frame from a newer Rex; its length says where the next is
			_, err = io.CopyN(io.Discard, in, length)
		}
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return fmt.Errorf("read frame kind %d: %w", kind, err)
		}
	}
}

// readResize reads the payload of a resize frame and puts the size on
// resized, in place of an older one nobody has read. It must be the only
// sender on resized, which must hold one size.
func readResize(in io.Reader, resized chan Size) error {
	var size struct{ Columns, Rows, CellWidth, CellHeight uint32 }
	if err := binary.Read(in, binary.BigEndian, &size); err != nil {
		return err
	}
	select {
	case <-resized:
	default:
	}
	resized <- Size{
		Columns:    int(size.Columns),
		Rows:       int(size.Rows),
		CellWidth:  int(size.CellWidth),
		CellHeight: int(size.CellHeight),
	}
	return nil
}

// countingWriter adds the bytes it writes to count.
type countingWriter struct {
	out   io.Writer
	count *atomic.Uint64
}

func (w countingWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.count.Add(uint64(n))
	return n, err
}
