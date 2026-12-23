package acp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReview058EscapedPipeDrain(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ready")
	script := `import os,sys,time
pid=os.fork()
if pid == 0:
 os.setsid()
 open(sys.argv[1], 'w').close()
 time.sleep(2)
 os._exit(0)
time.sleep(10)
`
	c, err := Open(Request{Command: []string{"python3", "-c", script, marker}, Workspace: dir})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			c.Close()
			t.Fatal("child not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	start := time.Now()
	err = c.Close()
	if err == nil || !strings.Contains(err.Error(), "drain timed out") {
		t.Fatalf("close: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("close was not bounded")
	}
}
