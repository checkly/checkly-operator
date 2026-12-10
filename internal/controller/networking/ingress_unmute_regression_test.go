package networking

import (
	"context"
	"path/filepath"
	"testing"

	checklyv1alpha1 "github.com/checkly/checkly-operator/api/checkly/v1alpha1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestIngressReconcileUnmutesExistingCheck(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := checklyv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const domain = "example.test"
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{
		Name: "test-ingress", Namespace: "default", Finalizers: []string{domain + "/finalizer"},
		Annotations: map[string]string{domain + "/enabled": "true", domain + "/group": "group", domain + "/muted": "false"},
	}, Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{{Host: "example.test"}}, DefaultBackend: &networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "test-service", Port: networkingv1.ServiceBackendPort{Number: 80}}}}}
	check := &checklyv1alpha1.ApiCheck{ObjectMeta: metav1.ObjectMeta{
		Name: "test-ingress-exampletest", Namespace: "default", Labels: map[string]string{"ingress-controller": "test-ingress", "keep": "yes"},
	}, Spec: checklyv1alpha1.ApiCheckSpec{Endpoint: "https://example.test/", Group: "group", Success: "200", Muted: true}, Status: checklyv1alpha1.ApiCheckStatus{ID: "persisted-check"}}
	useExistingCluster := false
	env := &envtest.Environment{UseExistingCluster: &useExistingCluster, CRDDirectoryPaths: []string{filepath.Join("..", "..", "..", "config", "crd", "bases")}, ErrorIfCRDPathMissing: true}
	env.ControlPlane.GetAPIServer().Configure().Set("advertise-address", "127.0.0.1")
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := env.Stop(); err != nil {
			t.Error(err)
		}
	})
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, ingress); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, check); err != nil {
		t.Fatal(err)
	}
	check.Status.ID = "persisted-check"
	if err := c.Status().Update(ctx, check); err != nil {
		t.Fatal(err)
	}
	r := &IngressReconciler{Client: c, Scheme: scheme, ControllerDomain: domain}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: ingress.Name, Namespace: ingress.Namespace}}); err != nil {
		t.Fatalf("reconcile unmute: %v", err)
	}
	var got checklyv1alpha1.ApiCheck
	if err := c.Get(ctx, client.ObjectKeyFromObject(check), &got); err != nil {
		t.Fatal(err)
	}
	if got.Spec.Muted {
		t.Fatal("check is still muted after explicit unmute")
	}
	if got.Status.ID != check.Status.ID || got.Labels["keep"] != "yes" {
		t.Fatalf("update lost existing metadata or check ID: %#v", got)
	}
}
