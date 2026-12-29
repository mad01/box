package rexplugin

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestReadFrames(t *testing.T) {
	const (
		small = "\x02\x00\x00\x00\x10" +
			"\x00\x00\x00\x3c\x00\x00\x00\x0a\x00\x00\x00\x08\x00\x00\x00\x10"
		large = "\x02\x00\x00\x00\x10" +
			"\x00\x00\x00\x50\x00\x00\x00\x18\x00\x00\x00\x08\x00\x00\x00\x10"
	)
	tests := []struct {
		name, frames string
		wantInput    string
		wantSize     Size // zero when there is none
		wantErr      error
	}{
		{"nothing", "", "", Size{}, io.EOF},
		{"input", "\x01\x00\x00\x00\x02ab\x01\x00\x00\x00\x01c", "abc", Size{}, io.EOF},
		{"empty input", "\x01\x00\x00\x00\x00\x01\x00\x00\x00\x01c", "c", Size{}, io.EOF},
		{"resize", small, "", Size{60, 10, 8, 16}, io.EOF},
		{"the newest of two resizes", small + large, "", Size{80, 24, 8, 16}, io.EOF},
		{"unknown kind", "\x09\x00\x00\x00\x02xx\x01\x00\x00\x00\x01c", "c", Size{}, io.EOF},
		{"cut header", "\x01\x00", "", Size{}, io.ErrUnexpectedEOF},
		{"cut input", "\x01\x00\x00\x00\x02a", "a", Size{}, io.ErrUnexpectedEOF},
		{"cut resize", small[:9], "", Size{}, io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var input bytes.Buffer
			resized := make(chan Size, 1)
			err := readFrames(strings.NewReader(tt.frames), &input, resized)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("readFrames = %v, want %v", err, tt.wantErr)
			}
			if input.String() != tt.wantInput {
				t.Errorf("input = %q, want %q", input.String(), tt.wantInput)
			}
			var size Size
			select {
			case size = <-resized:
			default:
			}
			if size != tt.wantSize {
				t.Errorf("size = %v, want %v", size, tt.wantSize)
			}
		})
	}
}

func TestDataHeaderRefusesBadTokens(t *testing.T) {
	for _, token := range []string{"", "not base64!", "c2hvcnQ"} {
		if header, err := dataHeader(token); err == nil {
			t.Errorf("dataHeader(%q) = %x, want an error", token, header)
		}
	}
}
