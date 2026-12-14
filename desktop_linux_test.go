package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGNOMELoginUsesExtension(t *testing.T) {
	testHome(t)
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	dir := t.TempDir()
	// No interaction with the user's shell, login settings, or session bus.
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
case "$1" in
 list) if [ ! -e "$HOME/off" ]; then echo "micmute@io.micmute.desktop"; fi ;;
 disable) test "$2" = "micmute@io.micmute.desktop" || exit 1
          : > "$HOME/off" ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gnome-extensions"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	for i, action := range []string{"status", "off", "status"} {
		r, e := execute(message{Action: "autostart", Value: action})
		if e != nil || r.Error != "" || r.Autostart != (i == 0) {
			t.Fatal(action, r, e)
		}
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart")); !os.IsNotExist(err) {
		t.Fatal("duplicate startup entry")
	}
}

func TestNativeDefault(t *testing.T) {
	if !nativeByDefault("ID=ubuntu\nVERSION_CODENAME=noble\n") || !nativeByDefault("UBUNTU_CODENAME=\"noble\"\n") {
		t.Fatal("missing Ubuntu 24.04 fallback")
	}
	if nativeByDefault("ID=arch\n") || nativeByDefault("VERSION_CODENAME=resolute\n") {
		t.Fatal("unexpected fallback")
	}
}
