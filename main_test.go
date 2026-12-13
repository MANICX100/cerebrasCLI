package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

type local struct{ url *url.URL }

func (l local) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != endpoint || r.Header.Get("Authorization") != "Bearer fake-key" {
		return nil, fmt.Errorf("wrong endpoint or authorization")
	}
	r = r.Clone(r.Context())
	r.URL = l.url
	return http.DefaultTransport.RoundTrip(r)
}
func mock(t testing.TB, h http.HandlerFunc) agent {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	return agent{&http.Client{Transport: local{u}}, "fake-key", 5 * time.Second, io.Discard}
}

func TestEdit(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	read := "cat result"
	if runtime.GOOS == "windows" {
		read = "type result"
	}
	a := mock(t, func(w http.ResponseWriter, r *http.Request) {
		var req request
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "test" || len(req.Tools) == 0 {
			t.Error("invalid request")
			return
		}
		if len(req.Messages) == 2 {
			m := message{Role: "assistant"}
			for i, cmd := range []string{"echo hello>result", read} {
				c := call{ID: fmt.Sprint(i), Type: "function"}
				c.Function.Name = "shell"
				data, _ := json.Marshal(map[string]string{"command": cmd})
				c.Function.Arguments = string(data)
				m.Calls = append(m.Calls, c)
			}
			data, _ := json.Marshal(m)
			fmt.Fprintf(w, `{"choices":[{"finish_reason":"tool_calls","message":%s}]}`, data)
			return
		}
		if len(req.Messages) != 5 || req.Messages[4].ID != "1" || req.Messages[4].Role != "tool" || !strings.Contains(req.Messages[4].Content, "hello") {
			t.Errorf("bad history: %+v", req.Messages)
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done fake-key"}}]}`)
	})
	answer, err := a.run(context.Background(), "test", "edit", 2)
	if err != nil || answer != "done [redacted]" {
		t.Fatal(answer, err)
	}
}

func TestErrors(t *testing.T) {
	for _, body := range []string{"", "{", `{"choices":[]}`, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"partial"}}]}`} {
		a := mock(t, func(w http.ResponseWriter, r *http.Request) {
			if body == "" {
				w.WriteHeader(401)
			}
			io.WriteString(w, body)
		})
		if _, err := a.run(context.Background(), "test", "task", 1); err == nil {
			t.Fatal("expected error")
		}
	}
}
func TestShell(t *testing.T) {
	var b capture
	if err := execute(context.Background(), "exit 7", &b); err == nil || err.Error() != "exit status 7" {
		t.Fatal(err)
	}
	b.Write(make([]byte, 50000))
	if !b.truncated || b.data.Len() != 32768 {
		t.Fatal("output limit")
	}
	cmd := "sleep 30"
	if runtime.GOOS == "windows" {
		cmd = "for /L %i in (1,1,99999999) do @echo x"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	execute(ctx, cmd, &b)
	if ctx.Err() == nil || time.Since(start) > 3*time.Second {
		t.Fatal("timeout failed")
	}
}
func BenchmarkTask(b *testing.B) {
	a := mock(b, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), "tool_call_id") {
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}]}`)
		} else {
			io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"shell","arguments":"{\"command\":\"echo hello\"}"}}]}}]}`)
		}
	})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := a.run(context.Background(), "test", "task", 2); err != nil {
			b.Fatal(err)
		}
	}
}

func TestResources(t *testing.T) {
	cycle := func() {
		for _, cmd := range []string{"echo ok", "exit 7"} {
			var out capture
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := execute(ctx, cmd, &out)
			cancel()
			if (err == nil) != (cmd == "echo ok") {
				t.Fatal(cmd, err)
			}
		}
	}
	for i := 0; i < 5; i++ {
		cycle()
	}
	// Windows runtime workers acquire thread handles, events and timers.
	// Require two full batches with no growth after the pool settles.
	previous, g := resources(t), runtime.NumGoroutine()
	stable := 0
	for batch := 1; batch <= 8; batch++ {
		for i := 0; i < 30; i++ {
			cycle()
		}
		current, h := resources(t), runtime.NumGoroutine()
		threads, _ := runtime.ThreadCreateProfile(nil)
		t.Logf("%d commands: descriptors/handles %d -> %d, goroutines %d -> %d, threads %d", batch*60, previous, current, g, h, threads)
		if current <= previous && h <= g {
			stable++
			if stable == 2 {
				return
			}
		} else {
			stable = 0
		}
		previous = current
	}
	t.Error("resource counts did not stabilize")
}
