// Package devproxy keeps an MCP stdio connection open while the server
// behind it is swapped for a newly installed build.
//
// The proxy starts the real server as a child process and copies
// newline-delimited JSON-RPC messages both ways. When told the binary
// changed, it starts a new child, replays the client's initialize handshake
// to it while the old child keeps serving, then swaps them and tells the
// client the tool list changed. A child that crashes is started again the
// same way. The proxy never reads credentials: the child does.
package devproxy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// Defaults for the Proxy's timing fields.
const (
	defaultInitTimeout  = 30 * time.Second
	defaultRestartDelay = time.Second
	// maxRestartDelay caps the backoff between restarts after crashes.
	maxRestartDelay = time.Minute
	// stopTimeout is how long a retired child may take to exit on its own.
	stopTimeout = 3 * time.Second
)

// Proxy copies MCP messages between a client and a restartable child.
type Proxy struct {
	// Command builds the child server's command. Stdin and Stdout must be
	// left unset; Stderr may be set.
	Command func() *exec.Cmd
	// Changed receives a value whenever the child should be replaced.
	Changed <-chan struct{}
	// In and Out are the client's side of the connection.
	In  io.Reader
	Out io.Writer
	// Log receives one line per restart. Nil discards.
	Log func(format string, args ...any)
	// InitTimeout bounds how long a new child may take to answer the
	// replayed initialize (default 30s).
	InitTimeout time.Duration
	// RestartDelay is the wait before restarting a crashed child; it doubles
	// with each crash in a row, up to a minute (default 1s).
	RestartDelay time.Duration

	outMu sync.Mutex // serializes writes to Out

	mu       sync.Mutex // guards the fields below
	child    *child     // the child serving the client, or nil
	pending  map[string]pendingRequest
	initReq  []byte // the client's initialize request
	initDone []byte // the client's initialized notification
	restarts int
	exited   chan struct{} // the current child exited on its own
}

// pendingRequest is a client request waiting for its reply, and the child
// it was sent to.
type pendingRequest struct {
	id    json.RawMessage
	child *child
}

type child struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	done    chan struct{} // closed when its stdout ends
	retired bool          // replaced on purpose; guarded by Proxy.mu

	// reinit is closed when the reply to the replayed initialize arrives.
	reinitID   string
	reinit     chan struct{}
	reinitOnce sync.Once
}

// message holds the parts of a JSON-RPC message the proxy looks at.
type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
}

// Run proxies until In is closed or ctx is done.
func (p *Proxy) Run(ctx context.Context) error {
	p.pending = map[string]pendingRequest{}
	p.exited = make(chan struct{}, 1)
	if p.Log == nil {
		p.Log = func(string, ...any) {}
	}
	if p.InitTimeout == 0 {
		p.InitTimeout = defaultInitTimeout
	}
	if p.RestartDelay == 0 {
		p.RestartDelay = defaultRestartDelay
	}
	c, err := p.spawn("")
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.child = c
	p.mu.Unlock()
	defer p.shutdown()

	clientErr := make(chan error, 1)
	go func() { clientErr <- p.readClient() }()

	crashes := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-clientErr:
			return err
		case <-p.Changed:
			crashes = 0
			p.replace("the new build")
		case <-p.exited:
			delay := min(p.RestartDelay<<min(crashes, 10), maxRestartDelay)
			crashes++
			p.Log("the server exited; starting it again in %v", delay)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(delay):
			}
			p.replace("a restarted server")
		}
	}
}

// readClient forwards the client's messages to the current child.
func (p *Proxy) readClient() error {
	r := bufio.NewReader(p.In)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			p.fromClient(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (p *Proxy) fromClient(line []byte) {
	var m message
	_ = json.Unmarshal(line, &m)
	isRequest := m.Method != "" && len(m.ID) > 0

	p.mu.Lock()
	switch m.Method {
	case "initialize":
		p.initReq = append([]byte(nil), line...)
	case "notifications/initialized":
		p.initDone = append([]byte(nil), line...)
	}
	c := p.child
	if c != nil && isRequest {
		p.pending[string(m.ID)] = pendingRequest{id: m.ID, child: c}
	}
	p.mu.Unlock()

	if c == nil {
		if isRequest {
			p.writeError(m.ID, "the server is not running; it is being started again")
		}
		return
	}
	// Written without holding p.mu. If the write fails, the child is
	// exiting, and readChild answers its pending requests.
	_, _ = c.stdin.Write(line)
}

// readChild forwards a child's messages to the client until it exits.
func (p *Proxy) readChild(c *child, stdout io.Reader) {
	r := bufio.NewReader(stdout)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			p.fromChild(c, line)
		}
		if err != nil {
			break
		}
	}
	// Close done before taking p.mu: retire waits on it.
	close(c.done)
	_ = c.cmd.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()
	reason := "the server exited"
	if c.retired {
		reason = "the server was restarted with a new build; call again"
	}
	for key, req := range p.pending {
		if req.child == c {
			p.writeError(req.id, reason)
			delete(p.pending, key)
		}
	}
	if p.child == c {
		p.child = nil
		select {
		case p.exited <- struct{}{}:
		default:
		}
	}
}

