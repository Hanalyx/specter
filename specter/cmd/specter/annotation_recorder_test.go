package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixtureCap = 4 << 20
const atCapName = "z_at_test.go"
const overCapName = "a_over_test.go"

type accessEvent struct {
	Path string
	Op   string
	N    int64
}

type recordedInput struct {
	annotationInput
	path    string
	regular bool
	grew    bool
}

func recordAccess(path, op string, n int64) {
	f, err := os.OpenFile(os.Getenv("SPECTER_ACCESS_LOG"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(f).Encode(accessEvent{filepath.Base(path), op, n}); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}

func init() {
	if os.Getenv("SPECTER_TEST") != "1" || os.Getenv("SPECTER_ACCESS_LOG") == "" {
		return
	}
	open := openAnnotationInput
	openAnnotationInput = func(path string, flags int) (annotationInput, error) {
		recordAccess(path, "open", int64(flags))
		f, err := open(path, flags)
		if err != nil {
			return nil, err
		}
		return &recordedInput{annotationInput: f, path: path}, nil
	}
}

func (f *recordedInput) Stat() (os.FileInfo, error) {
	info, err := f.annotationInput.Stat()
	if err != nil {
		return nil, err
	}
	recordAccess(f.path, "stat", info.Size())
	f.regular = info.Mode().IsRegular()
	if filepath.Base(f.path) == "growing_test.go" && !f.grew {
		out, err := os.OpenFile(f.path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return nil, err
		}
		_, err = out.WriteString("  ")
		closeErr := out.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		f.grew = true
		recordAccess(f.path, "grow", 2)
	}
	return info, nil
}

func (f *recordedInput) Read(p []byte) (int, error) {
	if !f.regular {
		recordAccess(f.path, "read", 0)
		return 0, fmt.Errorf("recorder refused read before a regular-file stat")
	}
	n, err := f.annotationInput.Read(p)
	recordAccess(f.path, "read", int64(n))
	return n, err
}

type scanFixture struct{ dir, log string }

func newScanFixture(t *testing.T, threshold string) scanFixture {
	t.Helper()
	dir := t.TempDir()
	writeManifest(t, dir, "schema_version: 1\nsystem: {name: sample}\nsettings: {strictness: annotation}\n")
	writeSpec(t, dir, "sample.spec.yaml", strings.Replace(systemSample("sample", "AC-01", "AC-02"), "coverage_threshold: 100", "coverage_threshold: "+threshold, 1))
	writeRawFile(t, dir, "access.jsonl", "")
	return scanFixture{dir, filepath.Join(dir, "access.jsonl")}
}

func (s scanFixture) file(t *testing.T, name, ac string, size int) {
	t.Helper()
	// Build the annotation marker in pieces so this helper isn't an annotation source.
	data := fmt.Sprintf("// @%s sample\n// @%s %s\npackage sample\n", "spec", "ac", ac)
	writeRawFile(t, s.dir, name, data+strings.Repeat(" ", size-len(data)))
}

func regularPair(t *testing.T, threshold string) scanFixture {
	t.Helper()
	s := newScanFixture(t, threshold)
	s.file(t, atCapName, "AC-01", fixtureCap)
	s.file(t, overCapName, "AC-02", fixtureCap+1)
	return s
}

func (s scanFixture) cmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "SPECTER_TEST=1", "SPECTER_ACCESS_LOG="+s.log)
	return cmd
}

type scanOutput struct {
	stdout, stderr string
	code           int
}

func (s scanFixture) run(t *testing.T, limit time.Duration, args ...string) scanOutput {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := s.cmd(ctx, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("%v exceeded %v", args, limit)
	}
	if err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return scanOutput{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

func (s scanFixture) events(t *testing.T, path string) []accessEvent {
	t.Helper()
	f, err := os.Open(s.log)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var events []accessEvent
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		var e accessEvent
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Path == path {
			events = append(events, e)
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}

func (s scanFixture) visits(t *testing.T, path string) [][]accessEvent {
	t.Helper()
	var visits [][]accessEvent
	for _, e := range s.events(t, path) {
		if e.Op == "open" {
			visits = append(visits, nil)
			continue
		}
		i := len(visits) - 1
		if i < 0 {
			t.Fatalf("%s: event before open: %+v", path, e)
		}
		visits[i] = append(visits[i], e)
	}
	return visits
}

func requireStat(t *testing.T, events []accessEvent, size int64) {
	t.Helper()
	if len(events) == 0 || events[0].Op != "stat" || events[0].N != size {
		t.Fatalf("first access must stat %d bytes; got %v", size, events)
	}
}
func (s scanFixture) boundary(t *testing.T, visit int) {
	t.Helper()
	t.Run("at-cap", func(t *testing.T) {
		v := s.visits(t, atCapName)
		if len(v) <= visit {
			t.Fatalf("missing open %d for at-cap control (%d recorded)", visit+1, len(v))
		}
		requireStat(t, v[visit], fixtureCap)
		var total int64
		for _, e := range v[visit] {
			if e.Op == "read" {
				total += e.N
			}
		}
		if total != fixtureCap {
			t.Fatalf("read %d bytes, want %d", total, fixtureCap)
		}
	})
	t.Run("over-cap", func(t *testing.T) {
		v := s.visits(t, overCapName)
		if len(v) <= visit {
			t.Fatalf("missing open %d for oversized file (%d recorded)", visit+1, len(v))
		}
		requireStat(t, v[visit], fixtureCap+1)
		for _, e := range v[visit] {
			if e.Op == "read" {
				t.Fatal("content read attempted on oversized file")
			}
		}
	})
}

func skipWarnings(stderr, path string, regular bool) int {
	count := 0
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.ToLower(line)
		reason := strings.Contains(line, "not a regular file")
		if regular {
			reason = strings.Contains(line, "exceeds") || strings.Contains(line, "over the cap") || strings.Contains(line, "oversized")
		}
		if strings.Contains(line, path) && reason {
			count++
		}
	}
	return count
}
