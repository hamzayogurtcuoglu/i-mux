package desktop

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// helperWait is how long a helper has to answer.
var helperWait = 30 * time.Second

// helper is a program of the system's that stays open and does the desktop:
// it says READY, then answers each line it reads with OK <base64> or
// ERR <base64>. One that ended, or did not answer, is replaced at the next
// call.
type helper struct {
	name string // for the user, in an error
	boot string // the first line it reads, before it is ready; "" none
	cmd  func(ctx context.Context) *exec.Cmd
	// ends: a call that is stopped ends the program, so that it stops what
	// it does. Else it goes on, and its late answer is skipped.
	ends bool
	most int // the calls after which it is replaced, 0 never

	mu     sync.Mutex // held during a call
	h      *running   // nil: none runs
	closed bool
}

// running is one process of a helper's.
type running struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	cancel context.CancelFunc
	calls  int
	busy   chan answer // the answer to come of a call nobody waits for any more
}

type answer struct {
	s     string
	err   error
	ended bool // no answer: the process is gone or out of step
}

func (p *helper) start(ctx context.Context) error {
	pctx, cancel := context.WithCancel(context.Background())
	c := p.cmd(pctx)
	in, err := c.StdinPipe()
	if err != nil {
		cancel()
		return err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	if err := c.Start(); err != nil {
		cancel()
		return err
	}
	h := &running{cmd: c, in: in, out: bufio.NewReaderSize(out, 1<<20), cancel: cancel}
	ready := make(chan error, 1)
	go func() {
		// A write that fails is told by the read: the process has ended.
		if p.boot != "" {
			_, _ = io.WriteString(in, p.boot+"\n")
		}
		for {
			l, err := h.out.ReadString('\n')
			if err != nil {
				ready <- errors.New(p.name + " ended before it was ready")
				return
			}
			if strings.TrimSpace(l) == "READY" {
				ready <- nil
				return
			}
		}
	}()
	select {
	case err = <-ready:
	case <-time.After(60 * time.Second):
		err = errors.New(p.name + " did not start in time")
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		h.end()
		return err
	}
	p.h = h
	return nil
}

func (h *running) end() {
	_ = h.in.Close()
	h.cancel()
	_ = h.cmd.Wait()
}

// answer reads the answer to one call.
func (h *running) answer(name string) answer {
	for {
		l, err := h.out.ReadString('\n')
		if err != nil {
			return answer{err: errors.New(name + " ended"), ended: true}
		}
		kind, data, _ := strings.Cut(strings.TrimSpace(l), " ")
		if kind != "OK" && kind != "ERR" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(data)
		switch {
		case err != nil:
			return answer{err: err, ended: true}
		case kind == "ERR":
			return answer{err: errors.New(string(b))}
		}
		return answer{s: string(b)}
	}
}

// stop ends the process; the next call starts another.
func (p *helper) stop() {
	if p.h != nil {
		p.h.end()
		p.h = nil
	}
}

// ready has a process with nothing left to answer.
func (p *helper) ready(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.closed {
		return errors.New("the desktop was closed")
	}
	if p.h != nil && p.h.busy != nil {
		select {
		case a := <-p.h.busy:
			p.h.busy = nil
			if a.ended {
				p.stop()
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(helperWait):
			p.stop()
		}
	}
	if p.h != nil && p.most > 0 && p.h.calls >= p.most {
		p.stop()
	}
	if p.h == nil {
		return p.start(ctx)
	}
	return nil
}

// call has the program answer s.
func (p *helper) call(ctx context.Context, s string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line := base64.StdEncoding.EncodeToString([]byte(s)) + "\n"
	for again := true; ; again = false {
		if err := p.ready(ctx); err != nil {
			return "", err
		}
		_, err := io.WriteString(p.h.in, line)
		if err == nil {
			break
		}
		p.stop() // it had ended before it read the line
		if !again {
			return "", err
		}
	}
	h, ch := p.h, make(chan answer, 1)
	h.calls++
	go func() { ch <- h.answer(p.name) }()
	select {
	case a := <-ch:
		if a.ended {
			p.stop()
		}
		return a.s, a.err
	case <-ctx.Done():
		if h.busy = ch; p.ends {
			p.stop()
		}
		return "", ctx.Err()
	case <-time.After(helperWait):
		p.stop()
		return "", errors.New(p.name + " did not answer")
	}
}

// again has the next call start another process.
func (p *helper) again() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop()
}

func (p *helper) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.stop()
	return nil
}
