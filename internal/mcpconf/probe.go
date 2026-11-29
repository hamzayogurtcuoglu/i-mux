package mcpconf

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Tool is one tool an MCP server offers.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ProbeTimeout bounds asking a server for its tools.
var ProbeTimeout = 20 * time.Second

// Probe asks a server what tools it offers, as a CLI does when it starts
// it (D123's Info): initialize, then tools/list; a command is started with
// its environment and stopped after, a URL is asked over HTTP.
func Probe(ctx context.Context, sp Spec) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	if sp.Remote() {
		return probeHTTP(ctx, sp)
	}
	return probeStdio(ctx, sp)
}

const (
	probeInit        = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"i-mux","version":"info"}}}`
	probeInitialized = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	probeList        = `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
)

// listed is a tools/list answer.
type listed struct {
	ID     json.RawMessage `json:"id"`
	Result struct {
		Tools []Tool `json:"tools"`
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func probeStdio(ctx context.Context, sp Spec) ([]Tool, error) {
	if sp.Command == "" {
		return nil, errors.New("no command")
	}
	cmd := exec.CommandContext(ctx, sp.Command, sp.Args...)
	cmd.Env = os.Environ()
	for k, v := range sp.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if _, err := io.WriteString(in, probeInit+"\n"); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	sentList := false
	for sc.Scan() {
		var m listed
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue // a server's own log line
		}
		switch strings.TrimSpace(string(m.ID)) {
		case "1":
			if m.Error != nil {
				return nil, errors.New(m.Error.Message)
			}
			if !sentList {
				sentList = true
				if _, err := io.WriteString(in, probeInitialized+"\n"+probeList+"\n"); err != nil {
					return nil, err
				}
			}
		case "2":
			if m.Error != nil {
				return nil, errors.New(m.Error.Message)
			}
			return m.Result.Tools, nil
		}
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("no answer in %s", ProbeTimeout)
	}
	msg := strings.TrimSpace(stderr.String())
	if len(msg) > 300 {
		msg = msg[len(msg)-300:]
	}
	if msg == "" {
		msg = "it ended without an answer"
	}
	return nil, errors.New(msg)
}

func probeHTTP(ctx context.Context, sp Spec) ([]Tool, error) {
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	session := ""
	post := func(body string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sp.URL, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for k, v := range sp.Headers {
			req.Header.Set(k, v)
		}
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if s := resp.Header.Get("Mcp-Session-Id"); s != "" {
			session = s
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("%s", resp.Status)
		}
		// An event stream: the data lines are the message.
		if strings.Contains(resp.Header.Get("Content-Type"), "event-stream") {
			var data []string
			for _, l := range strings.Split(string(b), "\n") {
				if d, ok := strings.CutPrefix(strings.TrimRight(l, "\r"), "data:"); ok {
					data = append(data, strings.TrimSpace(d))
				}
			}
			b = []byte(strings.Join(data, ""))
		}
		return b, nil
	}
	if _, err := post(probeInit); err != nil {
		return nil, err
	}
	_, _ = post(probeInitialized)
	b, err := post(probeList)
	if err != nil {
		return nil, err
	}
	var m listed
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("not an MCP answer")
	}
	if m.Error != nil {
		return nil, errors.New(m.Error.Message)
	}
	return m.Result.Tools, nil
}
