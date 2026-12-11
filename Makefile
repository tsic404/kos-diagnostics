# Local entry points for the diagnostics product. CI runs `lint`, `test`,
# `acceptance` and `pack`, one step per target; nothing here pushes or
# publishes.
SHELL := /bin/sh
GO ?= go

.PHONY: all lint fmt-check vet test acceptance coverage pack clean

# coverage threshold for the production source this repo owns. Test
# scaffolding (tests/acceptance/fixture) is a package of its own and is
# excluded from the denominator by coverpkg, so the number covers only the
# shipped code.
COVERAGE_MIN ?= 80

all: lint test

# fmt-check fails on any file gofmt would rewrite, so a stale format cannot hide
# behind a passing test run.
fmt-check:
	@unformatted=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt required for:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(GO) vet ./...

lint: fmt-check vet

# test runs the unit and acceptance suites; the cases read a fake API server, so
# no cluster is needed.
test:
	$(GO) test ./...

acceptance:
	$(GO) test ./tests/... -count=1 -v

# coverage measures the production source the unit suite touches and fails
# under the threshold. Only the unit packages run here; the acceptance suite
# drives the real control plane over HTTP and is a separate entry, so its hits
# never count toward the unit gate. The denominator is the two shipped packages
# only, so test helpers never dilute the number. The threshold is compared on
# the exact statement ratio, never on a rounded display value.
coverage:
	$(GO) test . ./cmd/kos-diagnostics-pack -count=1 -coverprofile=coverage.out \
		-coverpkg=github.com/tsic404/kos-diagnostics,github.com/tsic404/kos-diagnostics/cmd/kos-diagnostics-pack
	# The threshold is quoted so make passes it as one argument. Unquoted,
	# $(COVERAGE_MIN) word-splits: "0 junk" would be read as 0 and silently
	# pass. Quoting sends the whole value, which the script rejects as invalid.
	sh scripts/coverage.sh coverage.out "$(COVERAGE_MIN)"

# pack writes the extension package and its digest. The product declares no UI
# asset, so a missing assets/ directory yields the two-entry package.
pack:
	$(GO) run ./cmd/kos-diagnostics-pack -out dist/kos-diagnostics.tar

clean:
	$(GO) clean -testcache
