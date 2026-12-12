//go:build unix

// @spec spec-sync
package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// @ac AC-33
func TestSelectedSyncCancellation(t *testing.T) {
	t.Run("spec-sync/AC-33/interrupt also stops the running test binary", func(t *testing.T) {
		dir := t.TempDir()
		writeRawFile(t, dir, "go.mod", "module example.invalid/cancel\n\ngo 1.22\n")
		writeRawFile(t, dir, "parcel_test.go", `package cancel
import ("io";"net";"os";"testing")
func TestParcel(t *testing.T) {
 t.Run("parcel/AC-01",func(t *testing.T){
  c,err:=net.Dial("tcp",os.Getenv("SPECTER_FIXTURE_LISTENER"))
  if err!=nil {t.Fatal(err)}
  defer c.Close()
  _,_ = io.Copy(io.Discard,c)
 })
}
`)
		listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = listener.Close() }()
		t.Setenv("SPECTER_FIXTURE_LISTENER", listener.Addr().String())
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		execution := selectedExecution{Complete: true}
		done := make(chan error, 1)
		go func() {
			done <- runOneGoTest(ctx, activeGoPackage{Dir: dir, ImportPath: "example.invalid/cancel"}, "TestParcel/parcel/AC-01", &execution)
		}()
		if err := listener.SetDeadline(time.Now().Add(25 * time.Second)); err != nil {
			t.Fatal(err)
		}
		conn, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		cancel()
		if err := <-done; err == nil || execution.Complete {
			t.Fatal("interruption should be incomplete", err, execution)
		}
		if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var single [1]byte
		if _, err := conn.Read(single[:]); err != io.EOF {
			t.Fatalf("test child retained its connection after runner cancellation: %v", err)
		}
	})
}
