package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

// tracer returns a factory whose middleware appends "<name>:pre" and
// "<name>:post" to *log around the next handler.
func tracer(name string, log *[]string) middleware.Factory {
	return func(map[string]any) (middleware.Middleware, error) {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				*log = append(*log, name+":pre")
				next.ServeHTTP(w, r)
				*log = append(*log, name+":post")
			})
		}, nil
	}
}

func TestRegister_DuplicatePanics(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var log []string
	reg.Register("a", tracer("a", &log))

	defer func() {
		v := recover()
		if v == nil || !strings.Contains(v.(string), `"a" already registered`) {
			t.Fatalf("recover() = %v, want duplicate panic", v)
		}
	}()
	reg.Register("a", tracer("a", &log))
}

func TestRegister_InvalidArgumentsPanic(t *testing.T) {
	t.Parallel()

	var log []string
	for name, fn := range map[string]func(*middleware.Registry){
		"empty name":  func(r *middleware.Registry) { r.Register("", tracer("x", &log)) },
		"nil factory": func(r *middleware.Registry) { r.Register("x", nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("Register did not panic")
				}
			}()
			fn(middleware.NewRegistry())
		})
	}
}

func TestBuild_UnknownNameListsAvailable(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var log []string
	reg.Register("logging", tracer("logging", &log))
	reg.Register("auth", tracer("auth", &log))

	_, err := reg.Build("waf", nil)
	if err == nil {
		t.Fatal("Build() error = nil, want unknown middleware error")
	}
	if want := `unknown middleware "waf" (available: auth, logging)`; err.Error() != want {
		t.Fatalf("Build() error = %q, want %q", err, want)
	}
}

func TestBuild_FactoryErrors(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	boom := errors.New("boom")
	reg.Register("bad", func(map[string]any) (middleware.Middleware, error) { return nil, boom })
	reg.Register("nil", func(map[string]any) (middleware.Middleware, error) { return nil, nil })

	if _, err := reg.Build("bad", nil); !errors.Is(err, boom) {
		t.Fatalf("Build(bad) error = %v, want %v", err, boom)
	}
	if _, err := reg.Build("nil", nil); err == nil || !strings.Contains(err.Error(), "returned nil") {
		t.Fatalf("Build(nil) error = %v, want nil-middleware error", err)
	}
}

func TestBuild_PassesConfig(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var got map[string]any
	reg.Register("cfg", func(cfg map[string]any) (middleware.Middleware, error) {
		got = cfg
		return func(next http.Handler) http.Handler { return next }, nil
	})

	if _, err := reg.Build("cfg", map[string]any{"rps": 100}); err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if got["rps"] != 100 {
		t.Fatalf("factory got cfg %v, want rps=100", got)
	}
}

func TestNamesAndHas(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var log []string
	reg.Register("b", tracer("b", &log))
	reg.Register("a", tracer("a", &log))

	if got := strings.Join(reg.Names(), ","); got != "a,b" {
		t.Fatalf("Names() = %q, want %q", got, "a,b")
	}
	if !reg.Has("a") || reg.Has("c") {
		t.Fatalf("Has(a)=%v Has(c)=%v, want true false", reg.Has("a"), reg.Has("c"))
	}
}

