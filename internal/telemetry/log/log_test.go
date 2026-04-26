package log

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/techgurulabs/samo/internal/config"
)

func TestNew_JSON_Info(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger, _, err := New(config.LogConfig{Level: "info", Format: "json"}, &buf)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info("hello")

	var payload map[string]interface{}
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if got := payload["app"]; got != "samo" {
		t.Fatalf("app = %v, want samo", got)
	}
}

func TestNew_Text_Debug(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger, _, err := New(config.LogConfig{Level: "debug", Format: "text"}, &buf)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Debug("hello")

	output := buf.String()
	if !strings.Contains(output, "level=DEBUG") {
		t.Fatalf("output = %q, want debug level", output)
	}

	if !strings.Contains(output, "app=samo") {
		t.Fatalf("output = %q, want app=samo", output)
	}
}

func TestNew_InvalidLevel(t *testing.T) {
	t.Parallel()

	_, _, err := New(config.LogConfig{Level: "trace", Format: "json"}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}
}

func TestNew_InvalidFormat(t *testing.T) {
	t.Parallel()

	_, _, err := New(config.LogConfig{Level: "info", Format: "xml"}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}
}

func TestLevelVar_Set_AffectsHandler(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger, levelVar, err := New(config.LogConfig{Level: "info", Format: "text"}, &buf)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Debug("before")
	if strings.Contains(buf.String(), "before") {
		t.Fatalf("debug log emitted before level change: %q", buf.String())
	}

	levelVar.Set(-4)
	logger.Debug("after")
	if !strings.Contains(buf.String(), "after") {
		t.Fatalf("output = %q, want debug message after level change", buf.String())
	}
}

func TestParseLevel_AllValues(t *testing.T) {
	t.Parallel()

	for _, level := range []string{"debug", "info", "warn", "error"} {
		if _, err := ParseLevel(level); err != nil {
			t.Fatalf("ParseLevel(%q) error = %v", level, err)
		}
	}
}

func TestParseLevel_InvalidReturnsErr(t *testing.T) {
	t.Parallel()

	if _, err := ParseLevel("trace"); err == nil {
		t.Fatal("ParseLevel() error = nil, want non-nil")
	}
}
