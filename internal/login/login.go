// Package login manages only the per-user entry created by MicMute.
package login

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const marker = "Managed by MicMute"

type Entry struct {
	Path string
	body string
}

func New(platform, home, config, exe string) (Entry, error) {
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\n\r\x00") {
		return Entry{}, errors.New("недопустимый путь к MicMute")
	}
	switch platform {
	case "linux":
		if !filepath.IsAbs(config) {
			return Entry{}, errors.New("не найден каталог настроек")
		}
		// Desktop entries have two escaping levels: a quoted Exec argument
		// followed by the desktop file's string escape rules.
		arg := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`", "%", "%%").Replace(exe)
		arg = strings.ReplaceAll(arg, "\\", "\\\\")
		return Entry{filepath.Join(config, "autostart", "io.micmute.MicMute.desktop"),
			"[Desktop Entry]\n# " + marker + "\nType=Application\nName=MicMute\nIcon=io.micmute.MicMute\nExec=\"" + arg + "\" background\nNotShowIn=GNOME;\nTerminal=false\n"}, nil
	case "darwin":
		if !filepath.IsAbs(home) {
			return Entry{}, errors.New("не найден домашний каталог")
		}
		var arg bytes.Buffer
		if err := xml.EscapeText(&arg, []byte(exe)); err != nil {
			return Entry{}, err
		}
		return Entry{filepath.Join(home, "Library", "LaunchAgents", "io.micmute.desktop.plist"), fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- %s -->
<plist version="1.0">
<dict>
  <key>Label</key><string>io.micmute.desktop</string>
  <key>ProgramArguments</key>
  <array><string>%s</string><string>background</string></array>
  <key>RunAtLoad</key><true/>
  <key>LimitLoadToSessionType</key><string>Aqua</string>
</dict>
</plist>
`, marker, arg.String())}, nil
	}
	return Entry{}, errors.New("автозапуск недоступен")
}

func (e Entry) read() (string, error) {
	info, err := os.Lstat(e.Path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("проверьте файл автозапуска %s", e.Path)
	}
	data, err := os.ReadFile(e.Path)
	if err != nil {
		return "", err
	}
	if !bytes.Contains(data, []byte(marker)) {
		return "", fmt.Errorf("найдена сторонняя запись автозапуска в %s", e.Path)
	}
	return string(data), nil
}

func (e Entry) Enabled() (bool, error) {
	body, err := e.read()
	if err != nil || body == "" {
		return false, err
	}
	for _, line := range strings.Split(body, "\n") {
		switch strings.TrimSpace(line) {
		case "Hidden=true", "X-GNOME-Autostart-enabled=false":
			return false, nil
		}
	}
	return true, nil
}

func (e Entry) Set(on bool) error {
	body, err := e.read()
	if err != nil {
		return err
	}
	if !on {
		if body == "" {
			return nil
		}
		return os.Remove(e.Path)
	}
	if body == e.body {
		return nil
	}
	dir := filepath.Dir(e.Path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".micmute-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(e.body)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), e.Path)
}
