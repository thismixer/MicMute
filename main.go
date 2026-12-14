package main

import (
	"encoding/json"
	"fmt"
	"micmute/internal/engine"
	"os"
	"runtime"
	"strings"
)

const version = "0.4.1"

var platformCommand func([]string) (bool, error)

var color bool

func paint(code, text string) string {
	if !color {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}
func printHelp() {
	fmt.Println(paint("1;36", "MicMute") + "  " + version + "   Управление системным микрофоном")
	fmt.Println(`
  micmute gui                   Окно настроек и индикатор
  micmute tui                   Интерактивная панель в терминале
  micmute status [--json]       Текущий вход и состояние
  micmute doctor                Проверить службу и нажатия
  micmute devices               Доступные микрофоны
  micmute device ID             Выбрать микрофон для MicMute
  micmute device default        Следовать за системным входом
  micmute mute | unmute         Выключить или включить
  micmute toggle                Переключить
  micmute keys                  Показать горячие клавиши
  micmute bind hold F8          Говорить, пока клавиша нажата
  micmute bind hold Mouse4      Удерживать боковую кнопку мыши
  micmute bind toggle Backquote Назначить клавишу ` + "`" + ` / Ё
  micmute bind toggle Ctrl+M    Переключать одним нажатием
  micmute double on | off       Дважды нажать клавишу удержания
  micmute autostart on|off|status  Запуск при входе в систему
  micmute reset                 Сочетания по умолчанию

  Можно использовать Ctrl, Alt, Shift, Super (Cmd на Mac), A–Z,
  0–9, F1–F19, стрелки, Space, Backspace, Tab, Enter, Backquote, Mouse3–Mouse8.
  --json доступен для команд состояния и настроек.`)
	if runtime.GOOS == "linux" {
		fmt.Println(`
  micmute mouse-map [eventN]    Посмотреть правило для боковых кнопок GNOME
  micmute mouse-map install [eventN]  Установить и проверить правило
  micmute enable-panel          Включить индикатор GNOME
  micmute daemon                Фоновая служба и значок в трее
  micmute ptt down|up|toggle    Нажатие и отпускание для композитора
  micmute bindings <тип>        hyprland, hyprland-legacy, sway, waybar
  micmute waybar                Состояние микрофона для Waybar

  GNOME Wayland может отдавать боковые кнопки активному окну.
  Назначьте Mouse4 или Mouse5. Команда micmute mouse-map покажет
  правило. Оно заменяет назначенные кнопки на F13/F14 у всех мышей
  той же модели даже при закрытом MicMute. Для установки с sudo
  и проверки базы выполните от обычного пользователя
    micmute mouse-map install
  Перезагрузитесь. Для отмены уберите файл 90-micmute.hwdb из
  /etc/udev/hwdb.d, повторите sudo systemd-hwdb update и перезагрузитесь.`)
	}
}
func combo(s string) string {
	if runtime.GOOS == "darwin" {
		return strings.NewReplacer("Super", "⌘", "Alt", "⌥", "Shift", "⇧", "Ctrl", "⌃", "+", " ").Replace(s)
	}
	return strings.ReplaceAll(s, "+", " + ")
}
func printKeys(cfg engine.Config) {
	t := combo(cfg.Toggle)
	if cfg.Double {
		t = "2 × " + combo(cfg.Hold)
	}
	fmt.Printf("%s   Горячие клавиши\n\n  Удерживать     %s\n  Переключить    %s\n", paint("1;36", "MicMute"), paint("1", combo(cfg.Hold)), paint("1", t))
}
func parse(args []string) (message, error) {
	if len(args) == 0 {
		return message{Action: "gui"}, nil
	}
	m := message{Action: args[0]}
	switch m.Action {
	case "doctor", "devices", "status", "toggle", "mute", "unmute", "keys", "reset", "gui", "tui", "help", "-h", "--help", "version", "--version", "panel", "background":
		if len(args) == 1 {
			return m, nil
		}
	case "device":
		if len(args) == 2 && args[1] != "" {
			if args[1] != "default" {
				m.Value = args[1]
			}
			return m, nil
		}
	case "bind":
		if len(args) == 3 {
			m.Key = args[1]
			m.Value = args[2]
			return m, nil
		}
	case "autostart":
		if len(args) == 1 {
			m.Value = "status"
			return m, nil
		}
		if len(args) == 2 && (args[1] == "on" || args[1] == "off" || args[1] == "status") {
			m.Value = args[1]
			return m, nil
		}
	case "double":
		if len(args) == 2 {
			m.Value = args[1]
			return m, nil
		}
	}
	return message{}, fmt.Errorf("проверьте параметры команды. Справка: micmute help")
}
func run() error {
	stat, _ := os.Stdout.Stat()
	color = stat != nil && stat.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	var args []string
	asJSON := false
	for _, a := range os.Args[1:] {
		if a == "--json" {
			asJSON = true
		} else if !strings.HasPrefix(a, "-psn_") {
			args = append(args, a)
		}
	}
	if platformCommand != nil {
		if ok, err := platformCommand(args); ok {
			return err
		}
	}
	m, err := parse(args)
	if err != nil {
		return err
	}
	switch m.Action {
	case "tui":
		return terminal()
	case "background":
		return background()
	case "gui":
		return gui()
	case "panel":
		return panel()
	case "help", "--help", "-h":
		printHelp()
		return nil
	case "version", "--version":
		fmt.Println("MicMute", version)
		return nil
	}
	doctor := m.Action == "doctor"
	if doctor {
		m.Action = "status"
	}
	res, err := execute(m)
	if err != nil {
		return err
	}
	if asJSON {
		if err = json.NewEncoder(os.Stdout).Encode(res); err != nil {
			return err
		}
	}
	if doctor && !asJSON {
		printDoctor(res)
		return nil
	}
	if res.Error != "" {
		return fmt.Errorf("%s", res.Error)
	}
	if asJSON {
		return nil
	}
	switch m.Action {
	case "devices":
		for _, input := range res.Inputs {
			mark := " "
			if input.ID == res.Config.Input || (res.Config.Input == "" && input.Default) {
				mark = "*"
			}
			label := plain(input.Name)
			if input.Default {
				label += " (системный)"
			}
			fmt.Printf("%s %s  %s\n", mark, label, paint("36", plain(input.ID)))
		}
	case "autostart":
		if res.Autostart {
			fmt.Println("Автозапуск включён")
		} else {
			fmt.Println("Автозапуск выключен")
		}
	case "keys", "bind", "double", "reset":
		printKeys(res.Config)
		if !res.Online {
			fmt.Println(paint("2", "  Сочетания заработают после запуска MicMute."))
		}
		if res.KeyError != "" {
			fmt.Println(paint("33", res.KeyError))
		}
	default:
		status := paint("32;1", "●  Включён")
		if res.Muted {
			status = paint("31;1", "⊘  Выключен")
		}
		fmt.Printf("%s   %s   %s\n", paint("36;1", "MicMute"), status, plain(res.Name))
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, paint("31;1", "MicMute")+"  "+err.Error())
		os.Exit(1)
	}
}

