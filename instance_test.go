package main

import (
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestInstanceGuardCrossProcess(t *testing.T) {
	if os.Getenv("KP_INSTANCE_HELPER") == "1" {
		dir := os.Getenv("KP_INSTANCE_DIR")
		g, first, err := AcquireInstanceGuard(dir)
		if err != nil {
			os.Exit(3)
		}
		if !first {
			os.Exit(42) // second instance exits cleanly with 42
		}
		g.SetHandler(func() {
			_ = os.WriteFile(dir+"/shown.flag", []byte("shown"), 0o600)
		})
		_ = os.WriteFile(dir+"/ready.flag", []byte("1"), 0o600)
		time.Sleep(4 * time.Second)
		g.Close()
		os.Exit(0)
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestInstanceGuardCrossProcess")
	cmd.Env = append(os.Environ(), "KP_INSTANCE_HELPER=1", "KP_INSTANCE_DIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(dir + "/ready.flag"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper first instance did not become ready")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Second instance must fail to acquire and ask first to show itself.
	second, first, err := AcquireInstanceGuard(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first || second != nil {
		t.Fatal("second instance acquired lock while first is running")
	}

	deadline = time.Now().Add(3 * time.Second)
	for {
		if b, err := os.ReadFile(dir + "/shown.flag"); err == nil && string(b) == "shown" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first instance did not receive show notification from second")
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper exited unexpectedly: %v", err)
	}
}

func TestInstanceGuardInProcessHandler(t *testing.T) {
	dir := t.TempDir()
	g, first, err := AcquireInstanceGuard(dir)
	if err != nil || !first {
		t.Fatalf("first acquire failed: first=%v err=%v", first, err)
	}
	defer g.Close()

	got := make(chan struct{}, 1)
	g.SetHandler(func() { got <- struct{}{} })

	conn, err := net.DialTimeout("unix", g.sockPath, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("show\n"))
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("handler not called")
	}
	conn.Close()

	// After releasing the lock a new instance can become primary.
	g.Close()
	g2, first2, err := AcquireInstanceGuard(dir)
	if err != nil || !first2 {
		t.Fatalf("reacquire failed: first=%v err=%v", first2, err)
	}
	g2.Close()
}
