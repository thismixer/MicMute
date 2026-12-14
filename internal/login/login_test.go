package login

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoginFiles(t *testing.T) {
	for _, platform := range []string{"linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "Program Files & 20%", "my \"test\" $app", "micmute")
			entry, err := New(platform, dir, dir, exe)
			if err != nil {
				t.Fatal(err)
			}
			if on, err := entry.Enabled(); err != nil || on {
				t.Fatal("not opted in", on, err)
			}
			for _, on := range []bool{true, true, false, false} {
				if err := entry.Set(on); err != nil {
					t.Fatal(err)
				}
				enabled, err := entry.Enabled()
				if err != nil || enabled != on {
					t.Fatal(enabled, err)
				}
				if !on {
					continue
				}
				data, err := os.ReadFile(entry.Path)
				if err != nil {
					t.Fatal(err)
				}
				if platform == "darwin" {
					var plist struct {
						Arguments []string `xml:"dict>array>string"`
					}
					if err = xml.Unmarshal(data, &plist); err != nil {
						t.Fatal(err)
					}
					if len(plist.Arguments) != 2 || plist.Arguments[0] != exe || plist.Arguments[1] != "background" {
						t.Fatal(plist)
					}
				} else {
					for _, part := range []string{"Exec=\"", "20%%", "\\\\$", "\" background\n", "NotShowIn=GNOME;"} {
						if !strings.Contains(string(data), part) {
							t.Fatal(part, string(data))
						}
					}
				}
			}
			if err = os.WriteFile(entry.Path, []byte("user entry"), 0600); err != nil {
				t.Fatal(err)
			}
			if entry.Set(false) == nil || entry.Set(true) == nil {
				t.Fatal("must not overwrite someone else's file")
			}
			if data, _ := os.ReadFile(entry.Path); string(data) != "user entry" {
				t.Fatal(string(data))
			}
		})
	}
}
func TestRejectInvalidPath(t *testing.T) {
	if _, err := New("linux", "/home", "/config", "/tmp/name\nExec=other"); err == nil {
		t.Fatal("multiline desktop entry")
	}
}
