package mwctx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnsure_AttachesOnce(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if From(r.Context()) != nil {
		t.Fatal("fresh request already has Info")
	}

	w1, r1, info1 := Ensure(rr, r)
	if info1 == nil || From(r1.Context()) != info1 {
		t.Fatal("Ensure did not attach Info to the request")
	}
	if _, ok := w1.(*responseWriter); !ok {
		t.Fatalf("Ensure returned writer %T, want *responseWriter", w1)
	}

	w2, r2, info2 := Ensure(w1, r1)
	if info2 != info1 || r2 != r1 || w2 != w1 {
		t.Fatal("second Ensure changed the request, writer or Info")
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write func(http.ResponseWriter)
		want  int
		wrote bool
	}{
		{"nothing written", func(http.ResponseWriter) {}, http.StatusOK, false},
		{"body only", func(w http.ResponseWriter) { _, _ = w.Write([]byte("x")) }, http.StatusOK, true},
		{"explicit", func(w http.ResponseWriter) { w.WriteHeader(http.StatusTeapot) }, http.StatusTeapot, true},
		{"first header wins", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusCreated)
			w.WriteHeader(http.StatusInternalServerError)
		}, http.StatusCreated, true},
		{"body then header", func(w http.ResponseWriter) {
			_, _ = w.Write([]byte("x"))
			w.WriteHeader(http.StatusBadGateway)
		}, http.StatusOK, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			w, _, info := Ensure(rr, httptest.NewRequest(http.MethodGet, "/", nil))
			tt.write(w)
			if info.Status() != tt.want || info.WroteHeader() != tt.wrote {
				t.Fatalf("Status()=%d WroteHeader()=%v, want %d %v", info.Status(), info.WroteHeader(), tt.want, tt.wrote)
			}
			if tt.wrote && rr.Code != tt.want {
				t.Fatalf("underlying code = %d, want %d", rr.Code, tt.want)
			}
		})
	}
}

func TestNilInfoIsSafe(t *testing.T) {
	t.Parallel()

	var info *Info
	info.SetBackend("http://x")
	if info.Status() != http.StatusOK || info.WroteHeader() {
		t.Fatal("nil Info should report 200 and no header")
	}
	if From(context.Background()) != nil {
		t.Fatal("From(background) should be nil")
	}
}

func TestSetBackendAndUnwrap(t *testing.T) {
	t.Parallel()

	rr := httptest.NewRecorder()
	w, _, info := Ensure(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	info.SetBackend("http://b1")
	if info.Backend != "http://b1" {
		t.Fatalf("Backend = %q", info.Backend)
	}
	if got := w.(interface{ Unwrap() http.ResponseWriter }).Unwrap(); got != rr {
		t.Fatal("Unwrap() did not return the underlying writer")
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		t.Fatalf("Flush through ResponseController: %v", err)
	}
}
