// Package requestid gives every request an ID: it keeps a valid incoming
// X-Request-ID or generates one, forwards it to the backend, returns it to
// the client and hands it to the logging middleware.
package requestid

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/textproto"
	"strings"

	"github.com/csgurulabs/samo/internal/middleware"
	"github.com/csgurulabs/samo/internal/middleware/mwctx"
)

func init() {
	middleware.Register("requestid", New)
}

// DefaultHeader is the header used when the config names none.
const DefaultHeader = "X-Request-ID"

const maxLen = 128

// Config is the `config:` block of the requestid middleware.
type Config struct {
	// Header carrying the ID. Default X-Request-ID.
	Header string `koanf:"header"`
}

// New builds the requestid middleware.
func New(cfg map[string]any) (middleware.Middleware, error) {
	c := Config{Header: DefaultHeader}
	if err := middleware.Decode(cfg, &c); err != nil {
		return nil, err
	}
	if !validHeaderName(c.Header) {
		return nil, errors.New("header must be a non-empty header name")
	}
	header := textproto.CanonicalMIMEHeaderKey(c.Header)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w, r, info := mwctx.Ensure(w, r)
			id := r.Header.Get(header)
			if !validValue(id) {
				id = newID()
				r.Header.Set(header, id)
			}
			info.RequestID = id
			w.Header().Set(header, id)

			next.ServeHTTP(w, r)
		})
	}, nil
}

// validValue accepts 1..128 visible ASCII characters, so a client cannot
// inject spaces, control characters or huge values into logs.
func validValue(s string) bool {
	if s == "" || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// validHeaderName accepts an RFC 9110 token.
func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails on supported platforms
	return hex.EncodeToString(b[:])
}
