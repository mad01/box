package protocol

import (
	"errors"
	"slices"
	"testing"
)

func TestDecodeLine(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Line
	}{
		{`"a \u001b[31mb"`, Line{{Text: "a  [31mb", Color: ColorDefault}}},
		{` []`, Line{}},
		{
			`[{"text":"a\tb","color":"red","bold":true},{"text":"c","link":"https://example.com"}]`,
			Line{
				{Text: "a b", Color: ColorRed, Bold: true},
				{Text: "c", Color: ColorDefault, Link: "https://example.com"},
			},
		},
	} {
		got, err := DecodeLine([]byte(tc.in))
		if err != nil || got == nil || !slices.Equal(got, tc.want) {
			t.Errorf("DecodeLine(%s) = %#v, %v; want %#v", tc.in, got, err, tc.want)
		}
	}
}

func TestDecodeLineErrors(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want error
	}{
		{``, ErrBadJSON},
		{`plain text`, ErrBadJSON},
		{`null`, ErrBadJSON},
		{`{"text":"a"}`, ErrBadJSON},
		{`"a" "b"`, ErrBadJSON},
		{`[{"text":1}]`, ErrBadJSON},
		{`[{"text":"a","color":"pink"}]`, ErrInvalid},
		{`[{"text":"a","color":"\u001b[31m"}]`, ErrInvalid},
		{`[{"text":"a","link":"file:///etc/passwd"}]`, ErrInvalid},
	} {
		if got, err := DecodeLine([]byte(tc.in)); got != nil || !errors.Is(err, tc.want) {
			t.Errorf("DecodeLine(%s) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}
