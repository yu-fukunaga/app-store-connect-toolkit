package devproxy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// When the test binary runs with fakeChildEnv set, it acts as a tiny MCP
// server: it answers initialize (unless fakeNoInitEnv is set), refuses
// tools/list before initialize, answers tools/list with its version, never
// answers "hang" and exits on "crash".
const (
	fakeChildEnv  = "DEVPROXY_FAKE_CHILD_VERSION"
	fakeNoInitEnv = "DEVPROXY_FAKE_CHILD_NO_INIT"
)

func TestMain(m *testing.M) {
	if v := os.Getenv(fakeChildEnv); v != "" {
		fakeChild(v)
		return
	}
	os.Exit(m.Run())
}

func fakeChild(version string) {
	r := bufio.NewReader(os.Stdin)
	initialized := false
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(line, &m)
		reply := func(result string) {
			fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":%s}`+"\n", m.ID, result)
		}
		switch m.Method {
		case "initialize":
			if os.Getenv(fakeNoInitEnv) != "" {
				continue
			}
			initialized = true
			reply(`{"server":"` + version + `"}`)
		case "tools/list":
			if !initialized {
				reply(`{"error":"not initialized"}`)
				continue
			}
			reply(`{"version":"` + version + `"}`)
		case "crash":
			os.Exit(1)
		}
	}
}

type harness struct {
	t       *testing.T
	in      *io.PipeWriter
	lines   chan string
	changed chan struct{}
	version atomic.Value
	noInit  atomic.Bool
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, lines: make(chan string, 16), changed: make(chan struct{})}
	h.version.Store("v1")
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	h.in = inW
	p := &Proxy{
		Command: func() *exec.Cmd {
			cmd := exec.Command(exe)
			cmd.Env = append(os.Environ(), fakeChildEnv+"="+h.version.Load().(string))
			if h.noInit.Load() {
				cmd.Env = append(cmd.Env, fakeNoInitEnv+"=1")
			}
			return cmd
		},
		Changed:      h.changed,
		In:           inR,
		Out:          outW,
		InitTimeout:  500 * time.Millisecond,
		RestartDelay: 10 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	go func() {
		s := bufio.NewScanner(outR)
		for s.Scan() {
			h.lines <- s.Text()
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = inW.Close()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
		_ = outW.Close()
	})
	return h
}

func (h *harness) send(line string) {
	h.t.Helper()
	if _, err := io.WriteString(h.in, line+"\n"); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) expect(substr string) {
	h.t.Helper()
	select {
	case got := <-h.lines:
		if !strings.Contains(got, substr) {
			h.t.Fatalf("got %s, want it to contain %s", got, substr)
		}
	case <-time.After(10 * time.Second):
		h.t.Fatalf("timed out waiting for %s", substr)
	}
}

// expectAll waits for len(substrs) lines, in any order, each containing one
// of substrs.
func (h *harness) expectAll(substrs ...string) {
	h.t.Helper()
	left := append([]string(nil), substrs...)
	for range substrs {
		select {
		case got := <-h.lines:
			found := false
			for i, s := range left {
				if strings.Contains(got, s) {
					left = append(left[:i], left[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				h.t.Fatalf("unexpected line %s; still waiting for %v", got, left)
			}
		case <-time.After(10 * time.Second):
			h.t.Fatalf("timed out waiting for %v", left)
		}
	}
}

func (h *harness) initialize() {
	h.t.Helper()
	h.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	h.expect(`"server":"v1"`)
	h.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
}

func TestRestartReplaysHandshake(t *testing.T) {
	h := newHarness(t)

	h.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	h.expect(`"server":"v1"`)
	h.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	h.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	h.expect(`"version":"v1"`)

	// A request the old server never answers must not hang the client.
	h.send(`{"jsonrpc":"2.0","id":3,"method":"hang"}`)
	time.Sleep(100 * time.Millisecond) // let it reach the old child

	h.version.Store("v2")
	h.changed <- struct{}{}
	// The old server is retired after the swap, so the two may come in
	// either order.
	h.expectAll(`"id":3,"jsonrpc"`, `notifications/tools/list_changed`)

	// The new server got the replayed initialize, so it answers; the replay's
	// own response was not passed to the client.
	h.send(`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`)
	h.expect(`"id":4,"result":{"version":"v2"}`)
}

func TestNoHandshakeNoNotification(t *testing.T) {
	h := newHarness(t)
	h.changed <- struct{}{}
	// Before initialize there is nothing to replay or announce.
	h.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	h.expect(`"id":1,"result":{"server":"v1"}`)
}

func TestWithID(t *testing.T) {
	out, err := withID([]byte(`{"jsonrpc":"2.0","id":7,"method":"initialize"}`), json.RawMessage(`"x"`))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil || m["id"] != "x" || m["method"] != "initialize" || out[len(out)-1] != '\n' {
		t.Fatalf("out = %s", out)
	}
}

func TestFailedRestartKeepsTheOldServer(t *testing.T) {
	h := newHarness(t)
	h.initialize()

	h.version.Store("v2")
	h.noInit.Store(true) // the new build never answers initialize
	h.changed <- struct{}{}
	time.Sleep(time.Second) // past InitTimeout

	h.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	h.expect(`"id":2,"result":{"version":"v1"}`)
}

func TestCrashedServerIsStartedAgain(t *testing.T) {
	h := newHarness(t)
	h.initialize()

	h.version.Store("v2")
	h.send(`{"jsonrpc":"2.0","id":2,"method":"crash"}`)
	h.expectAll(`"id":2,"jsonrpc"`, `notifications/tools/list_changed`)

	h.send(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	h.expect(`"id":3,"result":{"version":"v2"}`)
}
