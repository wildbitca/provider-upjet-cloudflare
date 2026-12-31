package config

import (
	"context"
	"testing"

	"github.com/crossplane/upjet/v2/pkg/config"
	"github.com/crossplane/upjet/v2/pkg/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestWorkersRouteExternalName(t *testing.T) {
	tests := map[string]struct {
		idFn         config.GetIDFn
		externalName string
		parameters   map[string]interface{}
		want         string
		wantErr      bool
	}{
		"new Route has no state ID": {
			idFn: workersRouteExternalName.GetIDFn,
		},
		"existing Route has a bare state ID": {
			idFn:         workersRouteExternalName.GetIDFn,
			externalName: testRouteID,
			parameters:   map[string]interface{}{"zone_id": testZoneID},
			want:         testRouteID,
		},
		"builds Terraform import ID": {
			idFn:         workersRouteExternalName.GetImportIDFn,
			externalName: testRouteID,
			parameters:   map[string]interface{}{"zone_id": testZoneID},
			want:         testZoneID + "/" + testRouteID,
		},
		"requires zone ID": {
			idFn:         workersRouteExternalName.GetImportIDFn,
			externalName: testRouteID,
			wantErr:      true,
		},
		"no route ID means skip import": {
			idFn:       workersRouteExternalName.GetImportIDFn,
			parameters: map[string]interface{}{"zone_id": testZoneID},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tc.idFn(context.Background(), tc.externalName, tc.parameters, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ID function error = %v, wantErr %t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("ID function = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMonetizationRulesExternalName(t *testing.T) {
	cfg, ok := ExternalNameConfigs["cloudflare_monetization_rules"]
	if !ok {
		t.Fatal("cloudflare_monetization_rules is not configured")
	}
	got, err := cfg.GetExternalNameFn(map[string]interface{}{"zone_id": "d9b8169cf1a3c5cc37fe5040cc7b0db7"})
	if err != nil {
		t.Fatalf("GetExternalNameFn() error = %v", err)
	}
	if want := "d9b8169cf1a3c5cc37fe5040cc7b0db7"; got != want {
		t.Fatalf("GetExternalNameFn() = %q, want %q", got, want)
	}
}

func TestR2DomainExternalNames(t *testing.T) {
	// Terraform state for these resources carries no `id`.
	tests := map[string]struct {
		resource string
		tfstate  map[string]interface{}
		want     string
		wantErr  bool
	}{
		"custom domain uses domain": {
			resource: "cloudflare_r2_custom_domain",
			tfstate: map[string]interface{}{
				"account_id":  "023e105f4ecef8ad9ca31a8372d0c353",
				"bucket_name": "example-bucket",
				"domain":      "prefix.example-domain.com",
			},
			want: "prefix.example-domain.com",
		},
		"custom domain requires domain": {
			resource: "cloudflare_r2_custom_domain",
			tfstate:  map[string]interface{}{"bucket_name": "example-bucket"},
			wantErr:  true,
		},
		"managed domain uses bucket name": {
			resource: "cloudflare_r2_managed_domain",
			tfstate: map[string]interface{}{
				"account_id":  "023e105f4ecef8ad9ca31a8372d0c353",
				"bucket_name": "example-bucket",
				"domain":      "pub-0123456789abcdef.r2.dev",
			},
			want: "example-bucket",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cfg, ok := ExternalNameConfigs[tc.resource]
			if !ok {
				t.Fatalf("%s is not configured", tc.resource)
			}
			got, err := cfg.GetExternalNameFn(tc.tfstate)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetExternalNameFn() error = %v, wantErr %t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("GetExternalNameFn() = %q, want %q", got, tc.want)
			}

			params := map[string]interface{}{"domain": "prefix.example-domain.com", "bucket_name": "example-bucket"}
			cfg.SetIdentifierArgumentFn(params, "")
			if params["domain"] != "prefix.example-domain.com" || params["bucket_name"] != "example-bucket" {
				t.Fatalf("SetIdentifierArgumentFn() overwrote spec arguments: %v", params)
			}
		})
	}
}

func TestR2DomainsAreIDLessAndYieldExternalName(t *testing.T) {
	p := GetProvider()
	for res, attr := range map[string]string{
		"cloudflare_r2_custom_domain":  "domain",
		"cloudflare_r2_managed_domain": "bucket_name",
	} {
		cfg := p.Resources[res]
		if cfg == nil {
			t.Fatalf("%s not in provider", res)
		}
		if _, ok := cfg.TerraformResource.Schema["id"]; ok {
			t.Fatalf("%s now has an id attribute; drop the custom external name", res)
		}
		state := map[string]any{"account_id": "a", "bucket_name": "bkt", "domain": "cdn.example.com", attr: "want-" + attr}
		cd := &metav1.ObjectMeta{}
		if _, err := resource.SetCriticalAnnotations(cd, cfg, state, ""); err != nil {
			t.Fatalf("%s: SetCriticalAnnotations() = %v", res, err)
		}
		if got := cd.GetAnnotations()["crossplane.io/external-name"]; got != "want-"+attr {
			t.Fatalf("%s: external-name = %q", res, got)
		}
	}
}

func TestRemovedResourcesAreNotConfigured(t *testing.T) {
	// cloudflare_registrar_domain was removed in Terraform provider v5.28.0.
	if _, ok := ExternalNameConfigs["cloudflare_registrar_domain"]; ok {
		t.Fatal("cloudflare_registrar_domain must not be configured")
	}
}

func TestSecretsStoreExternalNames(t *testing.T) {
	cases := map[string]struct {
		resource     string
		externalName string
		parameters   map[string]interface{}
		wantTFID     string
		wantImportID string
		wantTFIDErr  bool
		wantImpErr   bool
	}{
		"store bare id": {
			resource:     "cloudflare_secrets_store",
			externalName: "store-1",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFID:     "store-1",
			wantImportID: "acc-1/store-1",
		},
		"store legacy composite": {
			resource:     "cloudflare_secrets_store",
			externalName: "acc-1/store-1",
			parameters:   map[string]interface{}{},
			wantTFID:     "store-1",
			wantImportID: "acc-1/store-1",
		},
		"store empty": {
			resource:     "cloudflare_secrets_store",
			externalName: "",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFID:     "",
			wantImportID: "",
		},
		"store missing account_id": {
			resource:     "cloudflare_secrets_store",
			externalName: "store-1",
			parameters:   map[string]interface{}{},
			wantTFID:     "store-1",
			wantImpErr:   true,
		},
		"store malformed slash count": {
			resource:     "cloudflare_secrets_store",
			externalName: "acc-1/store-1/extra",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
		"store leading slash": {
			resource:     "cloudflare_secrets_store",
			externalName: "/store-1",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
		"store trailing slash": {
			resource:     "cloudflare_secrets_store",
			externalName: "acc-1/store-1/",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
		"store empty second segment": {
			resource:     "cloudflare_secrets_store",
			externalName: "acc-1/",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
		"store non-string account_id": {
			resource:     "cloudflare_secrets_store",
			externalName: "store-1",
			parameters:   map[string]interface{}{"account_id": 123},
			wantTFID:     "store-1",
			wantImpErr:   true,
		},
		"secret bare id": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "sec-1",
			parameters:   map[string]interface{}{"account_id": "acc-1", "store_id": "store-1"},
			wantTFID:     "sec-1",
			wantImportID: "acc-1/store-1/sec-1",
		},
		"secret legacy three-part": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "acc-1/store-1/sec-1",
			parameters:   map[string]interface{}{},
			wantTFID:     "sec-1",
			wantImportID: "acc-1/store-1/sec-1",
		},
		"secret empty": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "",
			parameters:   map[string]interface{}{"account_id": "acc-1", "store_id": "store-1"},
			wantTFID:     "",
			wantImportID: "",
		},
		"secret missing account_id": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "sec-1",
			parameters:   map[string]interface{}{"store_id": "store-1"},
			wantTFID:     "sec-1",
			wantImpErr:   true,
		},
		"secret missing store_id": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "sec-1",
			parameters:   map[string]interface{}{"account_id": "acc-1"},
			wantTFID:     "sec-1",
			wantImpErr:   true,
		},
		"secret non-string store_id": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "sec-1",
			parameters:   map[string]interface{}{"account_id": "acc-1", "store_id": 456},
			wantTFID:     "sec-1",
			wantImpErr:   true,
		},
		"secret malformed two-part": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "acc-1/sec-1",
			parameters:   map[string]interface{}{"account_id": "acc-1", "store_id": "store-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
		"secret empty middle segment": {
			resource:     "cloudflare_secrets_store_secret",
			externalName: "acc-1//sec-1",
			parameters:   map[string]interface{}{"account_id": "acc-1", "store_id": "store-1"},
			wantTFIDErr:  true,
			wantImpErr:   true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, ok := ExternalNameConfigs[tc.resource]
			if !ok {
				t.Fatalf("%s not configured", tc.resource)
			}
			gotID, err := cfg.GetIDFn(context.Background(), tc.externalName, tc.parameters, nil)
			if (err != nil) != tc.wantTFIDErr {
				t.Fatalf("GetIDFn() error = %v, wantErr %t", err, tc.wantTFIDErr)
			}
			if !tc.wantTFIDErr && gotID != tc.wantTFID {
				t.Fatalf("GetIDFn() = %q, want %q", gotID, tc.wantTFID)
			}

			gotImp, err := cfg.GetImportIDFn(context.Background(), tc.externalName, tc.parameters, nil)
			if (err != nil) != tc.wantImpErr {
				t.Fatalf("GetImportIDFn() error = %v, wantErr %t", err, tc.wantImpErr)
			}
			if !tc.wantImpErr && gotImp != tc.wantImportID {
				t.Fatalf("GetImportIDFn() = %q, want %q", gotImp, tc.wantImportID)
			}

			gotExt, err := cfg.GetExternalNameFn(map[string]interface{}{"id": "leaf-id"})
			if err != nil || gotExt != "leaf-id" {
				t.Fatalf("GetExternalNameFn() = (%q, %v), want (\"leaf-id\", nil)", gotExt, err)
			}
		})
	}
}