func (p *Proxy) fromChild(c *child, line []byte) {
	var m message
	_ = json.Unmarshal(line, &m)
	if m.Method == "" && len(m.ID) > 0 {
		if c.reinitID != "" && string(m.ID) == c.reinitID {
			// The reply to the replayed handshake is not the client's.
			c.reinitOnce.Do(func() { close(c.reinit) })
			return
		}
		p.mu.Lock()
		delete(p.pending, string(m.ID))
		p.mu.Unlock()
	}
	p.write(line)
}

// replace starts a new child, brings it to where the client's session is,
// and only then swaps it in. If that fails, the old child keeps serving.
func (p *Proxy) replace(what string) {
	p.mu.Lock()
	initReq, initDone := p.initReq, p.initDone
	p.restarts++
	n := p.restarts
	if initReq == nil {
		// The client has not initialized: there is nothing to replay, so
		// swap at once, under the lock, so an initialize cannot slip in
		// between and reach the old child only.
		defer p.mu.Unlock()
		c, err := p.spawn("")
		if err != nil {
			p.Log("starting %s failed: %v", what, err)
			return
		}
		old := p.child
		p.child = c
		if old != nil {
			old.retired = true
			go p.retire(old)
		}
		p.Log("started %s", what)
		return
	}
	p.mu.Unlock()

	c, err := p.spawn(fmt.Sprintf(`"asc-dev-reinit-%d"`, n))
	if err != nil {
		p.Log("starting %s failed: %v", what, err)
		return
	}
	if err := p.handshake(c, initReq, initDone); err != nil {
		p.Log("%s failed to start, keeping the old one: %v", what, err)
		p.retire(c)
		return
	}

	p.mu.Lock()
	old := p.child
	p.child = c
	if old != nil {
		old.retired = true
	}
	p.mu.Unlock()
	if old != nil {
		p.retire(old)
	}
	p.write([]byte(`{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}` + "\n"))
	p.Log("switched to %s", what)
}

// handshake replays the client's initialize and initialized to c.
func (p *Proxy) handshake(c *child, initReq, initDone []byte) error {
	req, err := withID(initReq, json.RawMessage(c.reinitID))
	if err != nil {
		return err
	}
	if _, err := c.stdin.Write(req); err != nil {
		return err
	}
	select {
	case <-c.reinit:
	case <-c.done:
		return errors.New("it exited during initialize")
	case <-time.After(p.InitTimeout):
		return errors.New("it did not answer initialize")
	}
	if initDone != nil {
		if _, err := c.stdin.Write(initDone); err != nil {
			return err
		}
	}
	return nil
}

// spawn starts a child. It is not current until the caller makes it so.
// reinitID is the ID the replayed initialize will use, or "" for none; it
// is set before the child's output is read.
func (p *Proxy) spawn(reinitID string) (*child, error) {
	cmd := p.Command()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting the server: %w", err)
	}
	c := &child{cmd: cmd, stdin: stdin, done: make(chan struct{}), reinitID: reinitID, reinit: make(chan struct{})}
	go p.readChild(c, stdout)
	return c, nil
}

// retire closes a child's stdin, which ends a stdio MCP server, and kills
// it if it has not exited after a moment. It must not hold p.mu.
func (p *Proxy) retire(c *child) {
	_ = c.stdin.Close()
	select {
	case <-c.done:
	case <-time.After(stopTimeout):
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}

func (p *Proxy) shutdown() {
	p.mu.Lock()
	c := p.child
	p.child = nil
	if c != nil {
		c.retired = true
	}
	p.mu.Unlock()
	if c != nil {
		p.retire(c)
	}
}

func (p *Proxy) write(line []byte) {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	_, _ = p.Out.Write(line)
}

// writeError answers the client request id with an error.
func (p *Proxy) writeError(id json.RawMessage, reason string) {
	resp, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   map[string]any{"code": -32603, "message": "asc mcp --dev: " + reason},
	})
	p.write(append(resp, '\n'))
}

// withID returns the JSON-RPC message line with its id replaced.
func withID(line []byte, id json.RawMessage) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return nil, err
	}
	m["id"] = id
	out, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