func printDoctor(r response) {
	printKeys(r.Config)
	fmt.Printf("  Нажатий с запуска службы    %d\n", r.ShortcutPresses)
	backend := r.Backend
	if !r.Online {
		backend = "не запущена"
		if runtime.GOOS == "linux" && strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "gnome") {
			backend += " · micmute enable-panel"
		} else {
			backend += " · micmute gui"
		}
	} else if backend == "" {
		backend = runtime.GOOS
	}
	fmt.Println("  Служба       ", plain(backend))
	if r.KeyError != "" {
		fmt.Println("  Клавиши      ", plain(r.KeyError))
	}
	if r.Recording != "" {
		fmt.Println("  Запись сочетания активна")
	}
	if backend == "gnome" {
		for _, n := range []string{"4", "5"} {
			if (strings.HasSuffix(r.Config.Hold, "Mouse"+n) || (!r.Config.Double && strings.HasSuffix(r.Config.Toggle, "Mouse"+n))) && !strings.Contains(r.MouseMap, n) {
				fmt.Printf("  Mouse%s · нет активного правила для других окон. Проверка — micmute mouse-map\n", n)
			}
		}
	}
	if r.MouseMap != "" {
		fmt.Println("  Правило hwdb · кнопки", plain(r.MouseMap))
	}
	if r.Indicator != "" {
		fmt.Println("  Лампочка     ", plain(r.Indicator))
	}
	if r.Problem != "" || r.Error != "" {
		issue := r.Problem
		if issue == "" {
			issue = r.Error
		}
		fmt.Println("  Вход         ", plain(issue))
		return
	}
	state := "включён"
	if r.Muted {
		state = "выключен"
	}
	fmt.Printf("  Вход          %s · %s\n", plain(r.Name), state)
}
