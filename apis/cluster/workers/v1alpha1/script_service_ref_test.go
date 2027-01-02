package v1alpha1

import (
	"context"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/pkg/errors"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// scriptReader is a client.Reader serving a fixed set of Scripts. It stands in
// for controller-runtime's fake client, which in v0.25.3 does not compile
// against k8s.io 0.38.
type scriptReader struct {
	scheme  *runtime.Scheme
	scripts map[client.ObjectKey]*Script
}

func (r scriptReader) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	if _, _, err := r.scheme.ObjectKinds(obj); err != nil {
		return err
	}
	out, ok := obj.(*Script)
	if !ok {
		return errors.Errorf("unexpected Get of %T", obj)
	}
	script, ok := r.scripts[key]
	if !ok {
		return kerrors.NewNotFound(schema.GroupResource{Resource: "scripts"}, key.String())
	}
	// Hand out a copy, as a real client does.
	script.DeepCopyObject().(*Script).DeepCopyInto(out)
	return nil
}

func (r scriptReader) List(_ context.Context, list client.ObjectList, _ ...client.ListOption) error {
	return errors.Errorf("unexpected List of %T", list)
}

func TestScriptServiceReference(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	target := &Script{ObjectMeta: metav1.ObjectMeta{Name: "gateway"}}
	meta.SetExternalName(target, "cloudflare-gateway-worker")
	reader := scriptReader{scheme: scheme, scripts: map[client.ObjectKey]*Script{
		{Name: "gateway"}: target,
	}}

	caller := &Script{
		ObjectMeta: metav1.ObjectMeta{Name: "caller"},
		Spec: ScriptSpec{ForProvider: ScriptParameters{Bindings: []BindingsParameters{
			{Name: reference.ToPtrValue("TARGET"), Type: reference.ToPtrValue("service"), ServiceRef: &xpv2.Reference{Name: "gateway"}},
			{Name: reference.ToPtrValue("EXTERNAL"), Type: reference.ToPtrValue("service"), Service: reference.ToPtrValue("external-worker")},
			{Name: reference.ToPtrValue("PRIVATE"), Type: reference.ToPtrValue("vpc_service"), ServiceID: reference.ToPtrValue("private-directory-service")},
		}}},
	}
	if err := caller.ResolveReferences(t.Context(), reader); err != nil {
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
