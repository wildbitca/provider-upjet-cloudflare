package config

import (
	"reflect"
	"testing"

	"github.com/crossplane/upjet/v2/pkg/resource"

	clusterzero "github.com/wildbitca/provider-upjet-cloudflare/apis/cluster/zero/v1alpha1"
	zero "github.com/wildbitca/provider-upjet-cloudflare/apis/namespaced/zero/v1alpha1"
)

// settings.regions is a map of objects, optional and not computed: a spec
// without it would plan the removal of the live regions. Late initialization
// copies the observed map whole (false values included) when the spec has
// none, also when the spec already sets other settings, and keeps a declared
// map as it is.
func TestGatewaySettingsRegionsAreLateInitialized(t *testing.T) {
	observed := []byte(`{"account_id":"a","settings":{"activity_log":{"enabled":true},"regions":{"wnam":{"certificate":{"id":"c"},"tls_decrypt":{"enabled":false}}}}}`)
	want := map[string]any{"wnam": map[string]any{"certificate": map[string]any{"id": "c"}, "tls_decrypt": map[string]any{"enabled": false}}}
	declared := map[string]any{"enam": map[string]any{"tls_decrypt": map[string]any{"enabled": true}}}
	global := map[string]any{"activity_log": map[string]any{"enabled": true}}
	for name, tc := range map[string]struct {
		tr       resource.Terraformed
		settings map[string]any
		want     map[string]any
	}{
		"namespaced, no settings":     {&zero.TrustGatewaySettings{}, nil, want},
		"cluster, no settings":        {&clusterzero.TrustGatewaySettings{}, nil, want},
		"namespaced, global settings": {&zero.TrustGatewaySettings{}, global, want},
		"cluster, global settings":    {&clusterzero.TrustGatewaySettings{}, global, want},
		"namespaced, declared":        {&zero.TrustGatewaySettings{}, map[string]any{"regions": declared}, declared},
		"cluster, declared":           {&clusterzero.TrustGatewaySettings{}, map[string]any{"regions": declared}, declared},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.settings != nil {
				if err := tc.tr.SetParameters(map[string]any{"settings": tc.settings}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tc.tr.LateInitialize(observed); err != nil {
				t.Fatalf("LateInitialize() = %v", err)
			}
			params, err := tc.tr.GetParameters()
			if err != nil {
				t.Fatal(err)
			}
			settings, _ := params["settings"].(map[string]any)
			if !reflect.DeepEqual(settings["regions"], tc.want) {
				t.Fatalf("settings.regions = %v, want %v", settings["regions"], tc.want)
			}
		})
	}
}
