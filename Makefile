# hyperplot developer tasks. Every target is a thin wrapper around a plain
# go/node command, so you can always run the command directly instead.
# Requires a POSIX shell (Git Bash works on Windows).

# Per-machine settings, such as PYTHON and PYTHON_OLDEST below, go in an
# optional local.mk (ignored by git), so plain `make check` works.
-include local.mk

GO        ?= go
# The Python example needs only the standard library (Python 3.10+). On
# Windows, where the interpreter is often just `python`: make PYTHON=python
PYTHON    ?= python3
# The oldest Python CI tests, on Linux. `make check` runs the Python
# suites with it as well, because what differs between Python versions,
# and between glibc and other C libraries (strftime, for one), only shows
# there. On Windows, WSL's Python works (the leading env lets a 32-bit
# make find wsl.exe):
#   PYTHON_OLDEST = env wsl -d Ubuntu env PYTHONDONTWRITEBYTECODE=1 python3.10
PYTHON_OLDEST ?= python3.10
PKGS      ?= ./...
FUZZTIME  ?= 30s
BENCHTIME ?= 1s
COVERFILE ?= coverage.out
# The linters at the versions CI runs, built by go run (cached after the
# first run). Keep in step with the env block of
# .github/workflows/ci.yml; docs/wiring_test.go checks they agree.
STATICCHECK_VERSION   := 2026.2.2
GOLANGCI_LINT_VERSION := v2.15.0
GOFUMPT_VERSION       := v0.12.0
GOFUMPT       ?= $(GO) run mvdan.cc/gofumpt@$(GOFUMPT_VERSION)
STATICCHECK   ?= $(GO) run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
GOLANGCI_LINT ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help.
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: test
test: ## Run Go, client, Python, Node and checker tests, then the conformance checks.
	$(GO) test $(PKGS)
	$(MAKE) --no-print-directory client
	$(MAKE) --no-print-directory py
	$(MAKE) --no-print-directory nodeex
	$(MAKE) --no-print-directory conformance

# The Python and Node example servers and the checker are not Go packages,
# so go test ./... skips them. Their tests compare against files the Go
# side owns (spec/spec.md Appendix B, spec/conformance/, client/), so a
# change there can break them: run them with every test run.
# docs/wiring_test.go fails if a suite stops being run here or in CI.
.PHONY: py
py: ## Run the Python tests (unittest in examples/python and spec/hpcheck).
	$(PYTHON) -m unittest discover examples/python
	$(PYTHON) -m unittest discover spec/hpcheck

.PHONY: py-oldest
py-oldest: ## Run the Python tests on the oldest Python CI tests (PYTHON_OLDEST, 3.10).
	$(PYTHON_OLDEST) -c "import sys; v = sys.version_info[:2]; assert v == (3, 10), 'PYTHON_OLDEST is %d.%d, not 3.10' % v"
	$(PYTHON_OLDEST) -m unittest discover examples/python
	$(PYTHON_OLDEST) -m unittest discover spec/hpcheck

# Like the client, node --test must run inside the directory.
.PHONY: nodeex
nodeex: ## Run the Node example tests (node --test in examples/node).
	cd examples/node && node --test

# The checker (spec/hpcheck) against what the example tests cannot see:
# the files the Python and Node fixture renderers write, the gallery's
# and the variants' static exports (every chart kind, checked with the
# universal rules; index*.html and the other schemes hold the same charts),
# and the dashboard, variants, Python and Node servers over HTTP, each
# started on a free port by --spawn and stopped afterwards. The Go servers
# are built rather than run with go run, so stopping one stops the server
# and not only go run. The
# output goes to a scratch directory that is removed afterwards; pwd -W
# turns it into a path the Windows Python can start a program from.
# HPREQUIRE is what both renderers must draw (docs/wiring_test.go holds it
# and those of one renderer alone).
HPCHECK   = $(PYTHON) spec/hpcheck/hpcheck.py
HPREQUIRE = line-time,empty,bars-band,escaping,collisions,scatter-xy,waterfall-band,box-band,candle-time,series-class,annotations-time,annotations-linear,bubble-xy,annotations-shape,cells-xy,dot-symbols-xy,log-y,log-x,bins-linear,bins-time,pie-el,hbar-el,funnel-el,treemap-el,bullet-band,bullet-el,gauge-el,heatmap-el
# What the Node renderer draws beyond the shared list.
HPREQUIRE_NODE = $(HPREQUIRE),dot-keys-xy,dot-keys-x
# What the Python renderer draws beyond it, until the Node one draws them too.
HPREQUIRE_PYTHON = $(HPREQUIRE),radar-el,units-el,dumbbell-band,slope-band,diverging-band

