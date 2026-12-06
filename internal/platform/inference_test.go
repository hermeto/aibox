package platform

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hermeto/aibox/internal/exec"
)

// fakeModels answers GET /v1/models: the first failures calls get HTTP 500, then the
// listed models. It records the requests it served.
type fakeModels struct {
	mu       sync.Mutex
	failures int
	models   []string
	requests []*http.Request
}

func (f *fakeModels) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if len(f.requests) <= f.failures {
		return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}
	models := f.models
	if models == nil {
		models = []string{"sim-llama-8b"}
	}
	var items []string
	for _, m := range models {
		items = append(items, `{"id":"`+m+`","object":"model"}`)
	}
	body := `{"object":"list","data":[` + strings.Join(items, ",") + `]}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func (f *fakeModels) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func modelsClient(f *fakeModels) *http.Client { return &http.Client{Transport: f} }

func TestUpWaitsForInferenceEndpoint(t *testing.T) {
	r := gitFake().On("kind get clusters", exec.Result{Stdout: "aibox-local\n"}, nil)
	l, log := newLocal(t, r, &fakeKube{apps: readyApps()})
	f := &fakeModels{failures: 2, models: []string{"sim-llama-8b", "sim-qwen-7b"}}
	l.HTTPClient = modelsClient(f)
	_, err := l.Up(context.Background(), UpOptions{Timeout: time.Second, RepoURL: "https://e/x/y.git", Revision: "r",
		ExpectModels: []string{"sim-llama-8b", "sim-qwen-7b"}})
	if err != nil {
		t.Fatalf("Up: %v\n%s", err, log)
	}
	if f.calls() != 3 {
		t.Fatalf("probed %d times, want 3 (two HTTP 500, then ready)", f.calls())
	}
	req := f.requests[0]
	if req.URL.String() != "http://127.0.0.1:30080/v1/models" || !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer aibox-") {
		t.Fatalf("probe %s %q", req.URL, req.Header.Get("Authorization"))
	}
	if !strings.Contains(log.String(), "Waiting for the inference endpoint") {
		t.Fatalf("log lacks the wait:\n%s", log)
	}
}

func TestUpInferenceTimeoutNamesMissingModel(t *testing.T) {
	r := gitFake().On("kind get clusters", exec.Result{Stdout: "aibox-local\n"}, nil)
	l, _ := newLocal(t, r, &fakeKube{apps: readyApps()})
	l.HTTPClient = modelsClient(&fakeModels{models: []string{"sim-llama-8b"}})
	_, err := l.Up(context.Background(), UpOptions{Timeout: 50 * time.Millisecond, RepoURL: "https://e/x/y.git", Revision: "r",
		ExpectModels: []string{"sim-llama-8b", "sim-qwen-7b"}})
	if err == nil || !strings.Contains(err.Error(), "not listed yet: sim-qwen-7b") {
		t.Fatalf("got %v", err)
	}
}

func TestUpInferenceTimeoutReportsLastStatus(t *testing.T) {
	r := gitFake().On("kind get clusters", exec.Result{Stdout: "aibox-local\n"}, nil)
	l, _ := newLocal(t, r, &fakeKube{apps: readyApps()})
	l.HTTPClient = modelsClient(&fakeModels{failures: 1 << 30})
	_, err := l.Up(context.Background(), UpOptions{Timeout: 50 * time.Millisecond, RepoURL: "https://e/x/y.git", Revision: "r"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("got %v", err)
	}
}

func TestUpFromWorktreeDoesNotProbe(t *testing.T) {
	r := gitFake().On("kind get clusters", exec.Result{}, nil).
		OnPrefix("kubectl kustomize --enable-helm", exec.Result{Stdout: "apiVersion: v1\nkind: Service\nmetadata:\n  name: x\n"}, nil).
		OnPrefix("kubectl --context kind-aibox-local apply --server-side", exec.Result{}, nil)
	l, _ := newLocal(t, r, &fakeKube{})
	f := &fakeModels{}
	l.HTTPClient = modelsClient(f)
	if _, err := l.Up(context.Background(), UpOptions{Timeout: time.Second, FromWorktree: true}); err != nil {
		t.Fatal(err)
	}
	if f.calls() != 0 {
		t.Fatalf("worktree mode probed the endpoint %d time(s)", f.calls())
	}
}

func TestProbeModels(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		expect     []string
		want       string
	}{
		{"ready", `{"data":[{"id":"a"},{"id":"b"}]}`, 200, []string{"a", "b"}, ""},
		{"any model when none expected", `{"data":[{"id":"a"}]}`, 200, nil, ""},
		{"empty list", `{"data":[]}`, 200, nil, "no models listed"},
		{"missing model", `{"data":[{"id":"a"}]}`, 200, []string{"a", "b"}, "not listed yet: b"},
		{"invalid json", `not json`, 200, nil, "invalid JSON"},
		{"unauthorized", `{"error":"bad key"}`, 401, nil, `HTTP 401 {"error":"bad key"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.body)), Request: req}, nil
			})}
			got := probeModels(context.Background(), client, "http://x/v1/models", "k", c.expect)
			if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
