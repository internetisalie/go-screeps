SHELL := bash
DXC ?= $(shell command -v dxc 2>/dev/null || echo $(HOME)/.local/bin/dxc)
SPIRV_CROSS ?= $(shell command -v spirv-cross 2>/dev/null || echo $(HOME)/.local/bin/spirv-cross)
GOWAKU_DIR := $(shell go list -m -f '{{.Dir}}' github.com/bankai-tensei/gowaku)
HLSL_INC := $(GOWAKU_DIR)/internal/shadertool/hlsl
SHADER_DIR := internal/iso/shaders
# objects.hlsl is compiled once per object kind with the kind fixed (OBJ_KIND), so each shader
# holds one model: a driver compiles the whole file as one shader many times more slowly. The
# creep (kind 09) is compiled once per role as well (OBJ_FLAGS), for the same reason.
OBJECT_KINDS := 01 02 03 04 05 06 07 08 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24
CREEP_ROLES := 00 01 02 03 04 05 06 07 08 09 10 11
SHADER_FILES := $(SHADER_DIR)/terrain $(foreach k,$(OBJECT_KINDS),$(SHADER_DIR)/objects_k$(k)) \
	$(foreach r,$(CREEP_ROLES),$(SHADER_DIR)/objects_k09_r$(r))

.PHONY: all build test test-unit test-ui test-integration coverage vet vulnerability bench sim-bench shaders snapshot clean run scenario

all: build

run: build
	./go-screeps -local -room W9N7

build:
	go build -o go-screeps ./cmd/go-screeps
	go build -o sim-bench ./cmd/sim-bench

# The tests come in three kinds, each its own CI job. Integration tests are named TestIntegration*:
# they play whole matches or presets for thousands of ticks. The UI tests (internal/ui) set text in
# the Go fonts, so they need no fonts installed.
UI_PKGS := ./internal/ui/...
UNIT_PKGS = $(shell go list ./... | grep -v '/internal/ui')
INTEGRATION := ^TestIntegration

test: vet test-unit test-ui test-integration

# Each benchmark runs once with the unit tests, so a broken benchmark fails here, not in make bench.
test-unit:
	go test -count=1 -skip '$(INTEGRATION)' -bench . -benchtime 1x $(UNIT_PKGS)

test-ui:
	go test -count=1 -skip '$(INTEGRATION)' $(UI_PKGS)

test-integration:
	go test -count=1 -timeout 30m -run '$(INTEGRATION)' ./...

# Coverage of every package by all three kinds of test in one run, so each statement is counted
# once and a package with no tests counts at 0%: coverage.out, test-results.json (go test -json,
# what UniTrack ingests with it), and coverage.txt with a line a package and the total.
coverage:
	go test -json -count=1 -timeout 30m -coverprofile=coverage.out ./... > test-results.json; \
		status=$$?; \
		grep -o '"Package":"[^"]*","Output":"\(ok  \)\?\\t[^"]*coverage: [0-9.]*%' test-results.json \
		| sed 's/"Package":"\([^"]*\)".*coverage: \([0-9.]*%\)/\1 \2/' | sort -k2 -rn > coverage.txt; \
		exit $$status
	go tool cover -func=coverage.out | awk '/^total:/ {print "total " $$NF}' | tee -a coverage.txt

vet:
	go vet ./...

GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
vulnerability:
	$(GOVULNCHECK) ./...

# Build the pinned linter with the project's Go toolchain (export-data compatibility).
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
.PHONY: lint fmt fmt-check
lint:
	$(GOLANGCI_LINT) run ./...
	go run ./cmd/type-spacing

fmt:
	$(GOLANGCI_LINT) fmt ./...
	go run ./cmd/type-spacing -w

# Fails, printing the diff, when a file is not formatted.
fmt-check:
	$(GOLANGCI_LINT) fmt --diff ./...
	go run ./cmd/type-spacing

