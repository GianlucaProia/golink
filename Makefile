# GoLink: developer commands (GNU make).
#
# Every recipe is a single command, so the file works the same with cmd.exe
# on Windows and with sh on Linux and macOS. The Wolfram targets need
# wolframscript: set WOLFRAMSCRIPT if it is not on the PATH, for example
#   make test-wl WOLFRAMSCRIPT="C:/Program Files/Wolfram Research/WolframScript/wolframscript.exe"

GO            ?= go
WOLFRAMSCRIPT ?= wolframscript
export WOLFRAMSCRIPT

# Python, only for make notebook
ifeq ($(OS),Windows_NT)
PYTHON ?= python
else
PYTHON ?= python3
endif

MODULE   := github.com/GianlucaProia/golink
COVERPKG := $(MODULE),$(MODULE)/wxf,$(MODULE)/internal/transport
# go test -race needs cgo and a C compiler: make test-go RACE=-race
RACE     ?=

.DEFAULT_GOAL := build
.PHONY: help build demo paclet notebook test test-go test-wl cover fmt quality lint-wl security clean

help:
	$(info make            demo executables and dist/GoLink-VERSION.paclet, same as make build)
	$(info make demo       demo executables for all platforms into paclet/GoLink/Resources/bin)
	$(info make paclet     demo, then the .paclet archive in dist/, needs wolframscript)
	$(info make notebook   regenerates the Getting Started notebook from tools/make_notebook.py, needs Python)
	$(info make test       test-go and test-wl)
	$(info make test-go    Go tests with coverage, updates .github/badges/coverage.svg)
	$(info make test-wl    paclet tests in the Wolfram Language, updates .github/badges/wolfram-tests.svg)
	$(info make cover      opens the coverage report of the last make test-go in the browser)
	$(info make fmt        formats the Go code)
	$(info make quality    gofmt check, go vet, staticcheck)
	$(info make lint-wl    CodeInspector on the Wolfram Language code, needs wolframscript)
	$(info make security   govulncheck for known vulnerabilities, gosec for code analysis)
	$(info make clean      removes dist/, coverage files, demo executables and test results)
	@cd .

build: paclet

demo:
	$(GO) run ./tools/builddemo

paclet: demo
	$(WOLFRAMSCRIPT) -file tools/build_and_test.wl paclet

notebook:
	$(PYTHON) tools/make_notebook.py

test: test-go test-wl

test-go:
	$(GO) test $(RACE) -count=1 -covermode=atomic -coverprofile=coverage.out -coverpkg=$(COVERPKG) ./...
	$(GO) run ./tools/dev coverage coverage.out .github/badges/coverage.svg

test-wl: demo
	$(GO) run ./tools/dev test-wl .github/badges/wolfram-tests.svg

cover:
	$(GO) tool cover -html=coverage.out

fmt:
	$(GO) fmt ./...

quality:
	$(GO) run ./tools/dev fmtcheck
	$(GO) vet ./...
	$(GO) run honnef.co/go/tools/cmd/staticcheck@latest ./...

lint-wl:
	$(WOLFRAMSCRIPT) -file tools/lint.wl

security:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...
	$(GO) run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -exclude-dir=tools ./...

clean:
	$(GO) run ./tools/dev clean
