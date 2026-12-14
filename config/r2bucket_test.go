package config

import (
	"testing"

	"github.com/crossplane/upjet/v2/pkg/resource"

	clusterr2 "github.com/wildbitca/provider-upjet-cloudflare/apis/cluster/r2/v1alpha1"
	r2 "github.com/wildbitca/provider-upjet-cloudflare/apis/namespaced/r2/v1alpha1"
)

// Removing forceDestroy from the spec must revoke it: the value in
// Terraform state is never copied back into the spec.
func TestR2BucketForceDestroyIsNotLateInitialized(t *testing.T) {
	observed := []byte(`{"account_id":"a","name":"b","force_destroy":true,"location":"enam"}`)
	for name, tr := range map[string]resource.Terraformed{
		"namespaced": &r2.Bucket{},
		"cluster":    &clusterr2.Bucket{},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tr.LateInitialize(observed); err != nil {
				t.Fatal(err)
			}
			params, err := tr.GetParameters()
			if err != nil {
				t.Fatal(err)
			}
			if params["location"] != "enam" {
				t.Fatalf("other fields were not late-initialized: %v", params)
			}
			if v, ok := params["force_destroy"]; ok {
				t.Fatalf("force_destroy late-initialized into the spec: %v", v)
			}
		})
	}
}
