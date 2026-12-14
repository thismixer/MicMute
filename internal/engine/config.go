package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Input  string `json:"input,omitempty"`
	Hold   string `json:"hold"`
	Toggle string `json:"toggle"`
	Double bool   `json:"double"`
}

func (c Config) Bindings() Config {
	c.Input = ""
	return c
}

func Defaults() Config {
	return Config{Hold: "Ctrl+Alt+Space", Toggle: "Ctrl+Alt+M"}
}

func Shortcut(raw string) (string, error) {
	var key string
	mods := map[string]bool{}
	for _, piece := range strings.Split(raw, "+") {
		p := strings.ToUpper(strings.TrimSpace(piece))
		switch p {
		case "COMMAND", "CMD", "META", "SUPER":
			p = "SUPER"
		case "OPTION", "ALT":
			p = "ALT"
		case "CONTROL", "CTRL":
			p = "CTRL"
		case "SHIFT":
		default:
			if key != "" {
				return "", errors.New("выберите одну основную клавишу")
			}
			switch p {
			case "BACKQUOTE", "GRAVE", "`", "Ё":
				key = "Backquote"
			case "MIDDLE":
				key = "Mouse3"
			case "BACK":
				key = "Mouse4"
			case "FORWARD":
				key = "Mouse5"
			case "MOUSE3", "MOUSE4", "MOUSE5", "MOUSE6", "MOUSE7", "MOUSE8":
				key = "Mouse" + p[5:]
			case "SPACE":
				key = "Space"
			case "RETURN", "ENTER":
				key = "Enter"
			case "TAB":
				key = "Tab"
			case "BACKSPACE":
				key = "Backspace"
			case "LEFT", "RIGHT", "UP", "DOWN":
				key = p[:1] + strings.ToLower(p[1:])
			default:
				n, _ := strconv.Atoi(strings.TrimPrefix(p, "F"))
				if (len(p) == 1 && strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", p)) || (n >= 1 && n <= 19 && p == "F"+strconv.Itoa(n)) {
					key = p
				} else {
					return "", errors.New("допустимы A–Z, 0–9, F1–F19, Backquote, Mouse3–Mouse8, Space, Enter, Tab, Backspace и стрелки")
				}
			}
			continue
		}
		if mods[p] {
			return "", errors.New("модификатор указан дважды")
		}
		mods[p] = true
	}
	if key == "" {
		return "", errors.New("добавьте основную клавишу")
	}
	var parts []string
	for _, m := range []string{"Ctrl", "Alt", "Shift", "Super"} {
		if mods[strings.ToUpper(m)] {
			parts = append(parts, m)
		}
	}
	return strings.Join(append(parts, key), "+"), nil
}

func (c Config) Validate() (Config, error) {
	var err error
	if c.Hold, err = Shortcut(c.Hold); err != nil {
		return c, err
	}
	if c.Toggle, err = Shortcut(c.Toggle); err != nil {
		return c, err
	}
	if c.Hold == c.Toggle && !c.Double {
		return c, errors.New("назначьте разные клавиши или включите двойное нажатие")
	}
	return c, nil
}

func Load(path string) (Config, error) {
	c := Defaults()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return Defaults(), fmt.Errorf("проверьте %s: %w", path, err)
	}
	return c.Validate()
}

func Save(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".shortcuts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