func TestBuildChain_Order(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		chain []string
		want  string
	}{
		{"empty", nil, "final"},
		{"one", []string{"a"}, "a:pre final a:post"},
		{"config order is outermost first", []string{"a", "b", "c"},
			"a:pre b:pre c:pre final c:post b:post a:post"},
		{"reordered", []string{"c", "a", "b"},
			"c:pre a:pre b:pre final b:post a:post c:post"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var log []string
			reg := middleware.NewRegistry()
			for _, n := range []string{"a", "b", "c"} {
				reg.Register(n, tracer(n, &log))
			}
			cfgs := make([]middleware.Config, 0, len(tt.chain))
			for _, n := range tt.chain {
				cfgs = append(cfgs, middleware.Config{Name: n})
			}
			final := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { log = append(log, "final") })

			h, err := reg.BuildChain(cfgs, final)
			if err != nil {
				t.Fatalf("BuildChain() error = %v", err)
			}
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

			if got := strings.Join(log, " "); got != tt.want {
				t.Fatalf("order = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildChain_ShortCircuit(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	reg.Register("deny", func(map[string]any) (middleware.Middleware, error) {
		return func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "forbidden", http.StatusForbidden)
			})
		}, nil
	})
	called := false
	final := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })

	h, err := reg.BuildChain([]middleware.Config{{Name: "deny"}}, final)
	if err != nil {
		t.Fatalf("BuildChain() error = %v", err)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if called || rr.Code != http.StatusForbidden {
		t.Fatalf("final called=%v status=%d, want false %d", called, rr.Code, http.StatusForbidden)
	}
}

func TestBuildChain_ErrorNamesEntry(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var log []string
	reg.Register("a", tracer("a", &log))

	_, err := reg.BuildChain([]middleware.Config{{Name: "a"}, {Name: "nope"}}, http.NotFoundHandler())
	if err == nil || !strings.HasPrefix(err.Error(), `middlewares[1] "nope": unknown middleware`) {
		t.Fatalf("BuildChain() error = %v, want middlewares[1] unknown", err)
	}
}

func TestBuildChain_SharesOneInfo(t *testing.T) {
	t.Parallel()

	reg := middleware.NewRegistry()
	var seen []*mwctx.Info
	probe := func(map[string]any) (middleware.Middleware, error) {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = append(seen, mwctx.From(r.Context()))
				next.ServeHTTP(w, r)
			})
		}, nil
	}
	reg.Register("p1", probe)
	reg.Register("p2", probe)
	final := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mwctx.From(r.Context()).SetBackend("http://b1")
		w.WriteHeader(http.StatusAccepted)
	})

	h, err := reg.BuildChain([]middleware.Config{{Name: "p1"}, {Name: "p2"}}, final)
	if err != nil {
		t.Fatalf("BuildChain() error = %v", err)
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if len(seen) != 2 || seen[0] == nil || seen[0] != seen[1] {
		t.Fatalf("middlewares saw %v, want the same non-nil Info twice", seen)
	}
	if seen[0].Backend != "http://b1" || seen[0].Status() != http.StatusAccepted {
		t.Fatalf("Info = {Backend:%q Status:%d}, want http://b1 202", seen[0].Backend, seen[0].Status())
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()

	type opts struct {
		RPS     float64       `koanf:"rps"`
		Burst   int           `koanf:"burst"`
		Timeout time.Duration `koanf:"timeout"`
		Level   string        `koanf:"level"`
	}

	t.Run("nil keeps defaults", func(t *testing.T) {
		t.Parallel()
		o := opts{Level: "info"}
		if err := middleware.Decode(nil, &o); err != nil || o.Level != "info" {
			t.Fatalf("Decode(nil) = %v, %+v", err, o)
		}
	})
	t.Run("weak types and durations", func(t *testing.T) {
		t.Parallel()
		var o opts
		err := middleware.Decode(map[string]any{"rps": "2.5", "burst": "10", "timeout": "30s"}, &o)
		if err != nil {
			t.Fatalf("Decode() error = %v", err)
		}
		if o.RPS != 2.5 || o.Burst != 10 || o.Timeout != 30*time.Second {
			t.Fatalf("Decode() = %+v", o)
		}
	})
	t.Run("unknown key fails", func(t *testing.T) {
		t.Parallel()
		var o opts
		err := middleware.Decode(map[string]any{"rsp": 100}, &o)
		if err == nil || !strings.Contains(err.Error(), "rsp") {
			t.Fatalf("Decode() error = %v, want unused key rsp", err)
		}
	})
	t.Run("wrong type fails", func(t *testing.T) {
		t.Parallel()
		var o opts
		if err := middleware.Decode(map[string]any{"burst": "many"}, &o); err == nil {
			t.Fatal("Decode() error = nil, want type error")
		}
	})
}
