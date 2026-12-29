package rexplugin

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sync"
)

// sender writes messages to the control channel, one JSON line each.
type sender struct {
	mu  sync.Mutex
	out io.Writer
	log *log.Logger
}

// maxEventBytes caps the message of one event. Rex fails a call or an answer
// over 1 MiB. What it does with an event that long is not known, and a plugin
// it dropped for one would lose every block.
const maxEventBytes = 1 << 20

// encodeLine returns message as a line of the control channel.
func encodeLine(message any) ([]byte, error) {
	line, err := json.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("encode %T: %w", message, err)
	}
	return append(line, '\n'), nil
}

// write sends one encoded line.
func (s *sender) write(line []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.out.Write(line); err != nil {
		return fmt.Errorf("write to the server: %w", err)
	}
	return nil
}

// post sends a message nobody waits for the outcome of. A failure is only
// logged: when the server is gone, the control loop's read ends the plugin.
func (s *sender) post(message any) {
	line, err := encodeLine(message)
	if err == nil {
		err = s.write(line)
	}
	if err != nil {
		s.log.Print(err)
	}
}

// answer sends the one reply a request gets, and nothing for noRequest.
func (s *sender) answer(reply replyMessage) {
	if reply.ID != noRequest {
		reply.Type = "reply"
		s.post(reply)
	}
}

// reply answers request id with result, which may be nil.
func (s *sender) reply(id uint64, result any) {
	if result == nil {
		s.answer(replyMessage{ID: id})
		return
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		s.refuse(id, codeInternal, fmt.Sprintf("encode the result: %v", err))
		return
	}
	s.answer(replyMessage{ID: id, Result: encoded})
}

// refuse answers request id with an error, so the server does not wait for its
// timeout.
func (s *sender) refuse(id uint64, code, message string) {
	s.answer(replyMessage{ID: id, Error: &replyError{Code: code, Message: message}})
}

// Events sends the events of one block to the server, which passes them on to
// whoever listens to the block.
type Events struct {
	blockID string
	sender  *sender

	mu  sync.Mutex
	seq uint64
}

// Emit sends the event name, one the block's creator declares, with payload
// encoded as JSON. It returns an error for one whose message would be over
// maxEventBytes, and sends nothing.
func (e *Events) Emit(name string, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode event %s: %w", name, err)
	}
	e.mu.Lock() // held while sending, so the server sees the numbers in order
	defer e.mu.Unlock()
	line, err := encodeLine(actionMessage{
		Type:    "block.action",
		BlockID: e.blockID,
		Seq:     e.seq + 1,
		Action: eventAction{
			Type:    "event",
			Payload: eventPayload{Name: name, Payload: encoded},
		},
	})
	if err != nil {
		return err
	}
	if len(line) > maxEventBytes {
		return fmt.Errorf("event %s is over %d MiB, not sent", name, maxEventBytes>>20)
	}
	e.seq++
	return e.sender.write(line)
}
