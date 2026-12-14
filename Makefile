.PHONY: build test macos arch
build:
	go build -o build/micmute .
test:
	go test -race ./...
	go vet ./...
	node --check ui/app.js
	node ui/app.test.mjs
	node --check ui/gtk.js
	node --check ui/native.js
	node packaging/gnome/extension.test.mjs
macos:
	./packaging/macos/build.sh
arch:
	./packaging/arch/build.sh

.PHONY: source release
source:
	./packaging/source.sh
release:
	./packaging/release.sh
