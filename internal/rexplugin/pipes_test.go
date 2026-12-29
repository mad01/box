package rexplugin

import (
	"errors"
	"testing"
)

func TestOpenPipesRefuses(t *testing.T) {
	for _, value := range []string{"3", "3,", "a,b", "1,2", "-1,4"} {
		if _, _, err := OpenPipes(value); err == nil || errors.Is(err, ErrNoPipes) {
			t.Errorf("OpenPipes(%q) error = %v, want one about the value", value, err)
		}
	}
	if _, _, err := OpenPipes(""); !errors.Is(err, ErrNoPipes) {
		t.Errorf("OpenPipes(\"\") error = %v, want ErrNoPipes", err)
	}
}
