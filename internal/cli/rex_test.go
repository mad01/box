package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mad01/box/rexlua"
)

func TestRexConfigDir(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"home", map[string]string{"HOME": "/h"}, "/h/.config/rex"},
		{"xdg", map[string]string{"HOME": "/h", "XDG_CONFIG_HOME": "/x"}, "/x/rex"},
		{"rex config", map[string]string{"XDG_CONFIG_HOME": "/x", "REX_CONFIG": "/r/init.lua"}, "/r"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rexConfigDir(func(k string) string { return tt.env[k] })
			if err != nil || got != tt.want {
				t.Errorf("rexConfigDir = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	if _, err := rexConfigDir(func(string) string { return "" }); err == nil {
		t.Error("rexConfigDir with no HOME gave no error")
	}
}

func TestRexInstall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rex")
	path := filepath.Join(dir, rexlua.FileName)
	for range 2 { // the second run replaces the first one's file
		out := execute(t, "rex", "install", "--dir", dir)
		if !strings.Contains(out, `require("box")`) {
			t.Errorf("the output does not say what to add:\n%s", out)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != rexlua.Source {
		t.Errorf("%s does not hold the embedded file (%v)", path, err)
	}
}

func TestRexInstallKeepsWhatBoxDidNotWrite(t *testing.T) {
	t.Run("own file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, rexlua.FileName)
		if err := os.WriteFile(path, []byte("return {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := installLua(dir); err == nil {
			t.Error("installLua replaced a file box did not write")
		}
		if got, _ := os.ReadFile(path); string(got) != "return {}\n" {
			t.Errorf("the file is now %q", got)
		}
	})
	t.Run("link", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(t.TempDir(), "box.lua")
		if err := os.WriteFile(target, []byte(rexlua.Marker), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, rexlua.FileName)); err != nil {
			t.Fatal(err)
		}
		if _, err := installLua(dir); err == nil {
			t.Error("installLua wrote through a link")
		}
	})
}

func TestRexLuaPrintsTheMarkerFirst(t *testing.T) {
	if out := execute(t, "rex", "lua"); !strings.HasPrefix(out, rexlua.Marker) {
		t.Errorf("box rex lua starts with %.60q, want the marker", out)
	}
}
