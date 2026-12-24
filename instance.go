package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// InstanceGuard enforces one running widget per user data directory across
// packaged builds, plain `go build` binaries and dev builds alike, and forwards
// later launches to the first instance so it shows and focuses its window.
type InstanceGuard struct {
	mu       sync.Mutex
	lockFile *os.File
	listener net.Listener
	sockPath string
	handler  func()
	pending  bool
	closed   bool
}

func socketPathForLock(lockPath string) string {
	sum := sha256.Sum256([]byte(normalizeWirePath(lockPath)))
	name := "kimi-glance-" + hex.EncodeToString(sum[:6]) + ".sock"
	dir := shortSocketDir(os.TempDir())
	p := filepath.Join(dir, name)
	if len(p) < 96 {
		return p
	}
	return filepath.Join(shortSocketDir(os.TempDir()), "kp-"+hex.EncodeToString(sum[:4])+".sock")
}

// AcquireInstanceGuard returns (guard, true, nil) for the first instance and
// (nil, false, nil) after notifying an already-running instance to show itself.
func AcquireInstanceGuard(dataDir string) (*InstanceGuard, bool, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, false, err
	}
	lockPath := filepath.Join(dataDir, "instance.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}

	locked, err := lockFileExclusive(f)
	if err != nil {
		f.Close()
		return nil, false, err
	}
	if !locked {
		f.Close()
		sockPath := socketPathForLock(lockPath)
		// The holder locks the file before starting its socket listener: give a
		// concurrently launching instance a short moment to start listening.
		for attempt := 0; attempt < 20; attempt++ {
			conn, derr := net.DialTimeout("unix", sockPath, 500*time.Millisecond)
			if derr == nil {
				_ = conn.SetDeadline(time.Now().Add(1 * time.Second))
				_, _ = conn.Write([]byte("show\n"))
				var ack [1]byte
				_, _ = conn.Read(ack[:])
				conn.Close()
				return nil, false, nil
			}
			time.Sleep(75 * time.Millisecond)
		}
		// Never open a second window even if the holder's socket is unreachable.
		return nil, false, nil
	}

	sockPath := socketPathForLock(lockPath)
	_ = os.Remove(sockPath)
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		unlockFile(f)
		f.Close()
		return nil, false, err
	}

	g := &InstanceGuard{
		lockFile: f,
		listener: ln,
		sockPath: sockPath,
	}
	go g.acceptLoop()
	return g, true, nil
}

func (g *InstanceGuard) acceptLoop() {
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 32)
			n, _ := c.Read(buf)
			if n == 0 || !strings.Contains(string(buf[:n]), "show") {
				return
			}
			g.mu.Lock()
			h := g.handler
			if h == nil && !g.closed {
				g.pending = true
			}
			g.mu.Unlock()
			if h != nil {
				h()
			}
			_, _ = c.Write([]byte{1})
		}(conn)
	}
}

// SetHandler registers the window show/focus callback and delivers any launch
// request that arrived while the window was still being created.
func (g *InstanceGuard) SetHandler(fn func()) {
	g.mu.Lock()
	g.handler = fn
	pending := g.pending
	g.pending = false
	g.mu.Unlock()
	if pending && fn != nil {
		fn()
	}
}

func (g *InstanceGuard) Close() {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return
	}
	g.closed = true
	g.mu.Unlock()
	if g.listener != nil {
		_ = g.listener.Close()
	}
	if g.lockFile != nil {
		unlockFile(g.lockFile)
		_ = g.lockFile.Close()
	}
	_ = os.Remove(g.sockPath)
}
