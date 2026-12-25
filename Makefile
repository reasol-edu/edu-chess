.PHONY: build test load e2e dist docs docs-pdf docs-web docs-serve screenshots

# Versión y fecha de la última entrada de CHANGELOG.md («## [0.1.0] - 2026-12-25»).
VERSION  := $(shell grep -m1 -E '^\#\# \[[0-9]' CHANGELOG.md | sed -E 's/^\#\# \[([^]]+)\].*/\1/')
PUB_DATE := $(shell grep -m1 -E '^\#\# \[[0-9]' CHANGELOG.md | sed -E 's/.* - ([0-9]+)-([0-9]+)-([0-9]+)/\3\/\2\/\1/')
LDFLAGS  := -s -w -X main.version=$(VERSION)

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o edu-chess ./cmd/edu-chess

test:
	go vet ./...
	go test -race -short ./...

## 200 partidas a la vez
load:
	go test -count=1 -run TestLoad -v ./internal/web

## Con navegadores de verdad: Node.js, puppeteer (npm i -g puppeteer) y Chrome
e2e:
	node test/e2e.js

## Los paquetes que se descargan, en dist/
dist:
	scripts/package.sh $(VERSION)

## Genera el manual completo: PDF y web.
docs: docs-pdf docs-web

## Manual en PDF (docs/manual/edu-chess-manual.pdf): pandoc (Markdown -> HTML) y pagedjs-cli (Chrome).
docs-pdf:
	@command -v pandoc >/dev/null 2>&1 || { echo "Necesitas pandoc (brew install pandoc)."; exit 1; }
	@command -v npx >/dev/null 2>&1 || { echo "Necesitas Node.js/npx."; exit 1; }
	pandoc -s -f markdown-auto_identifiers --toc --toc-depth=2 \
		--lua-filter=docs/pandoc-admonitions.lua \
		--lua-filter=docs/pandoc-internal-links.lua \
		--metadata title="edu-chess" \
		--metadata subtitle="Ajedrez por Internet para clase y para casa. Manual para jugar y para poner en marcha el servidor" \
		--metadata date="Versión $(VERSION) · $(PUB_DATE)" \
		--metadata lang=es \
		-c assets/theme.css -c assets/print.css \
		-o docs/manual/_build.html \
		docs/manual/index.md docs/manual/[0-9][0-9]-*.md
	cd docs/manual && CHROME="$${PUPPETEER_EXECUTABLE_PATH:-$$(for c in \
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
		"/Applications/Chromium.app/Contents/MacOS/Chromium" \
		"$$(command -v google-chrome)" "$$(command -v chromium)" "$$(command -v chromium-browser)"; do \
		[ -x "$$c" ] && echo "$$c" && break; done)}"; \
		PUPPETEER_EXECUTABLE_PATH="$$CHROME" npx --yes pagedjs-cli _build.html -o edu-chess-manual.pdf

## Web del manual (docs/manual-site/) con MkDocs Material: pip install -r docs/manual/requirements.txt
docs-web:
	@command -v mkdocs >/dev/null 2>&1 || { echo "Necesitas MkDocs Material: pip install -r docs/manual/requirements.txt"; exit 1; }
	MANUAL_COPYRIGHT="edu-chess · versión $(VERSION) · $(PUB_DATE)" mkdocs build --strict -f docs/manual/mkdocs.yml

## Previsualiza la web en http://127.0.0.1:8000
docs-serve:
	MANUAL_COPYRIGHT="edu-chess · versión $(VERSION) · $(PUB_DATE)" mkdocs serve -f docs/manual/mkdocs.yml

## Regenera las capturas del manual: son las de la prueba con navegadores.
screenshots:
	node test/e2e.js docs/manual/img