.PHONY: conformance
conformance: ## Check the Python and Node fixture output, the gallery and variants exports and the dashboard, variants, Python and Node servers with hpcheck.
	$(HPCHECK) fixtures
	@set -e; out="$$(mktemp -d)"; trap 'rm -rf "$$out"' EXIT; \
	out="$$(cd "$$out" && { pwd -W 2>/dev/null || pwd; })"; \
	set -x; \
	$(PYTHON) examples/python/render_fixtures.py "$$out/python"; \
	$(HPCHECK) fixtures --out "$$out/python" --require $(HPREQUIRE_PYTHON); \
	node examples/node/render-fixtures.mjs "$$out/node"; \
	$(HPCHECK) fixtures --out "$$out/node" --require $(HPREQUIRE_NODE); \
	$(GO) run ./examples/gallery -out "$$out/gallery"; \
	$(HPCHECK) file "$$out/gallery/index.html" "$$out/gallery/light.html" "$$out/gallery/dark.html"; \
	$(GO) run ./examples/variants -out "$$out/variants" -now 2026-03-03T14:20:30Z -utc; \
	$(HPCHECK) file "$$out/variants/line.html" "$$out/variants/area.html" "$$out/variants/bar.html" "$$out/variants/horizontal.html" \
		"$$out/variants/histogram.html" "$$out/variants/waterfall.html" "$$out/variants/box.html" "$$out/variants/candle.html" \
		"$$out/variants/pie.html" "$$out/variants/funnel.html" "$$out/variants/treemap.html" "$$out/variants/bullet.html" "$$out/variants/gauge.html" "$$out/variants/heatmap.html" "$$out/variants/radar.html" "$$out/variants/units.html" "$$out/variants/dumbbell.html" "$$out/variants/slope.html" "$$out/variants/diverging.html" "$$out/variants/scatter.html" "$$out/variants/annotations.html" "$$out/variants/compact.html"; \
	$(GO) build -o "$$out/dashboard.exe" ./examples/dashboard; \
	$(HPCHECK) server http://127.0.0.1:8080 --config spec/hpcheck/targets/dashboard.json \
		--spawn "$$out/dashboard.exe -addr 127.0.0.1:{port}"; \
	$(GO) build -o "$$out/variants.exe" ./examples/variants; \
	$(HPCHECK) server http://127.0.0.1:8080 --config spec/hpcheck/targets/variants.json \
		--spawn "$$out/variants.exe -addr 127.0.0.1:{port}"; \
	$(HPCHECK) server http://127.0.0.1:8080 --config examples/python/hpcheck.json \
		--spawn "$(PYTHON) examples/python/server.py --addr 127.0.0.1:{port}"; \
	$(HPCHECK) server http://127.0.0.1:8080 --config examples/node/hpcheck.json \
		--spawn "node examples/node/server.mjs --addr 127.0.0.1:{port}"

# node --test must run inside client/: from the repository root it finds
# no test files and passes without running the client suite.
.PHONY: client
client: ## Run the client tests (node --test in client/).
	cd client && node --test

# The size check minifies with the terser devDependency (run `npm ci` in
# client/ first; otherwise npx downloads the same version) and fails when
# a script is over its budget (docs/DESIGN.md, "Size budget").
.PHONY: size
size: ## Check the client scripts' minified and gzipped sizes against their budgets (needs npm ci in client/).
	cd client && npm run size

# The real-browser tests build and run the Go examples, start the Python
# and Node examples (with $(PYTHON) and node), and drive an installed
# Chrome (CHROME_PATH) through playwright-core, a dev-only dependency: run
# `npm ci` in client/ first. client/browser/examples.browser.mjs and
# variants*.browser.mjs open every example. Not part of `make test`.
.PHONY: browser
browser: ## Run the real-browser tests, every example included (needs Chrome, and npm ci in client/).
	cd client && PYTHON=$(PYTHON) npm run test:browser

.PHONY: race
race: ## Run Go tests with the race detector (needs cgo).
	$(GO) test -race $(PKGS)

.PHONY: vet
vet: ## Run go vet.
	$(GO) vet $(PKGS)

