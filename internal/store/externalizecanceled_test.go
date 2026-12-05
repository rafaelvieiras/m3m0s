package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
)

// #124: a caller that goes away while its entry resolves the source blob is
// not a failure — nothing can be done about it, and logging one line per
// entry buries the errors that do matter. The event is still counted.
func TestExternalizeCanceledIsCountedAndNotLogged(t *testing.T) {
	s := newTestStore(t)
	id := addTestFact(t, s, "a memory whose source text lives in a blob", "code:m3m0s")
	// Force the externalization path: the entry has to carry a blob ref.
	s.mu.Lock()
	e := s.index[id]
	e.Metadata[metadataKeySourceContentRef] = "deadbeef"
	s.index[id] = e
	s.mu.Unlock()

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	before := s.ExternalizeCanceledCount()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_ = s.externalizeEntry(ctx, e)

	if got := s.ExternalizeCanceledCount(); got != before+1 {
		t.Fatalf("externalizeCanceled = %d, want %d", got, before+1)
	}
	if got := buf.String(); strings.Contains(got, "error reading source blob") || strings.TrimSpace(got) != "" {
		t.Fatalf("a cancelled read logged: %q", got)
	}
}

// A real read failure still logs: the silence must be about cancellation
// only, not about every blob error.
func TestExternalizeRealErrorStillLogs(t *testing.T) {
	s := newTestStore(t)
	id := addTestFact(t, s, "another memory with a broken blob ref", "code:m3m0s")
	s.mu.Lock()
	e := s.index[id]
	e.Metadata[metadataKeySourceContentRef] = "deadbeef"
	s.index[id] = e
	s.mu.Unlock()

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	out := s.externalizeEntry(context.Background(), e)
	if buf.Len() == 0 {
		t.Fatal("a missing blob did not log")
	}
	if s.ExternalizeCanceledCount() != 0 {
		t.Fatalf("a missing blob was counted as a cancellation")
	}
	if out.Metadata[metadataKeySourceContentRef] != "deadbeef" {
		t.Fatalf("the unresolved entry lost its blob ref: %v", out.Metadata)
	}
}

// A cancelled read is recognised either from the error alone (the driver
// wraps context.Canceled) or from the context being done — a driver that
// returns a different error for the same event must not defeat the rule.
func TestCancelledReadIsRecognised(t *testing.T) {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name    string
		err     error
		ctx     context.Context
		wantLog bool
	}{
		{"context.Canceled from the driver", context.Canceled, context.Background(), false},
		{"wrapped context.Canceled", fmt.Errorf("get source blob x: %w", context.Canceled), context.Background(), false},
		{"driver error with a done context", errors.New("interrupted"), done, false},
		{"genuine error with a live context", errors.New("disk I/O error"), context.Background(), true},
		{"not found is handled before this", nil, context.Background(), true},
	}
	for _, c := range cases {
		if got := logExternalizeError(c.err, c.ctx); got != c.wantLog {
			t.Errorf("%s: logExternalizeError = %v, want %v", c.name, got, c.wantLog)
		}
	}
}
