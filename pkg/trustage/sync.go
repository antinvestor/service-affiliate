// Copyright 2023-2026 Ant Investor Ltd. Apache License 2.0.
//
// Package trustage registers this service's schedules with the platform
// scheduler. Periodic work never runs on a timer inside the process.
package trustage

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing/fstest"

	"github.com/antinvestor/common/v3"
	"github.com/antinvestor/common/v3/connection"
	"github.com/antinvestor/common/v3/servicecatalog"
	"github.com/antinvestor/service-trustage/client/workflows"
	"github.com/antinvestor/service-trustage/gen/go/workflow/v1/workflowv1connect"
)

//go:embed workflows/*.json
var workflowsFS embed.FS

// StepName is the setup step that registers schedules.
const StepName = "workflows"

const endpointPlaceholder = "${SERVICE_ENDPOINT}"

// SyncWorkflows registers every embedded workflow. A deployment without
// Trustage skips the step unless required is set, so local setup still migrates.
func SyncWorkflows(ctx context.Context, cfg any, service string, required bool) error {
	url := strings.TrimSpace(os.Getenv("TRUSTAGE_URL"))
	if url == "" {
		url = strings.TrimSpace(os.Getenv("TRUSTAGE_SERVICE_URI"))
	}
	if url == "" {
		if !required {
			return nil
		}
		url = "http://service-trustage.trustage.svc:80"
	}
	cli, err := connection.NewServiceClient(ctx, cfg, common.ServiceTarget{
		Endpoint:  url,
		ServiceID: servicecatalog.ServiceTrustage,
	}, workflowv1connect.NewWorkflowServiceClient)
	if err != nil {
		return fmt.Errorf("trustage workflow client: %w", err)
	}
	fsys, err := withEndpoint(workflowsFS, selfEndpoint(service))
	if err != nil {
		return err
	}
	if err = workflows.SyncFromFS(ctx, cli, fsys); err != nil {
		return fmt.Errorf("sync trustage workflows: %w", err)
	}
	return nil
}

func selfEndpoint(service string) string {
	if v := strings.TrimSpace(os.Getenv("TRUSTAGE_CALLBACK_ENDPOINT")); v != "" {
		return strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("OAUTH2_RESOURCE_AUDIENCE")); strings.HasPrefix(v, "http") {
		return strings.TrimRight(v, "/")
	}
	ns := "affiliate"
	if raw, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace"); err == nil && strings.TrimSpace(string(raw)) != "" {
		ns = strings.TrimSpace(string(raw))
	}
	return "http://" + service + "." + ns + ".svc:80"
}

// withEndpoint replaces the endpoint placeholder in every embedded workflow.
// The files are placed at the root of the returned filesystem: SyncFromFS
// reads "." and only handles .json files directly under it, not a directory.
func withEndpoint(src fs.FS, endpoint string) (fs.FS, error) {
	out := fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return walkErr
		}
		raw, readErr := fs.ReadFile(src, path)
		if readErr != nil {
			return readErr
		}
		out[d.Name()] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(string(raw), endpointPlaceholder, endpoint))}
		return nil
	})
	return out, err
}
