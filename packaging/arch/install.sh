#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ "$(id -u)" -eq 0 ]; then
 echo "Запустите установку из своей учётной записи без sudo." >&2
 exit 1
fi
if [ "$(uname -s)-$(uname -m)" != "Linux-$(cat arch)" ]; then
 echo "Этот архив собран для Linux $(cat arch)." >&2
 exit 1
fi
for exe in pactl gjs; do
 if ! command -v "$exe" >/dev/null; then
  echo "Отсутствует $exe. Установите pactl, gjs, GTK 4 и WebKitGTK 6.0." >&2
  exit 1
 fi
done
gjs -c "imports.gi.versions.Gtk='4.0'; imports.gi.versions.WebKit='6.0'; const WK=imports.gi.WebKit; const Gtk=imports.gi.Gtk;" || {
 echo "Для окна настроек установите webkitgtk-6.0." >&2
 exit 1
}
uuid=micmute@io.micmute.desktop
bin="$HOME/.local/bin"
data="${XDG_DATA_HOME:-$HOME/.local/share}"
ext="$data/gnome-shell/extensions/$uuid"
mkdir -p "$bin" "$data/applications" "$data/icons/hicolor/scalable/apps" "$ext"
install -m755 micmute "$bin/micmute"
install -m644 extension.js metadata.json "$ext"
install -m644 micmute.svg "$data/icons/hicolor/scalable/apps/io.micmute.MicMute.svg"
# Use an absolute command so launching from the overview works without a custom PATH.
desktop="$data/applications/io.micmute.MicMute.desktop"
while IFS= read -r line;do
 case "$line" in
 Exec=*) printf 'Exec="%s/micmute" gui\n' "$bin";;
 *) printf '%s\n' "$line";;
 esac
done < io.micmute.MicMute.desktop > "$desktop"
echo "Установлено в $bin/micmute. Настройки доступны в меню приложений."
case "${XDG_CURRENT_DESKTOP:-}" in
 *GNOME*) echo "Войдите в сеанс заново и включите «Автозапуск и значок на панели GNOME» в MicMute." ;;
 *) echo "Для запуска выполните $bin/micmute gui" ;;
esac
