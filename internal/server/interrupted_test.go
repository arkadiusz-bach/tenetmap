package server

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// report collects what the server writes about requests that went wrong; requests write to it from their own
// goroutines.
type report struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (r *report) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text.Write(p)
}

// take returns what was reported since the last take.
func (r *report) take() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	text := r.text.String()
	r.text.Reset()
	return text
}

func reported(t *testing.T) *report {
	t.Helper()
	r, before := &report{}, errorLog
	errorLog = r
	t.Cleanup(func() { errorLog = before })
	return r
}

// A browser that leaves a page drops the requests it no longer needs, and an agent stops waiting for a tool: the
// connection closes and the context of the request is cancelled. The server answers 499 and does not report an
// error of its own. A read leaves no trace, a write one line.
func TestARequestTheClientGaveUp(t *testing.T) {
	s, id := unitsServer(t)
	log := reported(t)
	gone, cancel := context.WithCancel(context.Background())
	cancel()

	for _, path := range []string{"/api/state?project=" + id, "/api/projects/" + id + "/units"} {
		code, got := callIn(gone, s, http.MethodGet, path, "", nil)
		if code != 499 || got["error"] != "The request was interrupted." {
			t.Fatalf("%s given up: %d %v", path, code, got)
		}
	}
	code, got := callIn(gone, s, http.MethodGet, "/api/state?project="+id, "", map[string]string{"Accept-Language": "pl"})
	if code != 499 || got["error"] != "Żądanie zostało przerwane." {
		t.Fatalf("the answer in Polish: %d %v", code, got)
	}
	if text := log.take(); text != "" {
		t.Fatalf("reads that were given up are reported:\n%s", text)
	}

	// A write that was given up may not be saved, so the log names it: one line, no stack.
	ui := map[string]string{"Origin": "http://127.0.0.1:8765"}
	path := "/api/projects/" + id + "/units/change"
	change := `{"expected_revision":0,"reason":"Fix the description by hand",` +
		`"operations":[{"op":"update","address":"k-srv-start-1","values":{"d":"Reads the flags."}}]}`
	if code, got = callIn(gone, s, http.MethodPost, path, change, ui); code != 499 {
		t.Fatalf("a write given up: %d %v", code, got)
	}
	if text, want := log.take(), `request interrupted: POST "`+path+`": context canceled`+"\n"; text != want {
		t.Fatalf("a write that was given up reports\n%q, not\n%q", text, want)
	}

	// The same requests of a client that waits are answered as ever.
	if code, got = call(s, http.MethodGet, "/api/state?project="+id, "", nil); code != 200 {
		t.Fatalf("the state for a client that waits: %d %v", code, got)
	}
	if text := log.take(); text != "" {
		t.Fatalf("an answered request is reported:\n%s", text)
	}
}

// interruptedStatement is the error of the SQLite driver for a statement stopped when its context ended.
type interruptedStatement struct{}

func (interruptedStatement) Error() string { return "interrupted (9)" }
func (interruptedStatement) Code() int     { return 9 }

// crash is an error of the Go runtime, as a handler with a bug panics with.
func crash() (err error) {
	defer func() { err = recover().(error) }()
	var none map[string]int
	none["a"] = 1
	return nil
}

// What the server did not expect is reported with the request, so the log says which route failed, and with the
// stack. Only the end of the request's context turns an error into an interruption, and a crash never is one.
func TestWhatTheServerReports(t *testing.T) {
	s := &Server{}
	log := reported(t)
	r := httptest.NewRequest(http.MethodGet, "/api/state?project=private", nil)
	live := context.Background()
	gone, cancel := context.WithCancel(live)
	cancel()

	a := s.fail(live, r, errors.New("boom"))
	text := log.take()
	if a.status != 500 || !strings.HasPrefix(text, "server error: GET \"/api/state\": boom\n") || !strings.Contains(text, "goroutine ") {
		t.Fatalf("an error of the server: %d\n%s", a.status, text)
	}
	if strings.Contains(text, "private") {
		t.Fatalf("the log has the parameters of the request:\n%s", text)
	}

	// A finished transaction while the client still waits is a bug, whatever the error is called.
	for _, err := range []error{sql.ErrTxDone, context.Canceled, errors.New("sql: Rows are closed")} {
		a = s.fail(live, r, err)
		if text = log.take(); a.status != 500 || !strings.HasPrefix(text, "server error: GET \"/api/state\": "+err.Error()+"\n") {
			t.Fatalf("%v with a client that waits: %d\n%s", err, a.status, text)
		}
	}

	// What a request leaves behind when its context ends: nothing is wrong with the server.
	for _, err := range []error{context.Canceled, sql.ErrTxDone, fmt.Errorf("read the map: %w", context.Canceled),
		fmt.Errorf("commit: %w", sql.ErrTxDone), errors.New("sql: Rows are closed"), interruptedStatement{}} {
		a = s.fail(gone, r, err)
		if text = log.take(); a.status != 499 || text != "" {
			t.Fatalf("%v after the client has gone: %d\n%s", err, a.status, text)
		}
	}

	// Another error of a request that was given up is named in one line.
	a = s.fail(gone, r, errors.New("disk full"))
	if text = log.take(); a.status != 499 || text != "request interrupted: GET \"/api/state\": disk full\n" {
		t.Fatalf("another error after the client has gone: %d\n%q", a.status, text)
	}

	// A crash is a bug of the server even when nobody waits for the answer.
	a = s.fail(gone, r, crash())
	if text = log.take(); a.status != 500 || !strings.HasPrefix(text, "server error: GET \"/api/state\": ") || !strings.Contains(text, "goroutine ") {
		t.Fatalf("a crash after the client has gone: %d\n%s", a.status, text)
	}

	// A path is quoted: it cannot add lines of its own to the log.
	r = httptest.NewRequest(http.MethodGet, "/api/a%0Aserver%20error:%20forged", nil)
	s.fail(live, r, errors.New("boom"))
	if text = log.take(); !strings.HasPrefix(text, `server error: GET "/api/a\nserver error: forged": boom`+"\n") {
		t.Fatalf("a path with a new line:\n%s", text)
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// The whole way with real connections: a client sends reads and hangs up at once, as a browser does when the owner
// moves quickly between pages. Whatever moment the server notices it at, the log stays empty.
func TestConnectionsTheClientDropped(t *testing.T) {
	s, id := unitsServer(t)
	log := reported(t)
	var mu sync.Mutex
	statuses := map[int]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := &statusWriter{ResponseWriter: w}
		s.ServeHTTP(answer, r)
		mu.Lock()
		statuses[answer.status]++
		mu.Unlock()
	}))
	paths := []string{"/api/state?project=" + id, "/api/projects/" + id + "/units", "/api/projects/" + id + "/units?outline=1"}
	const requests = 300
	for i := 0; i < requests; i++ {
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: 127.0.0.1:8765\r\n\r\n", paths[i%len(paths)])
		conn.Close()
	}
	server.Close() // waits for the requests that are still answered

	mu.Lock()
	defer mu.Unlock()
	t.Logf("answers by status: %v", statuses)
	if text := log.take(); text != "" {
		t.Fatalf("dropped connections are reported:\n%s", text)
	}
	for status := range statuses {
		if status != 200 && status != 499 {
			t.Fatalf("answers by status: %v", statuses)
		}
	}
}