// A new provider pod rebuilds the Terraform state ID from the external name, so
// "<zone_id>/<dns_record_id>" must yield the bare record ID in both scopes.
func TestDNSRecordExternalName(t *testing.T) {
	cases := map[string]struct {
		externalName string
		wantTFID     string
		wantImportID string
		wantErr      bool
	}{
		"bare record id":     {externalName: "rec-1", wantTFID: "rec-1", wantImportID: "zone-1/rec-1"},
		"zone and record id": {externalName: "zone-1/rec-1", wantTFID: "rec-1", wantImportID: "zone-1/rec-1"},
		"empty":              {},
		"too many segments":  {externalName: "zone-1/zone-1/rec-1", wantErr: true},
		"empty zone":         {externalName: "/rec-1", wantErr: true},
		"empty record":       {externalName: "zone-1/", wantErr: true},
	}
	providers := map[string]*config.Provider{"cluster": GetProvider(), "namespaced": GetProviderNamespaced()}
	params := map[string]interface{}{"zone_id": "zone-1"}

	for scope, p := range providers {
		cfg := p.Resources["cloudflare_dns_record"].ExternalName
		for name, tc := range cases {
			t.Run(scope+"/"+name, func(t *testing.T) {
				gotID, err := cfg.GetIDFn(context.Background(), tc.externalName, params, nil)
				if (err != nil) != tc.wantErr || gotID != tc.wantTFID {
					t.Fatalf("GetIDFn() = (%q, %v), want (%q, error %t)", gotID, err, tc.wantTFID, tc.wantErr)
				}
				gotImp, err := cfg.GetImportIDFn(context.Background(), tc.externalName, params, nil)
				if (err != nil) != tc.wantErr || gotImp != tc.wantImportID {
					t.Fatalf("GetImportIDFn() = (%q, %v), want (%q, error %t)", gotImp, err, tc.wantImportID, tc.wantErr)
				}
			})
		}
	}
}

