#!/bin/sh
# Regenerates the saved go test -json captures in this directory.
#
# Each case directory holds a small module (go.mod, module example.com/repro,
# go 1.27) and its test source. This script copies each module into a fresh
# temporary directory outside any tree that holds a specter.yaml, runs
# go test -json -count=1 with the case's flags from the module root, and saves
# stdout as runner.json and the go exit code as go.exit next to the source.
# -trimpath keeps machine paths out of the panic traces; it does not change
# which events go test writes.
# Tests read these files and never run the go toolchain themselves.
#
# Captured with go1.27.3 linux/amd64. Time and Elapsed fields, and the
# interleaving of the two_packages events, can differ on regeneration. The
# cases that time out depend on a 1s or 3s sleep exceeding a 100ms, 300ms or
# 1s timeout, which leaves a wide margin.
#
# The eof_truncation input is not saved. The test builds it from
# all_pass/runner.json by keeping the lines up to and including the first
# output event of TestCases/demo-spec/AC-01/problem.
#
# Usage, from any directory: sh testdata/ingest-go-interrupted/generate.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)

gen() {
	name=$1
	shift
	work=$(mktemp -d)
	cp -R "$here/$name/." "$work/"
	rm -f "$work/runner.json" "$work/go.exit"
	code=0
	(cd "$work" && GOWORK=off GOFLAGS= go test -json -count=1 -trimpath "$@" >runner.json) || code=$?
	printf '%s\n' "$code" >"$work/go.exit"
	cp "$work/runner.json" "$work/go.exit" "$here/$name/"
	rm -rf "$work"
	printf '%s: go exit %s\n' "$name" "$code"
}

go version
gen timeout -timeout=100ms
gen background_panic -timeout=2s
gen os_exit -timeout=10s
gen duplicate_os_exit -timeout=10s
gen different_ac -timeout=100ms
gen parallel_with_skip -timeout=300ms
gen body_annotated -timeout=100ms
gen two_packages -timeout=1s ./...
gen inline_panic -timeout=10s
gen all_pass -timeout=10s
gen unannotated_interruption -timeout=100ms
gen package_failure_without_test -timeout=10s
