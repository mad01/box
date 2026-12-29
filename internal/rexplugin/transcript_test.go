package rexplugin

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// chunk is one read of a recorded session between Rex and a plugin.
type chunk struct {
	data       bool // from the terminal's data socket, not the control channel
	fromPlugin bool
	bytes      []byte
}

var chunkHeader = regexp.MustCompile(
	`^\n?### (DATA1 )?(SERVER->PLUGIN|PLUGIN->SERVER) (\d+) bytes[^\n]*\n`,
)

// readTranscript parses a recorded session in testdata.
func readTranscript(t *testing.T, name string) []chunk {
	t.Helper()
	rest, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var chunks []chunk
	for len(bytes.TrimSpace(rest)) > 0 {
		header := chunkHeader.FindSubmatch(rest)
		if header == nil {
			t.Fatalf("%s: chunk %d has no header", name, len(chunks)+1)
		}
		size, err := strconv.Atoi(string(header[3]))
		if err != nil {
			t.Fatal(err)
		}
		rest = rest[len(header[0]):]
		if len(rest) < size {
			t.Fatalf("%s: chunk %d is cut short", name, len(chunks)+1)
		}
		chunks = append(chunks, chunk{
			data:       len(header[1]) > 0,
			fromPlugin: string(header[2]) == "PLUGIN->SERVER",
			bytes:      rest[:size],
		})
		rest = rest[size:]
	}
	return chunks
}

// terminalOutput returns what the recorded plugin drew at the start and after
// each resize, without the header that starts the data socket.
func terminalOutput(chunks []chunk) []string {
	output := []string{""}
	for _, c := range chunks {
		switch {
		case c.data && c.fromPlugin:
			output[len(output)-1] += string(c.bytes)
		case c.data && c.bytes[0] == frameResize:
			output = append(output, "")
		}
	}
	output[0] = output[0][1+tokenBytes:]
	return output
}