func TestMTLSHostnameSettingsExternalName(t *testing.T) {
	cfg := ExternalNameConfigs["cloudflare_zero_trust_access_mtls_hostname_settings"]
	const accountID, zoneID = "023e105f4ecef8ad9ca31a8372d0c353", testZoneID

	t.Run("GetExternalNameFn", func(t *testing.T) {
		for name, tc := range map[string]struct {
			tfstate map[string]interface{}
			want    string
			wantErr bool
		}{
			"account scope": {tfstate: map[string]interface{}{"account_id": accountID, "zone_id": nil}, want: "accounts/" + accountID},
			"zone scope":    {tfstate: map[string]interface{}{"account_id": nil, "zone_id": zoneID}, want: "zones/" + zoneID},
			"no scope":      {tfstate: map[string]interface{}{"hostname": "app.example.com"}, wantErr: true},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := cfg.GetExternalNameFn(tc.tfstate)
				if (err != nil) != tc.wantErr {
					t.Fatalf("GetExternalNameFn() error = %v, wantErr %t", err, tc.wantErr)
				}
				if got != tc.want {
					t.Fatalf("GetExternalNameFn() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("SetIdentifierArgumentFn", func(t *testing.T) {
		for name, tc := range map[string]struct {
			externalName string
			want         map[string]interface{}
		}{
			"account scope": {externalName: "accounts/" + accountID, want: map[string]interface{}{"account_id": accountID}},
			"zone scope":    {externalName: "zones/" + zoneID, want: map[string]interface{}{"zone_id": zoneID}},
			"empty":         {want: map[string]interface{}{}},
			"bare ID":       {externalName: accountID, want: map[string]interface{}{}},
			"unknown scope": {externalName: "users/" + accountID, want: map[string]interface{}{}},
			"extra segment": {externalName: "zones/" + zoneID + "/x", want: map[string]interface{}{}},
		} {
			t.Run(name, func(t *testing.T) {
				got := map[string]interface{}{}
				cfg.SetIdentifierArgumentFn(got, tc.externalName)
				if len(got) != len(tc.want) {
					t.Fatalf("SetIdentifierArgumentFn() = %v, want %v", got, tc.want)
				}
				for k, v := range tc.want {
					if got[k] != v {
						t.Fatalf("SetIdentifierArgumentFn() = %v, want %v", got, tc.want)
					}
				}
			})
		}
	})

	t.Run("GetImportIDFn", func(t *testing.T) {
		for name, tc := range map[string]struct {
			externalName string
			parameters   map[string]interface{}
			want         string
			wantErr      bool
		}{
			"no external name skips import":  {parameters: map[string]interface{}{"account_id": accountID}},
			"account scope":                  {externalName: "accounts/" + accountID, want: "accounts/" + accountID},
			"zone scope":                     {externalName: "zones/" + zoneID, want: "zones/" + zoneID},
			"bare ID uses scope argument":    {externalName: zoneID, parameters: map[string]interface{}{"zone_id": zoneID}, want: "zones/" + zoneID},
			"bare ID without scope argument": {externalName: zoneID, wantErr: true},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := cfg.GetImportIDFn(context.Background(), tc.externalName, tc.parameters, nil)
				if (err != nil) != tc.wantErr {
					t.Fatalf("GetImportIDFn() error = %v, wantErr %t", err, tc.wantErr)
				}
				if got != tc.want {
					t.Fatalf("GetImportIDFn() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("GetIDFn", func(t *testing.T) {
		for _, externalName := range []string{"", "accounts/" + accountID} {
			got, err := cfg.GetIDFn(context.Background(), externalName, nil, nil)
			if err != nil || got != externalName {
				t.Fatalf("GetIDFn(%q) = (%q, %v), want the external name", externalName, got, err)
			}
		}
	})
}

// Resources with no `id` attribute whose external name cannot yet be derived
// from state. Each fails every observe with "cannot find id in tfstate".
var idLessWithoutExternalName = map[string]bool{
	"cloudflare_api_shield_discovery_operation":       true,
	"cloudflare_api_shield_schema":                    true,
	"cloudflare_calls_sfu_app":                        true,
	"cloudflare_calls_turn_app":                       true,
	"cloudflare_logpush_ownership_challenge":          true,
	"cloudflare_oauth_client":                         true,
	"cloudflare_organization_profile":                 true,
	"cloudflare_queue_consumer":                       true,
	"cloudflare_rate_limit":                           true,
	"cloudflare_schema_validation_operation_settings": true,
	"cloudflare_snippets":                             true,
	"cloudflare_stream":                               true,
	"cloudflare_stream_audio_track":                   true,
	"cloudflare_stream_caption_language":              true,
	"cloudflare_stream_download":                      true,
	"cloudflare_stream_live_input":                    true,
	"cloudflare_stream_watermark":                     true,
	"cloudflare_stream_webhook":                       true,
}

func TestIDLessResourcesYieldExternalName(t *testing.T) {
	for _, p := range []*config.Provider{GetProvider(), GetProviderNamespaced()} {
		for name, cfg := range p.Resources {
			if _, ok := cfg.TerraformResource.Schema["id"]; ok {
				continue
			}
			state := map[string]any{}
			for attr := range cfg.TerraformResource.Schema {
				state[attr] = "v-" + attr
			}
			_, err := resource.SetCriticalAnnotations(&metav1.ObjectMeta{}, cfg, state, "")
			switch {
			case idLessWithoutExternalName[name] && err == nil:
				t.Errorf("%s now yields an external name; remove it from idLessWithoutExternalName", name)
			case !idLessWithoutExternalName[name] && err != nil:
				t.Errorf("%s has no id attribute and SetCriticalAnnotations() = %v", name, err)
			}
		}
	}
}

func TestStreamKeyImportUsesAccountScope(t *testing.T) {
	cfg := ExternalNameConfigs["cloudflare_stream_key"]
	params := map[string]any{"account_id": "account"}
	importID, err := cfg.GetImportIDFn(t.Context(), "key", params, nil)
	if err != nil || importID != "account/key" {
		t.Fatalf("import ID = %q, error = %v, want account/key", importID, err)
	}
	stateID, err := cfg.GetIDFn(t.Context(), "key", params, nil)
	if err != nil || stateID != "key" {
		t.Fatalf("state ID = %q, error = %v, want key", stateID, err)
	}
}
