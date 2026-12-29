package bragi

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

// Trace wraps a transport so that every report written and read is logged to w in
// hexadecimal, prefixed with ">" for output and "<" for input. Trailing zero padding is omitted.
func Trace(transport io.ReadWriteCloser, w io.Writer) io.ReadWriteCloser {
	return &tracer{ReadWriteCloser: transport, w: w}
}

type tracer struct {
	io.ReadWriteCloser
	mu sync.Mutex
	w  io.Writer
}

func (t *tracer) Read(p []byte) (int, error) {
	n, err := t.ReadWriteCloser.Read(p)
	if n > 0 {
		t.log("<", p[:n])
	}
	return n, err
}

func (t *tracer) Write(p []byte) (int, error) {
	t.log(">", p)
	return t.ReadWriteCloser.Write(p)
}

func (t *tracer) log(direction string, report []byte) {
	trimmed := bytes.TrimRight(report, "\x00")
	trimmed = report[:max(len(trimmed), min(len(report), 4))]
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.w, "%s % x\n", direction, trimmed)
}
