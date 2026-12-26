package server

import (
	"net/http"
	"slices"
)

// This file is Sprites 2 mode (Options.Sprites2): the calls Fly's Sprites 2
// answers differently. It sits in front of the router, so it covers interpreter
// and container exec mode alike, and every call it does not name is served as
// without the mode. docs/sprites-2.md lists what it covers and where each
// answer comes from.

const (
	// apiVersionHeader names the API version a client speaks;
	// apiBetaHeader is the older spelling Sprites 2 still accepts.
	apiVersionHeader = "Sprites-Api-Version"
	apiBetaHeader    = "Sprites-Api-Beta"
	sprites2Version  = "2026-12-01"

	codeUnsupportedOnSprites2 = "unsupported_on_sprites_2"
)

// unsupportedResponse is the body of the 409 an unversioned call gets for an
// endpoint Sprites 2 does not have.
type unsupportedResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// removedEndpoint is a call that exists in the unversioned API and not in
// Sprites 2. name is how the 409 message names it.
type removedEndpoint struct {
	method, pattern, name string
	// conflictWhenVersioned keeps the 409 for a versioned call. The others
	// answer 404 to one.
	conflictWhenVersioned bool
}

var removedEndpoints = []removedEndpoint{
	{method: "GET", pattern: "fs/read", name: "fs/read"},
	{method: "GET", pattern: "fs/list", name: "fs/list"},
	{method: "DELETE", pattern: "fs/delete", name: "fs/delete"},
	{method: "POST", pattern: "fs/rename", name: "fs/rename"},
	{method: "POST", pattern: "fs/copy", name: "fs/copy"},
	{method: "POST", pattern: "fs/chmod", name: "fs/chmod"},
	{method: "POST", pattern: "fs/chown", name: "fs/chown"},
	{method: "GET", pattern: "policy/privileges", name: "policy/privileges"},
	{method: "POST", pattern: "policy/privileges", name: "policy/privileges"},
	{method: "DELETE", pattern: "policy/privileges", name: "policy/privileges"},
	{method: "GET", pattern: "policy/resources", name: "policy/resources"},
	{method: "POST", pattern: "policy/resources", name: "policy/resources"},
	{method: "DELETE", pattern: "policy/resources", name: "policy/resources"},
	{method: "POST", pattern: "services/{svc}/signal", name: "services/signal", conflictWhenVersioned: true},
}

// versioned reports whether the request names the Sprites 2 API version.
func versioned(r *http.Request) bool {
	return r.Header.Get(apiVersionHeader) == sprites2Version || r.Header.Get(apiBetaHeader) == sprites2Version
}

// sprites2Routes puts the Sprites 2 answers in front of next.
func (s *Server) sprites2Routes(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", next)
	for _, e := range removedEndpoints {
		mux.HandleFunc(e.method+" /v1/sprites/{id}/"+e.pattern, func(w http.ResponseWriter, r *http.Request) {
			call := e.method + " /" + e.name
			if versioned(r) && !e.conflictWhenVersioned {
				s.writeError(w, http.StatusNotFound, "no endpoint "+call+" on Sprites 2")
				return
			}
			writeJSON(w, http.StatusConflict, unsupportedResponse{
				Error: call + " is not supported on Sprites 2",
				Code:  codeUnsupportedOnSprites2,
			})
		})
	}
	// A versioned policy update answers 200 with the rules, not 204.
	mux.HandleFunc("POST /v1/sprites/{id}/policy/network", func(w http.ResponseWriter, r *http.Request) {
		if !versioned(r) {
			next.ServeHTTP(w, r)
			return
		}
		s.setPolicyVersioned(w, r)
	})
	return mux
}

func (s *Server) setPolicyVersioned(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req policyBody
	if !s.decodeJSON(w, r, &req) {
		return
	}
	rules, err := s.store.SetPolicy(id, req.Rules)
	if s.handleLookupError(w, id, err) {
		return
	}
	writeJSON(w, http.StatusOK, policyBody{Rules: rules})
}

// sprites2Implemented drops the endpoints Sprites 2 does not have from the
// health report's list.
func sprites2Implemented(paths []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
		for _, e := range removedEndpoints {
			if p == e.method+" /v1/sprites/{id}/"+e.pattern {
				return true
			}
		}
		return false
	})
}
