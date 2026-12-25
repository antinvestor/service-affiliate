// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
package trustage

import (
	"io/fs"
	"path"
	"strings"
	"testing"
)

func TestWithEndpointPlacesWorkflowsAtRoot(t *testing.T) {
	const endpoint = "http://service-affiliate.prod-payments.svc"
	fsys, err := withEndpoint(workflowsFS, endpoint)
	if err != nil {
		t.Fatalf("withEndpoint: %v", err)
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 10 {
		t.Fatalf("expected the 10 workflow files at the root (SyncFromFS reads '.' and skips directories), got %d", len(entries))
	}
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != ".json" {
			t.Fatalf("unexpected root entry %q", entry.Name())
		}
		raw, readErr := fs.ReadFile(fsys, entry.Name())
		if readErr != nil {
			t.Fatalf("read %s: %v", entry.Name(), readErr)
		}
		body := string(raw)
		if strings.Contains(body, endpointPlaceholder) {
			t.Fatalf("%s still contains %s", entry.Name(), endpointPlaceholder)
		}
		if !strings.Contains(body, endpoint) {
			t.Fatalf("%s does not reference the endpoint %s", entry.Name(), endpoint)
		}
	}
}
