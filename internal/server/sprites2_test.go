package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/intentius/spritzer/internal/clock"
)

func newModeHarness(t *testing.T, opts Options) *harness {
	t.Helper()
	opts.Clock = clock.NewFake(clock.Real().Now())
	ts := httptest.NewServer(New(opts).Handler())
	t.Cleanup(ts.Close)
	return &harness{t: t, ts: ts}
}

// send performs a request with the given headers.
func (h *harness) send(method, path, body string, header map[string]string) (int, string) {
	h.t.Helper()
	req, err := http.NewRequest(method, h.ts.URL+path, strings.NewReader(body))
	if err != nil {
		h.t.Fatalf("new request: %v", err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := h.ts.Client().Do(req)
	if err != nil {
		h.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(out))
}

var (
	noVersion   = map[string]string(nil)
	withVersion = map[string]string{"Sprites-Api-Version": "2026-12-01"}
	withBeta    = map[string]string{"Sprites-Api-Beta": "2026-12-01"}
	oldVersion  = map[string]string{"Sprites-Api-Version": "2026-01-09"}
)

func unsupportedBody(call string) string {
	return `{"error":"` + call + ` is not supported on Sprites 2","code":"unsupported_on_sprites_2"}`
}

// Every endpoint Sprites 2 drops, in both exec modes.
func TestSprites2RemovedEndpoints(t *testing.T) {
	for _, mode := range []string{"interpreter", "container"} {
		t.Run(mode, func(t *testing.T) {
			opts := Options{Sprites2: true}
			if mode == "container" {
				opts.Runtime, opts.URLDomain = &stubRuntime{}, "localhost"
			}
			h := newModeHarness(t, opts)
			h.createSprite("box")
			for _, e := range removedEndpoints {
				path := "/v1/sprites/box/" + strings.Replace(e.pattern, "{svc}", "web", 1) + "?path=/work/x"
				call := e.method + " /" + e.name
				for _, header := range []map[string]string{noVersion, oldVersion} {
					st, body := h.send(e.method, path, "", header)
					if st != http.StatusConflict || body != unsupportedBody(call) {
						t.Errorf("%s unversioned %v: %d %s", call, header, st, body)
					}
				}
				want := http.StatusNotFound
				if e.conflictWhenVersioned {
					want = http.StatusConflict
				}
				for _, header := range []map[string]string{withVersion, withBeta} {
					if st, body := h.send(e.method, path, "", header); st != want {
						t.Errorf("%s versioned %v: %d %s, want %d", call, header, st, body, want)
					}
				}
			}
		})
	}
}

// The default mode answers these as before, whether or not a version is named.
func TestSprites2OffByDefault(t *testing.T) {
	h := newModeHarness(t, Options{})
	h.createSprite("box")
	for _, header := range []map[string]string{noVersion, withVersion} {
		for _, step := range []struct {
			method, path, body string
			status             int
			want               string
		}{
			{"PUT", "fs/write?path=/work/x", "hi", http.StatusOK, `{}`},
			{"GET", "fs/read?path=/work/x", "", http.StatusOK, "hi"},
			{"GET", "fs/list?path=/work", "", http.StatusOK, ""},
			{"DELETE", "fs/delete?path=/work/x", "", http.StatusOK, `{}`},
			{"POST", "policy/network", `{"rules":[]}`, http.StatusNoContent, ""},
		} {
			st, body := h.send(step.method, "/v1/sprites/box/"+step.path, step.body, header)
			if st != step.status || (step.want != "" && body != step.want) {
				t.Errorf("%s %s %v: %d %s", step.method, step.path, header, st, body)
			}
		}
		// The interpreter has no signal route, with the mode off.
		if st, _ := h.send("POST", "/v1/sprites/box/services/web/signal", "", header); st != http.StatusNotFound {
			t.Errorf("signal %v: %d, want 404", header, st)
		}
	}
}

func TestSprites2NetworkPolicy(t *testing.T) {
	h := newModeHarness(t, Options{Sprites2: true})
	h.createSprite("box")
	const url, rules = "/v1/sprites/box/policy/network", `{"rules":[{"domain":"example.com","action":"allow"}]}`

	if st, body := h.send("POST", url, rules, noVersion); st != http.StatusNoContent || body != "" {
		t.Fatalf("unversioned set: %d %s", st, body)
	}
	for _, header := range []map[string]string{withVersion, withBeta} {
		st, body := h.send("POST", url, rules, header)
		if st != http.StatusOK || !strings.Contains(body, `"domain":"example.com"`) {
			t.Fatalf("versioned set %v: %d %s", header, st, body)
		}
	}
	for _, header := range []map[string]string{noVersion, withVersion} {
		if st, body := h.send("GET", url, "", header); st != http.StatusOK || !strings.Contains(body, "example.com") {
			t.Fatalf("get %v: %d %s", header, st, body)
		}
	}
	if st, body := h.send("POST", "/v1/sprites/nope/policy/network", rules, withVersion); st != http.StatusNotFound {
		t.Fatalf("unknown sprite: %d %s", st, body)
	}
}

// A call Sprites 2 keeps works with and without a version.
func TestSprites2KeptEndpoints(t *testing.T) {
	h := newModeHarness(t, Options{Sprites2: true})
	h.createSprite("box")
	for _, header := range []map[string]string{noVersion, withVersion} {
		if st, body := h.send("PUT", "/v1/sprites/box/fs/write?path=/work/x", "hi", header); st != http.StatusOK {
			t.Fatalf("write %v: %d %s", header, st, body)
		}
		if st, body := h.send("GET", "/v1/sprites/box", "", header); st != http.StatusOK || !strings.Contains(body, `"/work/x":"hi"`) {
			t.Fatalf("get %v: %d %s", header, st, body)
		}
	}
}

func TestSprites2Health(t *testing.T) {
	for _, on := range []bool{false, true} {
		h := newModeHarness(t, Options{Sprites2: on})
		var got struct {
			SpritesAPI  string   `json:"sprites_api"`
			Implemented []string `json:"implemented"`
		}
		_, raw := h.do("GET", "/_spritzer/health", nil)
		h.mustJSON(raw, &got)
		if want := map[bool]string{true: "2026-12-01"}[on]; got.SpritesAPI != want {
			t.Errorf("sprites2=%v: sprites_api %q", on, got.SpritesAPI)
		}
		if listed := slices.Contains(got.Implemented, "GET /v1/sprites/{id}/fs/read"); listed == on {
			t.Errorf("sprites2=%v: fs/read listed = %v", on, listed)
		}
	}
}
