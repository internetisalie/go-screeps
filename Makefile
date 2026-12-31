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

.PHONY: all build test test-unit test-ui test-integration soak race coverage vet vulnerability bench sim-bench shaders snapshot clean run scenario

all: build

run: build
	./go-screeps -local -room W9N7

build:
	go build -o go-screeps ./cmd/go-screeps
	go build -o sim-bench ./cmd/sim-bench

# The tests come in three kinds, each its own CI job. Integration tests are named TestIntegration*. The
# soak tests, named TestSoak*, are in none of them: they play the bots for thousands of ticks, so what
# they find changes with how the bots play. make soak runs them by hand after a change lands. The UI tests (internal/ui) set text in
# the Go fonts, so they need no fonts installed. Each kind writes its results as go test -json to
# test-<kind>.json (cmd/test-output prints them as usual); the unit and UI tests run with coverage
# into coverage-unit.out and coverage-ui.out, which make coverage merges.
UI_PKGS := ./internal/ui/...
UNIT_PKGS = $(shell go list ./... | grep -v '/internal/ui')
INTEGRATION := ^TestIntegration
SOAK := ^TestSoak
TEST_OUTPUT := go run ./cmd/test-output

# Lint, vet and the tests also leave their results in REPORTS as SARIF and CTRF, the formats
# loom-cli records for a commit, in files named as it names them: <check>[.<suite>].<format>.json.
REPORTS := reports
LINT_SARIF := go run ./cmd/lint-sarif
$(REPORTS):
	mkdir -p $@

test: vet test-unit test-ui test-integration

# Each benchmark runs once with the unit tests, so a broken benchmark fails here, not in make bench.
test-unit: | $(REPORTS)
	set -o pipefail; LUA_COVERAGE_DIR=$(CURDIR)/coverage-lua go test -json -count=1 -skip '$(INTEGRATION)|$(SOAK)' -bench . -benchtime 1x \
		-coverprofile=coverage-unit.out $(UNIT_PKGS) | $(TEST_OUTPUT) test-unit.json $(REPORTS)/unit.ctrf.json

test-ui: | $(REPORTS)
	set -o pipefail; go test -json -count=1 -skip '$(INTEGRATION)' -coverprofile=coverage-ui.out $(UI_PKGS) \
		| $(TEST_OUTPUT) test-ui.json $(REPORTS)/unit.ui.ctrf.json

test-integration: | $(REPORTS)
	set -o pipefail; go test -json -count=1 -timeout 30m -run '$(INTEGRATION)' ./... | $(TEST_OUTPUT) test-integration.json $(REPORTS)/integration.ctrf.json

# Run on a leased VM, not on a workstation: one core a match, over ten minutes of CPU time in all.
soak: | $(REPORTS)
	set -o pipefail; go test -json -count=1 -timeout 60m -run '$(SOAK)' ./cmd/sim-bench | $(TEST_OUTPUT) test-soak.json $(REPORTS)/soak.ctrf.json

# Every test, integration and soak included, under the race detector: several times slower than the plain
# runs, so CI runs it nightly (.gitea/workflows/race.yml), not on push. A race fails the test it
# happens in, its report in that test's output.
race:
	set -o pipefail; go test -json -race -count=1 -timeout 90m ./... | $(TEST_OUTPUT) test-race.json

# Coverage by the unit and UI tests, from the profiles their runs left; it runs no tests, and the
# integration tests are not counted. The two cover disjoint packages, so their profiles join
# without double counting, and a package with no tests counts at 0%. Writes coverage.out and
# coverage.txt, a line a package and the total.
coverage:
	@test -f coverage-unit.out -a -f coverage-ui.out || { echo "no coverage-unit.out or coverage-ui.out: run make test-unit test-ui first"; exit 1; }
	{ cat coverage-unit.out; tail -n +2 coverage-ui.out; } > coverage.out
	awk 'NR > 1 { split($$1, f, ":"); pkg = f[1]; sub(/\/[^\/]*$$/, "", pkg); n[pkg] += $$(NF-1); if ($$NF > 0) hit[pkg] += $$(NF-1) } \
		END { for (p in n) printf "%s %.1f%%\n", p, 100 * hit[p] / n[p] }' coverage.out | sort -k2 -rn > coverage.txt
	go tool cover -func=coverage.out | awk '/^total:/ {print "total " $$NF}' >> coverage.txt
	go run ./cmd/lua-coverage coverage-lua coverage-lua.lcov >> coverage.txt
	cat coverage.txt

# Checks that every report of a commit is in REPORTS: lint, vet and the three kinds of test.
CONFORMANCE := lint.sarif.json lint.type-spacing.sarif.json lint.luacheck.sarif.json lint.luals.sarif.json \
	vet.sarif.json unit.ctrf.json unit.ui.ctrf.json integration.ctrf.json
.PHONY: conformance
conformance:
	@cd $(REPORTS) && ls -l $(CONFORMANCE)

