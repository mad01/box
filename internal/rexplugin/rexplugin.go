// Package rexplugin serves blocks to a Rex server as a Rex block plugin.
//
// Rex starts the plugin program and talks to it in JSON lines over two
// pipes, the control channel. Each open terminal of a block has a unix
// socket of its own that carries terminal output one way, and input and
// resizes the other way. Serve speaks both sides of that and leaves the
// drawing to the Block a caller implements, so the package knows no user
// interface library.
//
// Rex does not document the protocol. The transcripts in testdata, recorded
// from Rex 1.1.0-preview.2 (API revision 64), are its reference.
package rexplugin

import (
	"context"
	"encoding/json"
	"io"
	"log"
)

// UITerminal is the user interface kind of a flavor that draws in a terminal,
// the only kind this package serves.
const UITerminal = "terminal"

// Config is what a plugin offers the server.
type Config struct {
	Version  string
	Creators []Creator
	// NewBlock makes the block the server asked for. An error refuses it,
	// with its text as the reason; an InvalidInputError says that the caller
	// asked for something wrong. The server also asks for the blocks it had
	// before the plugin or the server restarted, with the options they were
	// made with. Those start anew: no other state is saved.
	NewBlock func(NewBlockInput) (Block, error)
	// Log takes the problems no reply can carry. Rex puts what a plugin
	// writes to stderr in its server log.
	Log *log.Logger
}

// Creator is a family of block flavors with one API. The server names a
// flavor "<creator>.<flavor>".
type Creator struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Flavors     []Flavor `json:"flavors"`
	API         API      `json:"api"`
}

// Flavor is one kind of block a creator makes.
type Flavor struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// OptionsSchema is the JSON schema of the options a block of the flavor
	// takes. The server only shows it to clients: NewBlock has to check them.
	OptionsSchema json.RawMessage `json:"options_schema,omitempty"`
	UI            []string        `json:"ui"`
}

// API names the events a creator's blocks emit, each with the JSON schema of
// its payload, and the methods clients can call on them.
type API struct {
	Events  map[string]json.RawMessage `json:"events,omitempty"`
	Methods map[string]Method          `json:"methods,omitempty"`
}

// Method describes one method of a creator's blocks.
type Method struct {
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

// NewBlockInput names the block the server wants made.
type NewBlockInput struct {
	SessionID string
	BlockID   string
	Creator   string
	Flavor    string
	// Options is what the caller sent as the block's options, unchecked. It
	// is any JSON value, or nil when the caller sent none.
	Options json.RawMessage
	Events  *Events // sends the block's events, for as long as it lives
}

// InvalidInputError refuses a block because of what the caller asked for,
// such as an option the flavor does not have.
type InvalidInputError struct{ Reason string }

func (e InvalidInputError) Error() string { return e.Reason }

// Block is one block of the plugin. The server's requests for a block run one
// at a time, but RunTerminal runs beside them, once for each open terminal.
type Block interface {
	// Call runs a method of the creator's API. The result is sent as JSON,
	// and nil sends none. ctx ends when the block is closing.
	Call(ctx context.Context, method string, args json.RawMessage) (any, error)
	// RunTerminal draws the block on t until ctx ends, which is when the
	// server closed the terminal or the block. To close the block itself,
	// return nil before that.
	RunTerminal(ctx context.Context, t Terminal) error
	// Close frees what the block holds. Every RunTerminal has returned.
	Close() error
}

// Size is a terminal's size in cells, and the size of one cell in pixels.
type Size struct {
	Columns    int `json:"columns"`
	Rows       int `json:"rows"`
	CellWidth  int `json:"cell_width"`
	CellHeight int `json:"cell_height"`
}

// Terminal is one open terminal of a block.
type Terminal struct {
	Size Size     // the size at the start
	Env  []string // TERM and the like, as KEY=value
	// Input has the keys and the terminal's own reports, and ends with the
	// terminal. Keep reading it: a resize waits behind unread input.
	Input  io.Reader
	Output io.Writer
	// Resized gives the newest size after a change. It skips the sizes a
	// slow reader missed, and it is never closed.
	Resized <-chan Size
}
