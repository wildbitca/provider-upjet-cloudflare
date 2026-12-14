package config

import (
	"reflect"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"

	clusterscript "github.com/wildbitca/provider-upjet-cloudflare/apis/cluster/workers/v1alpha1"
	script "github.com/wildbitca/provider-upjet-cloudflare/apis/namespaced/workers/v1alpha1"
)

// The Script's main.tf.json carries placement as declared, sends an empty
// object to turn off a placement the spec no longer declares, and never
// late-initializes placement back into the spec.
func TestScriptPlacementCanBeTurnedOff(t *testing.T) {
	smart := "smart"
	observedSmart := []byte(`{"placement":{"mode":"smart","status":"SUCCESS"}}`)
	type scriptCase struct {
		name       string
		tr         resource.Terraformed
		namespaced bool
		want       any // nil: no placement key
	}
	targeted, region := "targeted", "aws:us-east-1"
	wantTarget := map[string]any{"mode": targeted, "target": []any{map[string]any{"region": region}}}
	cases := []scriptCase{
		{"namespaced declared", &script.Script{Spec: script.ScriptSpec{ForProvider: script.ScriptParameters{Placement: &script.PlacementParameters{Mode: &smart}}}}, true, map[string]any{"mode": "smart"}},
		{"namespaced removed while observed", &script.Script{Status: script.ScriptStatus{AtProvider: script.ScriptObservation{Placement: &script.PlacementObservation{Mode: &smart}}}}, true, map[string]any{}},
		{"namespaced removed and off", &script.Script{}, true, nil},
		{"namespaced empty and off", &script.Script{Spec: script.ScriptSpec{ForProvider: script.ScriptParameters{Placement: &script.PlacementParameters{}}}}, true, nil},
		{"cluster declared", &clusterscript.Script{Spec: clusterscript.ScriptSpec{ForProvider: clusterscript.ScriptParameters{Placement: &clusterscript.PlacementParameters{Mode: &smart}}}}, false, map[string]any{"mode": "smart"}},
		{"cluster removed while observed", &clusterscript.Script{Status: clusterscript.ScriptStatus{AtProvider: clusterscript.ScriptObservation{Placement: &clusterscript.PlacementObservation{Mode: &smart}}}}, false, map[string]any{}},
		{"cluster removed and off", &clusterscript.Script{}, false, nil},
		{"namespaced targeted", &script.Script{Spec: script.ScriptSpec{ForProvider: script.ScriptParameters{Placement: &script.PlacementParameters{Mode: &targeted, Target: []script.TargetParameters{{Region: &region}}}}}}, true, wantTarget},
		{"cluster targeted", &clusterscript.Script{Spec: clusterscript.ScriptSpec{ForProvider: clusterscript.ScriptParameters{Placement: &clusterscript.PlacementParameters{Mode: &targeted, Target: []clusterscript.TargetParameters{{Region: &region}}}}}}, false, wantTarget},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.tr.SetName("worker")
			provider := GetProvider()
			if tc.namespaced {
				provider = GetProviderNamespaced()
			}
			cfg := provider.Resources[tc.tr.GetTerraformResourceType()]
			producer, err := terraform.NewFileProducer(t.Context(), noopSecrets{}, t.TempDir(), tc.tr, terraform.Setup{}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			p := producer.BuildMainTF()["resource"].(map[string]any)[tc.tr.GetTerraformResourceType()].(map[string]any)[tc.tr.GetName()].(map[string]any)
			got, ok := p["placement"]
			if tc.want == nil {
				if ok {
					t.Fatalf("placement = %v, want it left out", got)
				}
			} else if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("placement = %v, want %v", got, tc.want)
			}

			if _, err := tc.tr.LateInitialize(observedSmart); err != nil {
				t.Fatal(err)
			}
			params, err := tc.tr.GetParameters()
			if err != nil {
				t.Fatal(err)
			}
			declared, _ := tc.want.(map[string]any)
			if placement, _ := params["placement"].(map[string]any); declared["mode"] == nil && placement["mode"] != nil {
				t.Fatalf("late initialization copied placement back into the spec: %v", placement)
			}
		})
	}
}

// With the management-policies flag on its workspace, Upjet merges an
// initProvider placement into the empty placement and ignores later changes to
// its keys, so the init value is not turned off. Without it, as in this
// provider's controllers, initProvider is not used and the observed placement
// is turned off like any undeclared one.
func TestScriptInitPlacementIsLeftToInit(t *testing.T) {
	smart := "smart"
	tr := &script.Script{
		Spec:   script.ScriptSpec{InitProvider: script.ScriptInitParameters{Placement: &script.PlacementInitParameters{Mode: &smart}}},
		Status: script.ScriptStatus{AtProvider: script.ScriptObservation{Placement: &script.PlacementObservation{Mode: &smart}}},
	}
	tr.SetName("worker")
	cfg := GetProviderNamespaced().Resources[tr.GetTerraformResourceType()]
	for _, tc := range []struct {
		name        string
		policies    bool
		want        map[string]any
		wantIgnored []string
	}{
		{"management policies enabled", true, map[string]any{"mode": "smart"}, []string{`placement["mode"]`}},
		{"management policies disabled", false, map[string]any{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flags := &feature.Flags{}
			if tc.policies {
				flags.Enable(feature.EnableBetaManagementPolicies)
			}
			producer, err := terraform.NewFileProducer(t.Context(), noopSecrets{}, t.TempDir(), tr, terraform.Setup{}, cfg, terraform.WithFileProducerFeatures(flags))
			if err != nil {
				t.Fatal(err)
			}
			p := producer.BuildMainTF()["resource"].(map[string]any)[tr.GetTerraformResourceType()].(map[string]any)[tr.GetName()].(map[string]any)
			if !reflect.DeepEqual(p["placement"], tc.want) {
				t.Fatalf("placement = %v, want %v", p["placement"], tc.want)
			}
			ignored, _ := p["lifecycle"].(map[string]any)["ignore_changes"].([]string)
			if !reflect.DeepEqual(ignored, tc.wantIgnored) {
				t.Fatalf("ignore_changes = %v, want %v", ignored, tc.wantIgnored)
			}
		})
	}
}