# UniTrack's verdict on a commit's CI run: a coverage drop or new failures against main.
COMMIT ?= $(shell git rev-parse HEAD)
.PHONY: coverage-gate
coverage-gate:
	scripts/coverage-gate.sh $(COMMIT)

vet: | $(REPORTS)
	$(LINT_SARIF) -tool "go vet" -format vet -o $(REPORTS)/vet.sarif.json -- go vet -json ./...

GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
vulnerability:
	$(GOVULNCHECK) ./...

# Build the pinned linter with the project's Go toolchain (export-data compatibility).
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
.PHONY: lint lint-go lint-spacing lint-lua lint-luacheck lint-luals fmt fmt-check
# A target a linter, so that make -k runs them all, and writes every report, when one has findings.
lint: lint-go lint-spacing

lint-go: | $(REPORTS)
	rm -f $(REPORTS)/lint.sarif.json
	$(GOLANGCI_LINT) run --output.text.path stdout --output.sarif.path $(REPORTS)/lint.sarif.json ./...

lint-spacing: | $(REPORTS)
	$(LINT_SARIF) -tool type-spacing -format lines -o $(REPORTS)/lint.type-spacing.sarif.json -- go run ./cmd/type-spacing

# The bots' Lua: luacheck finds unused, shadowed and undefined variables (.luacheckrc), and LuaLS
# checks types against the annotations and the API definitions in bots/types (.luarc.json). The
# pinned Linux x64 releases are fetched once and their checksums verified. On another platform,
# name installed ones: make lint-lua LUACHECK=/path/to/luacheck LUALS=/path/to/lua-language-server
LUA_TOOLS ?= $(HOME)/.cache/go-screeps-tools
LUALS_VERSION := 3.19.4
LUALS_SHA256 := a43117ea088ff99c5b312e57c2d491d5fe4d31c9014550778d95aee1e356a558
LUALS_DIR := $(LUA_TOOLS)/lua-language-server-$(LUALS_VERSION)
LUALS_ARCHIVE := lua-language-server-$(LUALS_VERSION)-linux-x64.tar.gz
LUALS ?= $(LUALS_DIR)/bin/lua-language-server
LUACHECK_VERSION := 1.2.0
LUACHECK_SHA256 := d68da17fca0697d9e2fb04201f3884abd259fa558b3a449bccaed47f1390defc
LUACHECK_DIR := $(LUA_TOOLS)/luacheck-$(LUACHECK_VERSION)
LUACHECK ?= $(LUACHECK_DIR)/luacheck
# As root, luacheck's threads ask for a priority that a container refuses, and it aborts: a CI job,
# which is root, runs it as nobody. The tools must then be where nobody can read them (LUA_TOOLS).
AS_NOBODY := $(if $(filter 0,$(shell id -u)),setpriv --reuid=65534 --regid=65534 --clear-groups)

$(LUALS_DIR)/bin/lua-language-server:
	mkdir -p "$(LUALS_DIR)"
	curl -fsSL --retry 3 -o "$(LUA_TOOLS)/$(LUALS_ARCHIVE)" \
		https://github.com/LuaLS/lua-language-server/releases/download/$(LUALS_VERSION)/$(LUALS_ARCHIVE)
	echo "$(LUALS_SHA256)  $(LUA_TOOLS)/$(LUALS_ARCHIVE)" | sha256sum -c -
	tar -xzmf "$(LUA_TOOLS)/$(LUALS_ARCHIVE)" -C "$(LUALS_DIR)"

$(LUACHECK_DIR)/luacheck:
	mkdir -p "$(LUACHECK_DIR)"
	curl -fsSL --retry 3 -o "$(LUACHECK_DIR)/download" \
		https://github.com/lunarmodules/luacheck/releases/download/v$(LUACHECK_VERSION)/luacheck
	echo "$(LUACHECK_SHA256)  $(LUACHECK_DIR)/download" | sha256sum -c -
	install -m 755 "$(LUACHECK_DIR)/download" "$@"

lint-lua: lint-luacheck lint-luals

lint-luacheck: $(LUACHECK) | $(REPORTS)
	$(LINT_SARIF) -tool luacheck -format lines -o $(REPORTS)/lint.luacheck.sarif.json -- \
		$(AS_NOBODY) "$(LUACHECK)" bots -qq --codes --ranges --formatter plain

lint-luals: $(LUALS) | $(REPORTS)
	$(LINT_SARIF) -tool LuaLS -format luals -o $(REPORTS)/lint.luals.sarif.json -in "$(LUA_TOOLS)/check.json" -- \
		"$(LUALS)" --check="$(CURDIR)" --configpath="$(CURDIR)/.luarc.json" --checklevel=Warning \
		--check_format=json --check_out_path="$(LUA_TOOLS)/check.json" \
		--logpath="$(LUA_TOOLS)/log" --metapath="$(LUA_TOOLS)/meta"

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

# Removes build, test, coverage and benchmark output; never world_state.json, a saved world.
clean:
	rm -rf go-screeps sim-bench bin dist
	rm -f bench.txt coverage.out coverage.txt coverage-unit.out coverage-ui.out test-*.json
