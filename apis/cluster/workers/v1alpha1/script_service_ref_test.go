package v1alpha1

import (
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestScriptServiceReference(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	target := &Script{ObjectMeta: metav1.ObjectMeta{Name: "gateway"}}
	meta.SetExternalName(target, "cloudflare-gateway-worker")
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(target).Build()

	caller := &Script{
		ObjectMeta: metav1.ObjectMeta{Name: "caller"},
		Spec: ScriptSpec{ForProvider: ScriptParameters{Bindings: []BindingsParameters{
			{Name: reference.ToPtrValue("TARGET"), Type: reference.ToPtrValue("service"), ServiceRef: &xpv2.Reference{Name: "gateway"}},
			{Name: reference.ToPtrValue("EXTERNAL"), Type: reference.ToPtrValue("service"), Service: reference.ToPtrValue("external-worker")},
			{Name: reference.ToPtrValue("PRIVATE"), Type: reference.ToPtrValue("vpc_service"), ServiceID: reference.ToPtrValue("private-directory-service")},
		}}},
	}
	if err := caller.ResolveReferences(t.Context(), client); err != nil {
		t.Fatal(err)
	}

	params, err := caller.GetParameters()
	if err != nil {
		t.Fatal(err)
	}
	bindings := params["bindings"].([]any)
	for i, want := range []struct{ key, value string }{
		{key: "service", value: "cloudflare-gateway-worker"},
		{key: "service", value: "external-worker"},
		{key: "service_id", value: "private-directory-service"},
	} {
		binding := bindings[i].(map[string]any)
		if got := binding[want.key]; got != want.value {
			t.Errorf("binding %d %s = %v, want %q", i, want.key, got, want.value)
		}
		if _, ok := binding["serviceRef"]; ok {
			t.Errorf("binding %d includes a Kubernetes reference in the Terraform parameters", i)
		}
	}
}
