package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/imankhadiv/f9s/internal/tools"
)

func ident(s string) string { return s }

func TestOllamaExplain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["model"] != "m" || req["stream"] != false {
			t.Errorf("payload = %v", req)
		}
		io.WriteString(w, `{"message":{"role":"assistant","content":"HYPOTHESIS: skew"}}`)
	}))
	defer srv.Close()
	p := &ollamaNative{url: srv.URL + "/", model: "m"}
	got, err := p.Explain(context.Background(), "evidence")
	if err != nil || got != "HYPOTHESIS: skew" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestOllamaHTTPAndDecodeErrors(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	}))
	defer bad.Close()
	_, err := (&ollamaNative{url: bad.URL, model: "m"}).Explain(context.Background(), "e")
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Errorf("want status error with body, got %v", err)
	}
	junk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "not json")
	}))
	defer junk.Close()
	_, err = (&ollamaNative{url: junk.URL, model: "m"}).Explain(context.Background(), "e")
	if err == nil || !strings.Contains(err.Error(), "bad response") {
		t.Errorf("want bad response error, got %v", err)
	}
}

// scripted serves canned /api/chat replies in order, repeating the last.
func scripted(t *testing.T, replies ...string) (*httptest.Server, *int32) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(atomic.AddInt32(&n, 1)) - 1
		if i >= len(replies) {
			i = len(replies) - 1
		}
		io.WriteString(w, replies[i])
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestOllamaToolLoopQueuesMutationsNeverRuns(t *testing.T) {
	srv, _ := scripted(t,
		`{"message":{"role":"assistant","tool_calls":[{"function":{"name":"cancel_job","arguments":{"jid":"abc"}}}]}}`,
		`{"message":{"role":"assistant","content":"queued a cancel"}}`,
	)
	p := &ollamaNative{url: srv.URL, model: "m"}
	var proposals []Proposal
	var steps []string
	// A nil client would panic if the loop ever executed the mutation.
	out, err := p.Investigate(context.Background(), "seed", tools.New(nil, "prod"), ident,
		func(s string) { steps = append(steps, s) },
		func(pr Proposal) { proposals = append(proposals, pr) })
	if err != nil || out != "queued a cancel" {
		t.Fatalf("got %q, %v", out, err)
	}
	if len(proposals) != 1 || proposals[0].Tool != "cancel_job" || proposals[0].Args["jid"] != "abc" {
		t.Errorf("proposals = %+v", proposals)
	}
	if len(steps) != 1 || !strings.Contains(steps[0], "cancel_job") {
		t.Errorf("steps = %v", steps)
	}
}

func TestOllamaToolLoopEmptyResponsesGiveUp(t *testing.T) {
	srv, n := scripted(t, `{"message":{"role":"assistant","content":"  "}}`)
	p := &ollamaNative{url: srv.URL, model: "m"}
	_, err := p.Ask(context.Background(), "seed", tools.New(nil, "prod"), ident, func(string) {}, nil)
	if err == nil || !strings.Contains(err.Error(), "empty responses") {
		t.Fatalf("err = %v", err)
	}
	if *n != 2 {
		t.Errorf("want exactly 2 attempts, got %d", *n)
	}
}

