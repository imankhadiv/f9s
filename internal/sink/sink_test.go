package sink

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSinkBodiesAndFilter(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, string(b))
		mu.Unlock()
	}))
	defer srv.Close()

	open := Event{Type: "alert_open", Kind: "skew", Job: "orders", Vertex: "agg", Peak: "100%", Context: "prod", Time: time.Now()}
	clear := Event{Type: "alert_close", Kind: "backpressure", Job: "orders", Context: "prod", Time: time.Now()}

	t.Run("slack shape", func(t *testing.T) {
		s, _ := Build([]Config{{Type: "slack", URL: srv.URL}})
		mu.Lock()
		got = nil
		mu.Unlock()
		if errs := Dispatch(context.Background(), s, open); errs != nil {
			t.Fatal(errs)
		}
		var payload map[string]string
		json.Unmarshal([]byte(got[0]), &payload)
		if !strings.Contains(payload["text"], "skew FIRED") || !strings.Contains(payload["text"], "peak 100%") {
			t.Fatalf("bad slack text: %s", payload["text"])
		}
	})

	t.Run("openOnly filter drops clears", func(t *testing.T) {
		s, _ := Build([]Config{{Type: "webhook", URL: srv.URL, OpenOnly: true}})
		mu.Lock()
		got = nil
		mu.Unlock()
		Dispatch(context.Background(), s, clear)
		if len(got) != 0 {
			t.Fatalf("openOnly forwarded a clear: %v", got)
		}
		Dispatch(context.Background(), s, open)
		if len(got) != 1 {
			t.Fatalf("openOnly dropped an open: %d", len(got))
		}
	})

	t.Run("minKind filter", func(t *testing.T) {
		s, _ := Build([]Config{{Type: "webhook", URL: srv.URL, MinKind: "skew"}})
		mu.Lock()
		got = nil
		mu.Unlock()
		Dispatch(context.Background(), s, clear) // backpressure — filtered
		Dispatch(context.Background(), s, open)  // skew — passes
		if len(got) != 1 {
			t.Fatalf("minKind: want 1 delivery, got %d", len(got))
		}
	})

	t.Run("alertmanager array with endsAt on clear", func(t *testing.T) {
		s, _ := Build([]Config{{Type: "alertmanager", URL: srv.URL}})
		mu.Lock()
		got = nil
		mu.Unlock()
		Dispatch(context.Background(), s, clear)
		var arr []map[string]any
		json.Unmarshal([]byte(got[0]), &arr)
		if len(arr) != 1 || arr[0]["endsAt"] == nil {
			t.Fatalf("alertmanager clear missing endsAt: %s", got[0])
		}
	})

	t.Run("unknown type errors", func(t *testing.T) {
		if _, err := Build([]Config{{Type: "carrierpigeon"}}); err == nil {
			t.Fatal("unknown sink type must error, not silently drop")
		}
	})
}

func TestOneFailingSinkDoesNotBlockOthers(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()
	s, _ := Build([]Config{{Type: "webhook", URL: "http://127.0.0.1:1"}, {Type: "webhook", URL: ok.URL}})
	errs := Dispatch(context.Background(), s, Event{Type: "alert_open", Kind: "skew", Job: "j", Time: time.Now()})
	if len(errs) != 1 {
		t.Fatalf("want 1 error from the dead sink, got %d", len(errs))
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = rt
	t.Cleanup(func() { http.DefaultClient.Transport = old })
}

func TestPagerDutyTriggerAndResolve(t *testing.T) {
	var got []map[string]any
	status := 202
	withTransport(t, rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://events.pagerduty.com/v2/enqueue" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		got = append(got, m)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(""))}, nil
	}))

	sinks, err := Build([]Config{{Type: "pagerduty", RoutingKey: "rk"}})
	if err != nil || len(sinks) != 1 {
		t.Fatalf("build: %v %v", sinks, err)
	}
	if sinks[0].Name() != "pagerduty" {
		t.Errorf("name = %q", sinks[0].Name())
	}
	ev := Event{Type: "alert_open", Kind: "backpressure", Job: "j1", Vertex: "v1", Context: "dev", Time: time.Now()}
	if errs := Dispatch(context.Background(), sinks, ev); len(errs) != 0 {
		t.Fatalf("open: %v", errs)
	}
	ev.Type = "alert_close"
	if errs := Dispatch(context.Background(), sinks, ev); len(errs) != 0 {
		t.Fatalf("close: %v", errs)
	}
	if len(got) != 2 {
		t.Fatalf("requests = %d", len(got))
	}
	if got[0]["event_action"] != "trigger" || got[1]["event_action"] != "resolve" {
		t.Errorf("actions = %v, %v", got[0]["event_action"], got[1]["event_action"])
	}
	if got[0]["routing_key"] != "rk" || got[0]["dedup_key"] != got[1]["dedup_key"] {
		t.Errorf("routing/dedup mismatch: %v", got)
	}

	status = 500
	errs := Dispatch(context.Background(), sinks, ev)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "HTTP 500") {
		t.Errorf("want HTTP 500 error, got %v", errs)
	}
}

func TestPagerDutyTransportError(t *testing.T) {
	withTransport(t, rtFunc(func(*http.Request) (*http.Response, error) {
		return nil, io.ErrUnexpectedEOF
	}))
	s := &pagerdutySink{routingKey: "rk"}
	if err := s.Deliver(context.Background(), Event{Type: "alert_open"}); err == nil {
		t.Error("expected transport error")
	}
}
