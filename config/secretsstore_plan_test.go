package config

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	ssv1alpha1 "github.com/wildbitca/provider-upjet-cloudflare/apis/cluster/secretsstore/v1alpha1"
)

const (
	planAccID      = "00000000000000000000000000000001"
	planStoreID    = "00000000000000000000000000000002"
	planSecretID   = "00000000000000000000000000000003"
	planStoreName  = "default_store"
	planSecretName = "SZ_DEV_TEST"
)

var (
	// fullPolicies makes upjet observe with Refresh followed by Plan.
	fullPolicies = []xpv2.ManagementAction{xpv2.ManagementActionObserve, xpv2.ManagementActionCreate, xpv2.ManagementActionUpdate, xpv2.ManagementActionLateInitialize}
	// observePolicies makes upjet observe with Import and never Plan.
	observePolicies = []xpv2.ManagementAction{xpv2.ManagementActionObserve, xpv2.ManagementActionLateInitialize}
)

// fakeSecretsStoreAPI serves one Store holding one secret. Creating a secret is
// refused the way Cloudflare refuses a name that is already taken.
type fakeSecretsStoreAPI struct {
	url  string
	mu   sync.Mutex
	reqs []string
}

func newFakeSecretsStoreAPI(t *testing.T) *fakeSecretsStoreAPI {
	t.Helper()
	storePath := fmt.Sprintf("/accounts/%s/secrets_store/stores/%s", planAccID, planStoreID)
	secretPath := storePath + "/secrets/" + planSecretID
	const times = `"created":"2026-07-13T17:49:59Z","modified":"2026-10-27T01:34:50Z"`
	ok := func(w http.ResponseWriter, result string) {
		fmt.Fprintf(w, `{"success":true,"errors":[],"messages":[],"result":%s}`, result)
	}
	fail := func(w http.ResponseWriter, status int, message string) {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"success":false,"errors":[{"code":%d,"message":%q}],"messages":[],"result":null}`, status, message)
	}

	f := &fakeSecretsStoreAPI{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == storePath:
			ok(w, fmt.Sprintf(`{"id":%q,"account_id":%q,"name":%q,%s}`, planStoreID, planAccID, planStoreName, times))
		case r.Method == http.MethodGet && r.URL.Path == secretPath:
			ok(w, fmt.Sprintf(`{"id":%q,"account_id":%q,"store_id":%q,"name":%q,"scopes":["workers"],"status":"active",%s}`, planSecretID, planAccID, planStoreID, planSecretName, times))
		case r.Method == http.MethodPost && r.URL.Path == storePath+"/secrets":
			fail(w, http.StatusBadRequest, "secret_name_already_exists")
		default:
			fail(w, http.StatusNotFound, "not found")
		}
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeSecretsStoreAPI) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

func (f *fakeSecretsStoreAPI) writes() []string {
	return slices.DeleteFunc(f.requests(), func(r string) bool { return strings.HasPrefix(r, http.MethodGet+" ") })
}

// secretsStoreHarness runs the workspace calls upjet's controller makes,
// against the real provider binary and a fake API.
type secretsStoreHarness struct {
	api   *fakeSecretsStoreAPI
	store *terraform.WorkspaceStore
	setup terraform.Setup
}

func newSecretsStoreHarness(t *testing.T) *secretsStoreHarness {
	t.Helper()
	bin := os.Getenv("CLOUDFLARE_PROVIDER_BIN")
	if bin == "" {
		t.Skip("CLOUDFLARE_PROVIDER_BIN not set")
	}
	setupTofuEnv(t, bin)
	api := newFakeSecretsStoreAPI(t)
	return &secretsStoreHarness{
		api:   api,
		store: terraform.NewWorkspaceStore(logging.NewNopLogger()),
		setup: terraform.Setup{
			Version:       "1.5.7",
			Requirement:   terraform.ProviderRequirement{Source: "cloudflare/cloudflare", Version: "5.30.0"},
			Configuration: map[string]any{"api_token": strings.Repeat("a", 40), "base_url": api.url},
		},
	}
}

func (h *secretsStoreHarness) workspace(t *testing.T, cr resource.Terraformed, cfg *ujconfig.Resource) *terraform.Workspace {
	t.Helper()
	w, err := h.store.Workspace(context.Background(), fixedSecret{val: []byte("dummy")}, cr, h.setup, cfg)
	if err != nil {
		t.Fatalf("Workspace() = %v", err)
	}
	return w
}

// observe refreshes (or imports) the resource and then copies the state back to
// the CR, as the controller does, so that the next reconcile starts from it.
func (h *secretsStoreHarness) observe(t *testing.T, cr resource.Terraformed, cfg *ujconfig.Resource, useImport bool) map[string]any {
	t.Helper()
	w := h.workspace(t, cr, cfg)
	var res terraform.RefreshResult
	var err error
	if useImport {
		var imported terraform.ImportResult
		imported, err = w.Import(context.Background(), cr)
		res = terraform.RefreshResult(imported)
	} else {
		res, err = w.Refresh(context.Background())
	}
	if err != nil || !res.Exists {
		t.Fatalf("observe = (exists=%v, err=%v), reqs=%v", res.Exists, err, h.api.requests())
	}
	state := map[string]any{}
	if err := json.Unmarshal(res.State.GetAttributes(), &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if _, err := resource.SetCriticalAnnotations(cr, cfg, state, string(res.State.GetPrivateRaw())); err != nil {
		t.Fatalf("SetCriticalAnnotations() = %v", err)
	}
	if err := cr.SetObservation(state); err != nil {
		t.Fatalf("SetObservation() = %v", err)
	}
	if _, err := cr.LateInitialize(res.State.GetAttributes()); err != nil {
		t.Fatalf("LateInitialize() = %v", err)
	}
	return state
}

// plan runs the Plan of the reconcile that follows an observation.
func (h *secretsStoreHarness) plan(t *testing.T, cr resource.Terraformed, cfg *ujconfig.Resource) terraform.PlanResult {
	t.Helper()
	res, err := h.workspace(t, cr, cfg).Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan() = %v", err)
	}
	return res
}

func newPlanStore(uid, extName string, policies []xpv2.ManagementAction) *ssv1alpha1.Store {
	cr := &ssv1alpha1.Store{}
	cr.SetName("st-" + uid)
	cr.SetUID(types.UID("st-" + uid))
	cr.SetManagementPolicies(policies)
	acc, name := planAccID, planStoreName
	cr.Spec.ForProvider.AccountID = &acc
	cr.Spec.ForProvider.Name = &name
	meta.SetExternalName(cr, extName)
	cr.CreationTimestamp = metav1.Now()
	return cr
}

func newPlanStoreSecret(uid, extName, scope string) *ssv1alpha1.StoreSecret {
	cr := &ssv1alpha1.StoreSecret{}
	cr.SetName("ss-" + uid)
	cr.SetUID(types.UID("ss-" + uid))
	cr.SetManagementPolicies(fullPolicies)
	acc, store, name := planAccID, planStoreID, planSecretName
	cr.Spec.ForProvider.AccountID = &acc
	cr.Spec.ForProvider.StoreID = &store
	cr.Spec.ForProvider.Name = &name
	cr.Spec.ForProvider.Scopes = []*string{&scope}
	cr.Spec.ForProvider.ValueSecretRef = xpv2.SecretKeySelector{Key: "k", SecretReference: xpv2.SecretReference{Name: "s", Namespace: "ns"}}
	meta.SetExternalName(cr, extName)
	cr.CreationTimestamp = metav1.Now()
	return cr
}

func secretsStoreResource(t *testing.T, name string) *ujconfig.Resource {
	t.Helper()
	cfg := GetProvider().Resources[name]
	if cfg == nil {
		t.Fatalf("%s not configured", name)
	}
	return cfg
}

// TestSecretsStorePlanAfterRefresh observes a Store and a StoreSecret rebuilt
// from their CR alone, as after a provider restart. A StoreSecret plans no
// change. A Store reads force back as null and, with a policy that reaches
// Plan, is NOT up to date: provider 5.30.0 plans force = false and the apply
// then fails. The Store cases pin that behavior; they do not endorse it.
func TestSecretsStorePlanAfterRefresh(t *testing.T) {
	h := newSecretsStoreHarness(t)
	storeCfg := secretsStoreResource(t, "cloudflare_secrets_store")
	secretCfg := secretsStoreResource(t, "cloudflare_secrets_store_secret")
	empty := terraform.PlanResult{Exists: true, UpToDate: true}

	assertForceNull := func(t *testing.T, state map[string]any) {
		t.Helper()
		if v, ok := state["force"]; !ok || v != nil {
			t.Fatalf("state force = %v (present=%v), want null", v, ok)
		}
	}
	assertNoWrites := func(t *testing.T) {
		t.Helper()
		if w := h.api.writes(); len(w) != 0 {
			t.Fatalf("API writes = %v, want none", w)
		}
	}

	for name, extName := range map[string]string{"bare_id": planStoreID, "two_part": planAccID + "/" + planStoreID} {
		// Observe and LateInitialize only: upjet imports and never plans.
		t.Run("Store/observe_only_"+name, func(t *testing.T) {
			cr := newPlanStore("obs-"+name, extName, observePolicies)
			assertForceNull(t, h.observe(t, cr, storeCfg, true))
			assertNoWrites(t)
		})

		t.Run("Store/plan_is_not_empty_"+name, func(t *testing.T) {
			cr := newPlanStore(name, extName, fullPolicies)
			assertForceNull(t, h.observe(t, cr, storeCfg, false))
			assertForceNull(t, h.observe(t, cr, storeCfg, false))
			if got, want := h.plan(t, cr, storeCfg), (terraform.PlanResult{Exists: true}); got != want {
				t.Fatalf("Plan() = %+v, want %+v", got, want)
			}
			_, err := h.workspace(t, cr, storeCfg).Apply(context.Background())
			if err == nil || !strings.Contains(err.Error(), "inconsistent result after apply") || !strings.Contains(err.Error(), ".force") {
				t.Fatalf("Apply() = %v, want an inconsistent result on .force", err)
			}
			assertNoWrites(t)
		})
	}

	// Declaring force on a Store already in state plans its replacement.
	t.Run("Store/declaring_force_plans_replacement", func(t *testing.T) {
		cr := newPlanStore("declare", planStoreID, fullPolicies)
		assertForceNull(t, h.observe(t, cr, storeCfg, false))
		force := false
		cr.Spec.ForProvider.Force = &force
		h.observe(t, cr, storeCfg, false)
		_, err := h.workspace(t, cr, storeCfg).Plan(context.Background())
		if err == nil || !strings.Contains(err.Error(), "prevent_destroy") {
			t.Fatalf("Plan() = %v, want a replacement stopped by prevent_destroy", err)
		}
		assertNoWrites(t)
	})

	for name, extName := range map[string]string{"bare_id": planSecretID, "three_part": planAccID + "/" + planStoreID + "/" + planSecretID} {
		t.Run("StoreSecret/empty_plan_"+name, func(t *testing.T) {
			cr := newPlanStoreSecret(name, extName, "workers")
			h.observe(t, cr, secretCfg, false)
			h.observe(t, cr, secretCfg, false)
			if got := h.plan(t, cr, secretCfg); got != empty {
				t.Fatalf("Plan() = %+v, want %+v", got, empty)
			}
			assertNoWrites(t)
		})
	}

	// Control: the plan must report a real difference, or the empty plans above
	// would prove nothing.
	t.Run("StoreSecret/drifted_scopes_are_not_up_to_date", func(t *testing.T) {
		cr := newPlanStoreSecret("drift", planSecretID, "ai_gateway")
		h.observe(t, cr, secretCfg, false)
		if got := h.plan(t, cr, secretCfg); got.UpToDate {
			t.Fatalf("Plan() = %+v, want UpToDate=false", got)
		}
		assertNoWrites(t)
	})
}

// TestSecretsStoreLegacyExternalNameRecreate reproduces the failure behind the
// v2.0.1 rollback. With the external-name config of v2.0.0 and v2.0.1, a
// StoreSecret holding a composite external name refreshes as missing and the
// following Create is refused because the name is taken.
func TestSecretsStoreLegacyExternalNameRecreate(t *testing.T) {
	h := newSecretsStoreHarness(t)
	legacy := *secretsStoreResource(t, "cloudflare_secrets_store_secret")
	legacy.ExternalName = ujconfig.IdentifierFromProvider

	composite := planAccID + "/" + planStoreID + "/" + planSecretID
	cr := newPlanStoreSecret("legacy", composite, "workers")
	w := h.workspace(t, cr, &legacy)

	res, err := w.Refresh(context.Background())
	if err != nil || res.Exists {
		t.Fatalf("Refresh() = (exists=%v, err=%v), want the secret reported missing, reqs=%v", res.Exists, err, h.api.requests())
	}
	_, err = w.Apply(context.Background())
	if err == nil || !strings.Contains(err.Error(), "secret_name_already_exists") {
		t.Fatalf("Apply() = %v, want secret_name_already_exists", err)
	}

	collection := fmt.Sprintf("/accounts/%s/secrets_store/stores/%s/secrets", planAccID, planStoreID)
	for _, want := range []string{"GET " + collection + "/" + composite, "POST " + collection} {
		if !slices.Contains(h.api.requests(), want) {
			t.Fatalf("requests = %v, want %q", h.api.requests(), want)
		}
	}
}
