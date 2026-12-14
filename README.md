# MicMute

Включайте и выключайте микрофон одним нажатием или удерживайте клавишу, пока говорите.

## macOS · Homebrew

```sh
brew install --cask thismixer/tap/micmute
open -a MicMute
```

## Arch Linux · AUR

```sh
yay -S micmute
micmute gui
```

В GNOME после установки войдите в сеанс заново. Команда `micmute autostart on` включит расширение, значок на панели и горячие клавиши.

## Основные команды

| Команда | Действие |
| --- | --- |
| `micmute gui` | Открыть настройки |
| `micmute tui` | Открыть панель в терминале |
| `micmute status` | Проверить состояние микрофона |
| `micmute devices` | Показать входы и их ID |
| `micmute device ID` | Выбрать вход. Для системного укажите `default` |
| `micmute doctor` | Проверить горячие клавиши и состояние входа |
| `micmute mouse-map` | Посмотреть варианты настройки мыши для GNOME Wayland |
| `micmute mute` | Выключить микрофон |
| `micmute unmute` | Включить микрофон |
| `micmute toggle` | Переключить микрофон |
| `micmute keys` | Показать горячие клавиши |
| `micmute bind hold Mouse4` | Назначить боковую кнопку мыши для удержания |
| `micmute bind toggle Backquote` | Назначить клавишу Ё для переключения |
| `micmute autostart on` | Запускать в фоне при входе в систему |
| `micmute autostart off` | Отключить автозапуск |
| `micmute autostart status` | Проверить автозапуск |
| `micmute help` | Показать все команды |
