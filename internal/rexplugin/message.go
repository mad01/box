package rexplugin

import "encoding/json"

// apiRevision is the revision of the plugin protocol this package speaks.
const apiRevision = 64

// The types of the server's messages this package knows.
const (
	typeHello         = "hello"
	typePing          = "ping"
	typeBlockCreate   = "block.create"
	typeBlockRestore  = "block.restore"
	typeBlockSnapshot = "block.snapshot"
	typeBlockEvent    = "block.event"
	typeBlockCall     = "block.call"
	typeBlockClose    = "block.close"
	typeTerminalOpen  = "terminal.open"
	typeDataCancel    = "data.cancel"
	typeAck           = "ack"
	typeCancel        = "cancel"
	typeStopping      = "stopping"
	typeShutdown      = "shutdown"
)

// noRequest is the id of a message that wants no reply.
const noRequest = 0

// serverMessage is any message of the server. Each type fills the fields it
// has, and no two types use one name for different things.
type serverMessage struct {
	Type string `json:"type"`
	ID   uint64 `json:"id"` // noRequest when the message has none

	DataEndpoint string          `json:"data_endpoint"`
	SessionID    string          `json:"session_id"`
	BlockID      string          `json:"block_id"`
	Creator      string          `json:"creator"`
	Flavor       string          `json:"flavor"`
	Options      json.RawMessage `json:"options"`
	Seq          uint64          `json:"seq"`
	Method       string          `json:"method"`
	Args         json.RawMessage `json:"args"`
	StreamID     uint64          `json:"stream_id"`
	Token        string          `json:"token"`
	Size         Size            `json:"size"`
	Env          []string        `json:"env"`
	GraceMS      int64           `json:"grace_ms"`
}

type welcomeMessage struct {
	Type        string    `json:"type"`
	APIRevision int       `json:"api_revision"`
	Version     string    `json:"version"`
	Creators    []Creator `json:"creators"`
}

type replyMessage struct {
	Type   string          `json:"type"`
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *replyError     `json:"error,omitempty"`
}

// replyError says why a request failed.
type replyError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// The codes of a replyError.
const (
	codeNotFound     = "not_found"
	codeNotSupported = "not_supported"
	codeBadRequest   = "bad_request"
	codeInvalidInput = "invalid_input"
	codeInternal     = "internal"
)

type ackMessage struct {
	Type    string `json:"type"`
	BlockID string `json:"block_id"`
	Seq     uint64 `json:"seq"`
}

type actionMessage struct {
	Type    string      `json:"type"`
	BlockID string      `json:"block_id"`
	Seq     uint64      `json:"seq"`
	Action  eventAction `json:"action"`
}

type eventAction struct {
	Type    string       `json:"type"`
	Payload eventPayload `json:"payload"`
}

type eventPayload struct {
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload"`
}

// dataClosedMessage tells the server that a terminal has ended. Count is the
// number of output bytes sent on it, without the header.
type dataClosedMessage struct {
	Type           string `json:"type"`
	BlockID        string `json:"block_id"`
	StreamID       uint64 `json:"stream_id"`
	Code           int    `json:"code,omitempty"`
	Count          uint64 `json:"count"`
	Message        string `json:"message,omitempty"`
	TerminalResult string `json:"terminal_result,omitempty"`
}

// How a terminal ended. After a done one, the server closes the block.
const (
	terminalResultDone   = "done"   // the block ended it
	terminalResultFailed = "failed" // anything else, sent with closeCodeFailed

	closeCodeFailed = 7
)

type byeMessage struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}
