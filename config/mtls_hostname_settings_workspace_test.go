package config

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	"k8s.io/apimachinery/pkg/types"

	zero "github.com/wildbitca/provider-upjet-cloudflare/apis/namespaced/zero/v1alpha1"
)

func TestMTLSHostnameSettingsWorkspace(t *testing.T) {
	cfg := GetProviderNamespaced().Resources["cloudflare_zero_trust_access_mtls_hostname_settings"]
	setup := terraform.Setup{
		Version:     "1.13.9",
		Requirement: terraform.ProviderRequirement{Source: "cloudflare/cloudflare", Version: "5.29.0"},
	}
	const accountID = "023e105f4ecef8ad9ca31a8372d0c353"

	cases := map[string]struct {
		accountID    *string
		zoneID       *string
		externalName string
		wantArgs     map[string]any
	}{
		"account scope": {
			accountID:    ptr(accountID),
			externalName: "accounts/" + accountID,
			wantArgs:     map[string]any{"account_id": accountID},
		},
		"zone scope": {
			zoneID:       ptr(testZoneID),
			externalName: "zones/" + testZoneID,
			wantArgs:     map[string]any{"zone_id": testZoneID},
		},
		"scope from external name only": {
			externalName: "zones/" + testZoneID,
			wantArgs:     map[string]any{"zone_id": testZoneID},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			mr := &zero.TrustAccessMtlsHostnameSettings{}
			mr.SetName("mtls")
			mr.SetUID(types.UID("mtls-" + name))
			mr.SetNamespace("default")
			mr.Spec.ForProvider.AccountID = tc.accountID
			mr.Spec.ForProvider.ZoneID = tc.zoneID
			mr.Spec.ForProvider.Settings = []zero.SettingsParameters{{
				Hostname:                    ptr("app.example.com"),
				ChinaNetwork:                ptr(false),
				ClientCertificateForwarding: ptr(true),
			}}

			if tc.accountID != nil || tc.zoneID != nil {
				dir := t.TempDir()
				t.Setenv("TMPDIR", dir)
				store := terraform.NewWorkspaceStore(logging.NewNopLogger(), terraform.WithDisableInit(true))
				ws, err := store.Workspace(ctx, nil, mr, setup, cfg)
				if err != nil {
					t.Fatalf("Workspace(new MR with no external name): %v", err)
				}
				if res, err := ws.Import(ctx, mr); err != nil || res.Exists {
					t.Fatalf("Import(new MR) = %+v, %v; want not found without invoking Terraform", res, err)
				}
			}

			// A successful create followed by pod replacement: the object
			// keeps its external name, but the workspace is gone.
			meta.SetExternalName(mr, tc.externalName)
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			store := terraform.NewWorkspaceStore(logging.NewNopLogger(), terraform.WithDisableInit(true))
			if _, err := store.Workspace(ctx, nil, mr, setup, cfg); err != nil {
				t.Fatalf("Workspace(existing MR after restart): %v", err)
			}
			wsDir := filepath.Join(dir, string(mr.GetUID()))

			var main struct {
				Resource map[string]map[string]map[string]any `json:"resource"`
			}
			readRouteWorkspaceJSON(t, filepath.Join(wsDir, "main.tf.json"), &main)
			args := main.Resource[mr.GetTerraformResourceType()][mr.GetName()]
			for k, v := range tc.wantArgs {
				if args[k] != v {
					t.Fatalf("Terraform argument %s = %v, want %v: %v", k, args[k], v, args)
				}
			}

			var state struct {
				Resources []struct {
					Instances []struct {
						Attributes map[string]any `json:"attributes"`
					} `json:"instances"`
				} `json:"resources"`
			}
			readRouteWorkspaceJSON(t, filepath.Join(wsDir, "terraform.tfstate"), &state)
			if len(state.Resources) != 1 || len(state.Resources[0].Instances) != 1 {
				t.Fatalf("expected one instance in the state used by refresh: %+v", state)
			}
			attrs := state.Resources[0].Instances[0].Attributes
			if _, ok := attrs["id"]; ok {
				t.Fatalf("state used by refresh has an id attribute the schema lacks: %v", attrs)
			}
			for k, v := range tc.wantArgs {
				if attrs[k] != v {
					t.Fatalf("state attribute %s = %v, want %v: %v", k, attrs[k], v, attrs)
				}
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