# Go benchmarks, six runs each, into bench.txt; benchstat prints each one's median and spread.
# To compare two commits, keep one bench.txt and run $(BENCHSTAT) old.txt bench.txt.
BENCHSTAT ?= go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce
bench:
	go test -run '^$$' -bench . -benchmem -count 6 -timeout 30m ./... > bench.txt || { cat bench.txt; exit 1; }
	$(BENCHSTAT) bench.txt

sim-bench:
	go run ./cmd/sim-bench -ticks 4000 -report 1000

# Lua scenario tests (bots/scenarios). bin/scenario is also the "interpreter" for a Lunar
# Lua Tests run configuration with the Lunity framework.
scenario:
	go build -o bin/scenario ./cmd/scenario
	bin/scenario bots/scenarios

shaders: $(foreach s,$(SHADER_FILES),$(s).spv $(s).metal)

# A shader's HLSL between gowaku's prelude and epilogue, as SPIR-V and as Metal.
define spirv_recipe
	@set -euo pipefail; \
	tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	cat "$(HLSL_INC)/prelude.hlsli" "$(HLSL_INC)/blend.hlsli" "$<" "$(HLSL_INC)/epilogue.hlsli" > "$$tmpdir/shader.hlsl"; \
	"$(DXC)" -spirv -fspv-target-env=vulkan1.0 -T ps_6_0 -E main -O3 $(DXC_FLAGS) \
		-fvk-bind-register b0 0 0 0 \
		-fvk-bind-register s0 0 1 0 \
		-fvk-bind-register t0 0 0 1 \
		-fvk-bind-register t1 0 0 2 \
		-fvk-bind-register t2 0 0 3 \
		-fvk-bind-register t3 0 0 4 \
		-fvk-bind-register t4 0 0 5 \
		"$$tmpdir/shader.hlsl" -Fo "$@"
endef

define metal_recipe
	@set -euo pipefail; \
	tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	cat "$(HLSL_INC)/prelude.hlsli" "$(HLSL_INC)/blend.hlsli" "$<" "$(HLSL_INC)/epilogue.hlsli" > "$$tmpdir/shader.hlsl"; \
	"$(DXC)" -spirv -fspv-target-env=vulkan1.0 -T ps_6_0 -E main -O3 $(DXC_FLAGS) \
		-fvk-bind-register b0 0 0 0 \
		-fvk-bind-register t0 0 0 1 \
		-fvk-bind-register t1 0 1 2 \
		-fvk-bind-register t3 0 3 3 \
		"$$tmpdir/shader.hlsl" -Fo "$$tmpdir/shader.spv"; \
	"$(SPIRV_CROSS)" --msl --msl-version 20100 --msl-decoration-binding --output "$@" "$$tmpdir/shader.spv"
endef

$(SHADER_DIR)/terrain.spv: $(SHADER_DIR)/terrain.hlsl
	$(spirv_recipe)

$(SHADER_DIR)/terrain.metal: $(SHADER_DIR)/terrain.hlsl
	$(metal_recipe)

$(SHADER_DIR)/objects_k%.spv $(SHADER_DIR)/objects_k%.metal: DXC_FLAGS = -D OBJ_KIND=$*.0

$(SHADER_DIR)/objects_k09_r%.spv $(SHADER_DIR)/objects_k09_r%.metal: DXC_FLAGS = -D OBJ_KIND=9.0 -D OBJ_FLAGS=$*.0

$(SHADER_DIR)/objects_k09_r%.spv: $(SHADER_DIR)/objects.hlsl
	$(spirv_recipe)

$(SHADER_DIR)/objects_k09_r%.metal: $(SHADER_DIR)/objects.hlsl
	$(metal_recipe)

$(SHADER_DIR)/objects_k%.spv: $(SHADER_DIR)/objects.hlsl
	$(spirv_recipe)

$(SHADER_DIR)/objects_k%.metal: $(SHADER_DIR)/objects.hlsl
	$(metal_recipe)

snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -rf go-screeps sim-bench dist
