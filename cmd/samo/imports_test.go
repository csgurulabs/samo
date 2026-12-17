package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/csgurulabs/samo/internal/config"
	"github.com/csgurulabs/samo/internal/middleware"
)

// Every package under internal/middleware (except the shared mwctx) must be
// blank-imported in imports.go and register itself under its directory name.
// This is the ADR-0001 guard against a forgotten import.
func TestAllMiddlewaresImported(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "..", "internal", "middleware"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	found := 0
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "mwctx" {
			continue
		}
		found++
		if !middleware.Has(e.Name()) {
			t.Errorf("middleware package %q is not registered: add a blank import to cmd/samo/imports.go", e.Name())
		}
	}
	if found == 0 {
		t.Fatal("no middleware packages found")
	}
}

func TestDefaultChainBuilds(t *testing.T) {
	cfgs := middlewareConfigs(config.DefaultMiddlewares())
	if _, err := middleware.BuildChain(cfgs, http.NotFoundHandler()); err != nil {
		t.Fatalf("default chain does not build: %v", err)
	}
	if got := middlewareNames(config.DefaultMiddlewares()); len(got) != 3 || got[0] != "logging" {
		t.Fatalf("middlewareNames() = %v", got)
	}
}
