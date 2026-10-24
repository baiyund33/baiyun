package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestDisconnectClassificationAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		err      error
		category string
		code     int
	}{
		{&websocket.CloseError{Code: 1001, Text: "连接超时"}, "websocket_close", 1001},
		{&websocket.CloseError{Code: 1000, Text: "secret-password eyJ.secret.token"}, "websocket_close", 1000},
		{&websocket.CloseError{Code: 1006, Text: "unexpected EOF"}, "websocket_close", 1006},
		{fmt.Errorf("wrapped: %w", &net.DNSError{IsTimeout: true}), "timeout", 0},
		{io.EOF, "eof", 0}, {net.ErrClosed, "connection_closed", 0},
		{errors.New("connection reset by peer secret-password"), "connection_reset", 0},
		{errors.New("unknown secret-password"), "read_error", 0},
	} {
		d := describeDisconnect(17, tc.err)
		if d.UserID != 17 || d.Category != tc.category || d.CloseCode != tc.code {
			t.Fatalf("wrong classification: %+v", d)
		}
		if _, err := time.Parse(time.RFC3339Nano, d.At); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(d)
		if strings.Contains(string(data), "secret-password") || strings.Contains(string(data), "eyJ.") {
			t.Fatal("raw error leaked")
		}
	}
}

func TestDisconnectDetailsBoundAndSnapshotIsolation(t *testing.T) {
	m := newMeasurements()
	for i := 0; i < 105; i++ {
		m.disconnected(int64(i+1), io.EOF)
	}
	r := m.snapshot()
	if r.Disconnects != 105 || len(r.DisconnectDetails) != 100 || r.DisconnectDetailsOmitted != 5 {
		t.Fatalf("wrong bounded report: %+v", r)
	}
	r.DisconnectDetails[0].Error = "changed"
	if m.snapshot().DisconnectDetails[0].Error == "changed" {
		t.Fatal("snapshot aliases mutable details")
	}
	m.closing = true
	m.disconnected(999, io.EOF)
	if m.snapshot().Disconnects != 105 {
		t.Fatal("cleanup counted as disconnect")
	}
}
