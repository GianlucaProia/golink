# GoLink: developer commands (GNU make).
#
# Every recipe is a single command, so the file works the same with cmd.exe
# on Windows and with sh on Linux and macOS. The Wolfram targets need
# wolframscript: set WOLFRAMSCRIPT if it is not on the PATH, for example
#   make test-wl WOLFRAMSCRIPT="C:/Program Files/Wolfram Research/WolframScript/wolframscript.exe"

GO            ?= go
WOLFRAMSCRIPT ?= wolframscript
export WOLFRAMSCRIPT

# The Wolfram targets use the kernel chosen by wolframscript. WL picks an
# installed version instead, looked for in the standard folders of Mathematica,
# Wolfram and the Wolfram Engine:
#   make test-wl WL=12.1
#   make test-wl WL=15.0
# For an installation elsewhere set WOLFRAM_DIR to the folder that holds the
# version folders, or KERNEL to the full path of the kernel executable.
WL          ?=
WOLFRAM_DIR ?=
ifneq ($(WL),)
ifeq ($(strip $(KERNEL)),)
KERNEL := $(shell $(GO) run ./tools/dev kernel "$(WL)" "$(WOLFRAM_DIR)")
ifeq ($(strip $(KERNEL)),)
$(error Wolfram Language $(WL) not found: see go run ./tools/dev kernel $(WL), or set WOLFRAM_DIR or KERNEL)
endif
endif
endif
KERNEL ?=
export KERNEL

# The versions make check tests and lints the paclet with, one after the
# other. Change them with make check WL_ALL="12.1 14.3".
WL_ALL ?= 12.1 15.0
LOCAL := $(if $(KERNEL),-local "$(KERNEL)")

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

# Versions of the analysis tools, fixed so that the same code gives the same
# results; update them by hand from time to time.
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK ?= golang.org/x/vuln/cmd/govulncheck@v1.11.0
GOSEC       ?= github.com/securego/gosec/v2/cmd/gosec@v2.31.0

.DEFAULT_GOAL := build
.PHONY: help build demo paclet notebook test check test-go test-wl cover fmt quality lint-wl security bench-gocompile clean

help:
	$(info make            demo executables and dist/GoLink-VERSION.paclet, same as make build)
	$(info make demo       demo executables for all platforms into paclet/GoLink/Resources/bin)
	$(info make paclet     demo, then the .paclet archive in dist/, needs wolframscript)
	$(info make notebook   regenerates the Getting Started notebook from tools/make_notebook.py, needs Python)
	$(info make test       test-go and test-wl)
	$(info make check      test-go, then test-wl and lint-wl on every version of WL_ALL ($(WL_ALL)))
	$(info make test-go    Go tests with coverage, updates .github/badges/coverage.svg)
	$(info make test-wl    paclet tests in the Wolfram Language, updates .github/badges/wolfram-tests.svg)
	$(info make cover      opens the coverage report of the last make test-go in the browser)
	$(info make fmt        formats the Go code)
	$(info make quality    gofmt check, go vet, staticcheck)
	$(info make lint-wl    CodeInspector on the Wolfram Language code, needs wolframscript)
	$(info make bench-gocompile  GoCompile against Go by hand and Compile, on the Mandelbrot set)
	$(info make security   govulncheck for known vulnerabilities, gosec for code analysis)
	$(info make clean      removes dist/, coverage files, demo executables and test results)
	$(info Wolfram targets on an installed version: make test-wl WL=12.1 (or KERNEL=path of the kernel))
	@cd .

build: paclet

demo:
	$(GO) run ./tools/builddemo

paclet: demo
	$(WOLFRAMSCRIPT) -file tools/build_and_test.wl $(LOCAL) paclet

notebook:
	$(PYTHON) tools/make_notebook.py

test: test-go test-wl

# one make for each version, since KERNEL is chosen when the Makefile is read
check: test-go $(addprefix test-wl-,$(WL_ALL)) $(addprefix lint-wl-,$(WL_ALL))

test-wl-%:
	$(MAKE) test-wl WL=$*

lint-wl-%:
	$(MAKE) lint-wl WL=$*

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
	$(GO) run $(STATICCHECK) ./...

# through tools/dev, which reads the summary line: with 12.1 the exit code of
# wolframscript is always 0
lint-wl:
	$(GO) run ./tools/dev lint-wl

# after make test-wl, which installs the paclet
bench-gocompile:
	$(WOLFRAMSCRIPT) -file tools/bench_gocompile.wl $(LOCAL)

security:
	$(GO) run $(GOVULNCHECK) ./...
	$(GO) run $(GOSEC) -quiet -exclude-dir=tools ./...

clean:
	$(GO) run ./tools/dev clean
