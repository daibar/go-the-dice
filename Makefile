PREFIX ?= $(HOME)/.local

.PHONY: all test test-web web serve install clean
all: test gdice web

test:
	go vet ./...
	go test ./...

test-web:
	node --test web/*.test.js
	PATH="$$(go env GOROOT)/lib/wasm:$$(go env GOROOT)/misc/wasm:$$PATH" GOOS=js GOARCH=wasm go test -exec=go_js_wasm_exec ./cmd/web

gdice: $(shell find cmd/gdice internal -name '*.go')
	go build -trimpath -ldflags='-s -w' -o gdice ./cmd/gdice

# dist/ is the whole web app: plain files for any static host
web:
	mkdir -p dist
	cp $(filter-out %.test.js,$(wildcard web/*)) dist/
	cat "$$(go env GOROOT)"/*/wasm/wasm_exec.js > dist/go.js
	GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o dist/dice.wasm ./cmd/web

serve: web
	cd dist && python3 -m http.server 8000

install: gdice
	install -D -m 755 gdice $(PREFIX)/bin/gdice

clean:
	rm -rf dist gdice
