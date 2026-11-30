// @spec spec-watch
package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func watchScan(t *testing.T, cycles int) {
	t.Helper()
	s := regularPair(t, "80")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := s.cmd(ctx, "watch")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(pipe)
	for cycle := 0; cycle < cycles; cycle++ {
		var summary string
		for lines.Scan() {
			if strings.Contains(lines.Text(), "ACs covered") {
				summary = lines.Text()
				break
			}
		}
		if summary == "" {
			t.Fatalf("no watch cycle %d: %v", cycle+1, ctx.Err())
		}
		if cycle == cycles-1 {
			s.boundary(t, cycle)
			t.Run("result", func(t *testing.T) {
				if !strings.Contains(summary, "1/2 ACs covered") {
					t.Error(summary)
				}
			})
		} else {
			f, err := os.OpenFile(filepath.Join(s.dir, "specs", "sample.spec.yaml"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.WriteString("\n")
			closeErr := f.Close()
			if err != nil {
				t.Fatal(err)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
		}
	}
	cancel()
	_ = cmd.Wait()
	t.Run("warnings", func(t *testing.T) {
		if n := skipWarnings(stderr.String(), overCapName, true); n != cycles {
			t.Errorf("want %d warnings, got %d: %s", cycles, n, stderr.String())
		}
	})
}

// @ac AC-08
func TestWatchScanInitial(t *testing.T) {
	t.Run("spec-watch/AC-08", func(t *testing.T) { watchScan(t, 1) })
}

// @ac AC-09
func TestWatchScanAfterSave(t *testing.T) {
	t.Run("spec-watch/AC-09", func(t *testing.T) { watchScan(t, 2) })
}
