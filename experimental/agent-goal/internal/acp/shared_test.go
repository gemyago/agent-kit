package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharedFake(t *testing.T) {
	if os.Getenv("ACP_SHARED_FAKE") != "yes" {
		return
	}
	if os.Getenv("ACP_STDERR") == "yes" {
		fmt.Fprint(os.Stderr, "process stderr")
	}
	scan := bufio.NewScanner(os.Stdin)
	initialized, sessions := 0, 0
	for scan.Scan() {
		var m struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			os.Exit(3)
		}
		switch m.Method {
		case "initialize":
			initialized++
			if initialized != 1 {
				os.Exit(4)
			}
			fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"protocolVersion\":1}}\n", m.ID)
		case "session/new":
			sessions++
			fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"sessionId\":\"s%d\"}}\n", m.ID, sessions)
		case "session/prompt":
			if sessions == 2 && os.Getenv("ACP_STALE") == "yes" {
				fmt.Printf("{\"jsonrpc\":\"2.0\",\"method\":\"session/update\",\"params\":{\"sessionId\":\"s1\",\"update\":{\"sessionUpdate\":\"agent_message_chunk\",\"content\":{\"type\":\"text\",\"text\":\"stale\"}}}}\n")
			}
			fmt.Printf("{\"jsonrpc\":\"2.0\",\"method\":\"session/update\",\"params\":{\"sessionId\":\"s%d\",\"update\":{\"sessionUpdate\":\"agent_message_chunk\",\"content\":{\"type\":\"text\",\"text\":\"{}\"}}}}\n", sessions)
			fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"stopReason\":\"end_turn\"}}\n", m.ID)
			if marker := os.Getenv("ACP_LATE"); marker != "" {
				for {
					if _, e := os.Stat(marker); e == nil {
						break
					}
					time.Sleep(time.Millisecond)
				}
				switch os.Getenv("ACP_LATE_KIND") {
				case "malformed":
					fmt.Fprintln(os.Stdout, "malformed late frame")
				case "stale":
					fmt.Fprintln(os.Stdout, `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"late"}}}}`)
				case "stderr":
					fmt.Fprintln(os.Stderr, "late stderr")
				}
			}
		}
	}
	os.Exit(0)
}

func TestSharedTwoSessions(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Command: []string{"env", "ACP_SHARED_FAKE=yes", exe, "-test.run=^TestSharedFake$"}, Workspace: dir}
	c, err := Open(req)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for i := 0; i < 2; i++ {
		var tm Timing
		req.OnTiming = func(t Timing) { tm = t }
		r, err := c.Run(context.Background(), req)
		if err != nil || string(r.JSON) != "{}" || !r.PromptSent {
			t.Fatalf("attempt %d: %+v %v", i, r, err)
		}
		if tm.Processes != 1-i || tm.Sessions != 1 {
			t.Fatalf("timing %+v", tm)
		}
	}
	if _, err := c.Run(context.Background(), req); err == nil {
		t.Fatal("expected session limit")
	}
}

func TestSharedAttemptLogs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, stale := range []bool{false, true} {
		env := "no"
		if stale {
			env = "yes"
		}
		req := Request{Command: []string{"env", "ACP_SHARED_FAKE=yes", "ACP_STALE=" + env, exe, "-test.run=^TestSharedFake$"}, Workspace: dir}
		c, err := Open(req)
		if err != nil {
			t.Fatal(err)
		}
		var first, second bytes.Buffer
		req.Stdout = &first
		if _, err := c.Run(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		req.Stdout = &second
		_, err = c.Run(context.Background(), req)
		if (err != nil) != stale {
			t.Fatalf("stale=%v: %v", stale, err)
		}
		c.Close()
		if !strings.Contains(first.String(), `"sessionId":"s1"`) || strings.Contains(first.String(), `"sessionId":"s2"`) {
			t.Fatalf("first: %s", first.String())
		}
		if strings.Contains(second.String(), `"sessionId":"s1"`) || strings.Contains(second.String(), "stale") {
			t.Fatalf("second: %s", second.String())
		}
		if !stale && !strings.Contains(second.String(), `"sessionId":"s2"`) {
			t.Fatalf("second: %s", second.String())
		}
	}
}

type failedLog struct{}

func (failedLog) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func TestSharedLogFailures(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.Abs(".")
	for _, process := range []bool{false, true} {
		req := Request{Command: []string{"env", "ACP_SHARED_FAKE=yes", "ACP_STDERR=yes", exe, "-test.run=^TestSharedFake$"}, Workspace: dir}
		if process {
			req.Stderr = failedLog{}
		} else {
			req.Stdout = failedLog{}
		}
		c, err := Open(req)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Run(context.Background(), req)
		c.Close()
		if err == nil || !strings.Contains(err.Error(), "log write failed") {
			t.Fatalf("process=%v: %v", process, err)
		}
	}
	b := &bounded{w: &bytes.Buffer{}, max: 3}
	_, _ = b.Write([]byte("1234"))
	if !b.exceeded || b.n != 3 {
		t.Fatal("limit not enforced")
	}
}

func TestFinalDrainRegression(t *testing.T) {
	exe, _ := os.Executable()
	dir, _ := filepath.Abs(".")
	for _, kind := range []string{"malformed", "stale", "stderr", "normal"} {
		t.Run(kind, func(t *testing.T) {
			tmp := filepath.Join(dir, "../../../../tmp")
			if err := os.MkdirAll(tmp, 0700); err != nil {
				t.Fatal(err)
			}
			marker, err := os.CreateTemp(tmp, "late-marker-")
			if err != nil {
				t.Fatal(err)
			}
			path := marker.Name()
			marker.Close()
			os.Remove(path)
			defer os.Remove(path)
			seen := make(chan struct{}, 1)
			req := Request{Command: []string{"env", "ACP_SHARED_FAKE=yes", "ACP_LATE=" + path, "ACP_LATE_KIND=" + kind, exe, "-test.run=^TestSharedFake$"}, Workspace: dir, Stderr: lateFail{seen}}
			c, err := Open(req)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if _, err = c.Run(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if kind != "normal" {
				if err := os.WriteFile(path, []byte("go"), 0600); err != nil {
					t.Fatal(err)
				}
				if kind == "stderr" {
					select {
					case <-seen:
					case <-time.After(3 * time.Second):
						t.Fatal("missing late stderr")
					}
				} else {
					deadline := time.Now().Add(3 * time.Second)
					for len(c.lines) == 0 && time.Now().Before(deadline) {
						time.Sleep(time.Millisecond)
					}
					if len(c.lines) == 0 {
						t.Fatal("missing queued frame")
					}
				}
			}
			done := make(chan error, 1)
			go func() { done <- c.Close() }()
			select {
			case err := <-done:
				if (err != nil) != (kind != "normal") {
					t.Fatalf("close: %v", err)
				}
				if kind == "stderr" && !strings.Contains(err.Error(), "log write failed") {
					t.Fatalf("close: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("close blocked")
			}
		})
	}
}

type lateFail struct{ seen chan struct{} }

func (w lateFail) Write(p []byte) (int, error) {
	w.seen <- struct{}{}
	return 0, errors.New("late write failure")
}

func TestCloseBoundsDrainWithEscapedPipe(t *testing.T) {
	dir := workspaceTempDir(t)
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