func TestOllamaToolLoopDuplicateCallsExhaustSteps(t *testing.T) {
	srv, _ := scripted(t,
		`{"message":{"role":"assistant","tool_calls":[{"function":{"name":"nope","arguments":{}}}]}}`)
	p := &ollamaNative{url: srv.URL, model: "m"}
	_, err := p.Investigate(context.Background(), "seed", tools.New(nil, "prod"), ident, func(string) {}, nil)
	if err == nil || !strings.Contains(err.Error(), "repeating identical calls") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolRunnerUnknownAndDuplicate(t *testing.T) {
	tr := newToolRunner(tools.New(nil, "prod"), ident, nil)
	if got := tr.run(context.Background(), "nope", nil); !strings.Contains(got, "unknown tool") {
		t.Errorf("got %q", got)
	}
	if got := tr.run(context.Background(), "nope", nil); !strings.Contains(got, "already ran") || tr.dupes != 1 {
		t.Errorf("got %q dupes=%d", got, tr.dupes)
	}
}

func TestStepExhaustionMessages(t *testing.T) {
	tr := newToolRunner(nil, ident, nil)
	if err := stepExhaustion(tr, 10); !strings.Contains(err.Error(), "all 10 steps") {
		t.Errorf("err = %v", err)
	}
	tr.dupes = 2
	if err := stepExhaustion(tr, 10); !strings.Contains(err.Error(), "repeating") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenAICompatExplain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path=%q auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()
	p := &openAICompat{name: "openai", url: srv.URL, model: "m", key: "k"}
	if got, err := p.Explain(context.Background(), "e"); err != nil || got != "ok" {
		t.Fatalf("got %q, %v", got, err)
	}
	if p.Name() != "openai/m" {
		t.Errorf("name = %q", p.Name())
	}
}

func TestOpenAICompatExplainErrors(t *testing.T) {
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[]}`)
	}))
	defer empty.Close()
	_, err := (&openAICompat{name: "openai", url: empty.URL}).Explain(context.Background(), "e")
	if err == nil || !strings.Contains(err.Error(), "no choices") {
		t.Errorf("err = %v", err)
	}
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer denied.Close()
	_, err = (&openAICompat{name: "openai", url: denied.URL}).Explain(context.Background(), "e")
	if err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("err = %v", err)
	}
}

func TestToolSchemasMarkProposalsAndRequiredParams(t *testing.T) {
	schemas := toolSchemas(tools.New(nil, "prod"))
	if len(schemas) == 0 {
		t.Fatal("no schemas")
	}
	var cancel map[string]any
	for _, s := range schemas {
		if s["type"] != "function" {
			t.Errorf("type = %v", s["type"])
		}
		fn := s["function"].(map[string]any)
		if fn["name"] == "cancel_job" {
			cancel = fn
		}
	}
	if cancel == nil {
		t.Fatal("cancel_job missing from the schema list")
	}
	if d, _ := cancel["description"].(string); !strings.HasPrefix(d, "[PROPOSAL") {
		t.Errorf("mutating tool not marked as a proposal: %q", d)
	}
	params := cancel["parameters"].(map[string]any)
	if req, _ := params["required"].([]string); len(req) == 0 {
		t.Errorf("cancel_job should require a job id: %v", params["required"])
	}
}

const openAIToolCall = `{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"cancel_job","arguments":"{\"jid\":\"abc\"}"}}]}}]}`

func TestOpenAICompatToolLoopQueuesMutationsNeverRuns(t *testing.T) {
	var bodies []string
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if atomic.AddInt32(&n, 1) == 1 {
			io.WriteString(w, openAIToolCall)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"queued a cancel"}}]}`)
	}))
	defer srv.Close()
	p := &openAICompat{name: "openai", url: srv.URL, model: "m", key: "k"}
	var proposals []Proposal
	var steps []string
	// A nil client would panic if the loop ever executed the mutation.
	out, err := p.Investigate(context.Background(), "seed", tools.New(nil, "prod"), ident,
		func(s string) { steps = append(steps, s) },
		func(pr Proposal) { proposals = append(proposals, pr) })
	if err != nil || out != "queued a cancel" {
		t.Fatalf("got %q, %v", out, err)
	}
	if len(proposals) != 1 || proposals[0].Tool != "cancel_job" || proposals[0].Args["jid"] != "abc" {
		t.Errorf("proposals = %+v", proposals)
	}
	if len(steps) != 1 || !strings.Contains(steps[0], "cancel_job(jid=abc)") {
		t.Errorf("steps = %v", steps)
	}
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"role":"tool"`) || !strings.Contains(bodies[1], "QUEUED") {
		t.Errorf("second request should echo the QUEUED tool result: %v", bodies)
	}
	if !strings.Contains(bodies[0], "SRE investigator") {
		t.Errorf("Investigate should use the investigation prompt: %s", bodies[0])
	}
}

func TestOpenAICompatAskUsesConversationalPrompt(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		io.WriteString(w, `{"choices":[{"message":{"content":"all good"}}]}`)
	}))
	defer srv.Close()
	p := &openAICompat{name: "openai", url: srv.URL, model: "m"}
	out, err := p.Ask(context.Background(), "is it ok?", tools.New(nil, "prod"), ident, func(string) {}, nil)
	if err != nil || out != "all good" {
		t.Fatalf("got %q, %v", out, err)
	}
	if !strings.Contains(body, "answering an operator's questions") {
		t.Errorf("Ask should use the conversational prompt: %s", body)
	}
}

func TestOpenAICompatToolLoopErrors(t *testing.T) {
	run := func(handler http.HandlerFunc) error {
		srv := httptest.NewServer(handler)
		defer srv.Close()
		p := &openAICompat{name: "openai", url: srv.URL, model: "m"}
		_, err := p.Ask(context.Background(), "q", tools.New(nil, "prod"), ident, func(string) {}, nil)
		return err
	}
	if err := run(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("http error: %v", err)
	}
	if err := run(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[]}`)
	}); err == nil || !strings.Contains(err.Error(), "bad response") {
		t.Errorf("no choices: %v", err)
	}
	var n int32
	if err := run(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":" "}}]}`)
	}); err == nil || !strings.Contains(err.Error(), "empty responses") || n != 2 {
		t.Errorf("empty: %v after %d calls", err, n)
	}
}

func TestOpenAICompatToolLoopDuplicateCallsExhaustSteps(t *testing.T) {
	srv, _ := scripted(t, `{"choices":[{"message":{"tool_calls":[{"id":"c","function":{"name":"nope","arguments":"{}"}}]}}]}`)
	p := &openAICompat{name: "openai", url: srv.URL, model: "m"}
	_, err := p.Investigate(context.Background(), "seed", tools.New(nil, "prod"), ident, func(string) {}, nil)
	if err == nil || !strings.Contains(err.Error(), "repeating identical calls") {
		t.Fatalf("err = %v", err)
	}
}

func TestRawCallsFallsBackToEmptyArray(t *testing.T) {
	if got := string(rawCalls([]byte(`not json`))); got != "[]" {
		t.Errorf("got %q", got)
	}
	if got := string(rawCalls([]byte(`{"choices":[{"message":{"tool_calls":[{"id":"x"}]}}]}`))); got != `[{"id":"x"}]` {
		t.Errorf("got %q", got)
	}
}

func TestDescribeCallSkipsEmptyArgs(t *testing.T) {
	if got := describeCall("get_job", map[string]string{"jid": "abc", "x": ""}); got != "→ get_job(jid=abc)" {
		t.Errorf("got %q", got)
	}
}
