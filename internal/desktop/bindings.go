// Package desktop holds the GNU/Linux session adapters and key translations.
// The package also builds on macOS so the protocol tests run on both platforms.
package desktop

import (
	"fmt"
	"micmute/internal/engine"
	"strings"
)

type Send func(engine.Command)

func Backend(env func(string) string) string {
	desk := strings.ToLower(env("XDG_CURRENT_DESKTOP") + ":" + env("XDG_SESSION_DESKTOP") + ":" + env("DESKTOP_SESSION"))
	switch {
	case env("HYPRLAND_INSTANCE_SIGNATURE") != "" || strings.Contains(desk, "hyprland"):
		return "hyprland"
	case env("SWAYSOCK") != "" || strings.Contains(desk, "sway"):
		return "sway"
	case env("XDG_SESSION_TYPE") == "x11":
		return "x11"
	case env("WAYLAND_DISPLAY") != "" || env("XDG_SESSION_TYPE") == "wayland":
		return "portal"
	case env("DISPLAY") != "":
		return "x11"
	default:
		return "manual"
	}
}

func GNOME(env func(string) string) bool {
	for _, part := range strings.Split(strings.ToLower(env("XDG_CURRENT_DESKTOP")+":"+env("XDG_SESSION_DESKTOP")), ":") {
		if part == "gnome" || part == "gnome-classic" {
			return true
		}
	}
	return false
}

func keyParts(combo string) (mods []string, name string) {
	keys := strings.Split(combo, "+")
	name = keys[len(keys)-1]
	if len(name) == 1 {
		name = strings.ToLower(name)
	}
	if alias := map[string]string{"Backquote": "grave", "Space": "space", "Enter": "Return", "Backspace": "BackSpace"}[name]; alias != "" {
		name = alias
	}
	return keys[:len(keys)-1], name
}
func mouse(combo string) int {
	_, name := keyParts(combo)
	if len(name) == 6 && strings.HasPrefix(name, "Mouse") && name[5] >= '3' && name[5] <= '8' {
		return int(name[5] - '0')
	}
	return 0
}

func xButton(n int) int {
	if n == 3 {
		return 2
	}
	return n + 4
}
func HasMouse(c engine.Config) bool {
	return mouse(c.Hold) > 0 || !c.Double && mouse(c.Toggle) > 0
}

func trigger(combo string) string {
	mods, key := keyParts(combo)
	for i, m := range mods {
		mods[i] = strings.ToUpper(m)
		if m == "Super" {
			mods[i] = "LOGO"
		}
	}
	return strings.Join(append(mods, key), "+")
}

// Bindings prints a snippet, leaving the user's compositor configuration untouched.
func Bindings(c engine.Config, target string) (string, error) {
	var err error
	if c, err = c.Validate(); err != nil {
		return "", err
	}
	var out strings.Builder
	bind := func(combo, cmd string, release bool) {
		mods, key := keyParts(combo)
		for i, m := range mods {
			if target == "sway" {
				mods[i] = map[string]string{"Ctrl": "Control", "Alt": "Mod1", "Super": "Mod4", "Shift": "Shift"}[m]
			} else {
				mods[i] = strings.ToUpper(m)
			}
		}
		n := mouse(combo)
		if n > 0 {
			key = fmt.Sprintf("mouse:%d", 271+n)
			if target == "sway" {
				key = fmt.Sprintf("button%d", xButton(n))
			}
		}
		switch target {
		case "hyprland":
			flag := ""
			if release {
				flag = ", { release = true }"
			}
			fmt.Fprintf(&out, "hl.bind(%q, hl.dsp.exec_cmd(%q)%s)\n", strings.Join(append(mods, key), " + "), cmd, flag)
		case "hyprland-legacy":
			flag := ""
			if release {
				flag = "r"
			}
			fmt.Fprintf(&out, "bind%s = %s, %s, exec, %s\n", flag, strings.Join(mods, " "), key, cmd)
		case "sway":
			flag := "--no-repeat"
			if release {
				flag = "--release"
			}
			if n > 0 {
				flag += " --whole-window"
			}
			fmt.Fprintf(&out, "bindsym %s %s exec %s\n", flag, strings.Join(append(mods, key), "+"), cmd)
		}
	}
	switch target {
	case "hyprland":
		out.WriteString("hl.on(\"hyprland.start\", function() hl.exec_cmd(\"micmute background\") end)\n")
	case "hyprland-legacy":
		out.WriteString("exec-once = micmute background\n")
	case "sway":
		out.WriteString("exec micmute background\n")
	case "waybar":
		return `"custom/micmute": {
  "exec": "micmute waybar",
  "return-type": "json",
  "interval": 1,
  "on-click": "micmute toggle",
  "on-click-right": "micmute gui"
}
`, nil
	default:
		return "", fmt.Errorf("укажите hyprland, hyprland-legacy, sway или waybar")
	}
	bind(c.Hold, "micmute ptt down", false)
	bind(c.Hold, "micmute ptt up", true)
	if !c.Double {
		bind(c.Toggle, "micmute ptt toggle", false)
	}
	return out.String(), nil
}