# The same checks as the first steps of the CI lint job. git grep
# --untracked also covers new files that are not committed yet.
.PHONY: hygiene
hygiene: ## Check LF line endings, zero dependencies and a tidy go.mod.
	@cr="$$(printf '\r')"; \
	if git grep -lI --untracked -e "$$cr" -- . ; then \
		echo "CRLF line endings found in the files above."; exit 1; \
	fi
	@deps="$$($(GO) list -m all | tail -n +2)"; \
	if [ -n "$$deps" ]; then \
		echo "hyperplot must depend only on the standard library. Found:"; \
		echo "$$deps"; exit 1; \
	fi
	$(GO) mod tidy -diff

.PHONY: lint
lint: hygiene ## Run hygiene, check formatting, then go vet, staticcheck and golangci-lint.
	@unformatted="$$($(GOFUMPT) -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofumpt: these files need formatting (run 'make fmt'):"; \
		echo "$$unformatted"; exit 1; \
	fi
	$(GO) vet $(PKGS)
	$(STATICCHECK) $(PKGS)
	$(GOLANGCI_LINT) run

.PHONY: fmt
fmt: ## Format all Go files with gofumpt.
	$(GOFUMPT) -w .

.PHONY: fuzz
fuzz: ## Run every fuzz target for FUZZTIME each (default 30s).
	@set -e; for pkg in $$($(GO) list $(PKGS)); do \
		for target in $$($(GO) test -list '^Fuzz' $$pkg | grep '^Fuzz' || true); do \
			echo "==> $$pkg $$target"; \
			$(GO) test $$pkg -run '^$$' -fuzz "^$$target$$" -fuzztime $(FUZZTIME); \
		done; \
	done

# The examples' preview/ SVGs (the pictures in the recipe READMEs) come
# from the same renderer, so a renderer change rewrites them too. Only the
# packages that have a preview/ directory define -update, so they are
# listed rather than passed as ./examples/...: go test fails a package
# that does not know the flag.
PREVIEW_PKGS = $(patsubst %/preview/,./%,$(wildcard examples/*/preview/ examples/*/*/preview/))

.PHONY: golden
golden: ## Regenerate golden SVG files in plot/testdata/ and the examples' preview SVGs, then review the diff.
	$(GO) test ./plot -run Golden -update
	$(GO) test $(PREVIEW_PKGS) -run Preview -update
	@echo "Golden files updated. Review them with: git diff --text plot/testdata/ examples/"

.PHONY: bench
bench: ## Run benchmarks with allocation stats.
	$(GO) test -run '^$$' -bench . -benchmem -benchtime $(BENCHTIME) $(PKGS)

.PHONY: cover
cover: ## Run tests with coverage and write cover.html.
	$(GO) test -covermode=atomic -coverprofile=$(COVERFILE) $(PKGS)
	$(GO) tool cover -func=$(COVERFILE) | tail -n 1
	$(GO) tool cover -html=$(COVERFILE) -o cover.html

.PHONY: demo
demo: ## Run the live dashboard example on http://localhost:8080.
	$(GO) run ./examples/dashboard

# check mirrors the CI jobs on one machine and one Go version, including
# the real-browser tests (so it needs Chrome and `npm ci` in client/), the
# linters at CI's versions, and the Python suites on both the local Python
# and the oldest one CI tests (PYTHON_OLDEST). CI also runs the tests on
# Linux, Windows and macOS with Go 1.24.x and stable, the client and Node
# example tests on two Node versions, and a fuzz smoke test (make fuzz).
# go vet's stdversion check flags standard library use newer than go.mod's
# Go 1.24.
.PHONY: check
check: lint ## Run the CI checks locally, except the fuzz smoke test and the OS/Go matrix.
	@before="$$(git status --porcelain --untracked-files=all -- plot/testdata)"; \
	$(GO) test -race $(PKGS) || exit 1; \
	after="$$(git status --porcelain --untracked-files=all -- plot/testdata)"; \
	if [ "$$before" != "$$after" ]; then \
		echo "Tests changed files under plot/testdata/. Run 'make golden', review and commit the result."; \
		exit 1; \
	fi
	$(GO) test -run '^$$' -bench . -benchtime 1x $(PKGS)
	$(MAKE) --no-print-directory client
	$(MAKE) --no-print-directory size
	$(MAKE) --no-print-directory py
	$(MAKE) --no-print-directory py-oldest
	$(MAKE) --no-print-directory nodeex
	$(MAKE) --no-print-directory conformance
	$(MAKE) --no-print-directory browser
