package config

import (
	"encoding/json"
	"reflect"
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

func TestZeroTrustConnections(t *testing.T) {
	for _, scope := range []struct {
		name     string
		provider func() *ujconfig.Provider
	}{
		{name: "cluster", provider: GetProvider},
		{name: "namespaced", provider: GetProviderNamespaced},
	} {
		t.Run(scope.name, func(t *testing.T) {
			resources := scope.provider().Resources
			app := resources["cloudflare_zero_trust_access_application"]
			if got := app.References["policies.include.service_token.token_id"].TerraformName; got != "cloudflare_zero_trust_access_service_token" {
				t.Fatalf("Access policy token reference targets %q", got)
			}

			tunnel := resources["cloudflare_zero_trust_tunnel_cloudflared"].Sensitive.AdditionalConnectionDetailsFn
			if tunnel == nil {
				t.Fatal("tunnel connection exporter is missing")
			}
			details, err := tunnel(map[string]any{"account_id": "account", "id": "tunnel", "tunnel_secret": "test-secret"})
			if err != nil || string(details["tunnel_id"]) != "tunnel" {
				t.Fatalf("tunnel ID = %q, error = %v", details["tunnel_id"], err)
			}
			var credentials map[string]string
			if err := json.Unmarshal(details["credentials.json"], &credentials); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"AccountTag": "account", "TunnelID": "tunnel", "TunnelSecret": "test-secret"}
			if !reflect.DeepEqual(credentials, want) {
				t.Fatalf("tunnel credential fixture = %v, want %v", credentials, want)
			}
			if partial, err := tunnel(map[string]any{"account_id": "account", "id": "tunnel"}); err != nil || len(partial) != 0 {
				t.Fatalf("incomplete tunnel observation produced %d connection keys, error = %v", len(partial), err)
			}

			token := resources["cloudflare_zero_trust_access_service_token"].Sensitive.AdditionalConnectionDetailsFn
			if token == nil {
				t.Fatal("Access service token connection exporter is missing")
			}
			tokenDetails, err := token(map[string]any{"client_id": "test-client", "client_secret": "test-secret"})
			wantToken := map[string][]byte{"client_id": []byte("test-client"), "client_secret": []byte("test-secret")}
			if err != nil || !reflect.DeepEqual(tokenDetails, wantToken) {
				t.Fatalf("unexpected Access service token fixture, error = %v", err)
			}
		})
	}
}
