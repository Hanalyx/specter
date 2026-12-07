# Fixture: a Makefile in the accepted form (spec-release-gate C-07).
.PHONY: build release-gate prerelease

BINARY := bin/specter

build:
	go build -o $(BINARY) ./cmd/specter/

release-gate: build
	go run ./cmd/release-gate run

prerelease: build release-gate
	@echo "--- All pre-release checks passed ---"
