/*
Copyright The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	"sigs.k8s.io/cluster-api-provider-azure/azure"
	"sigs.k8s.io/cluster-api-provider-azure/azure/scope"
)

func asoSecretTestScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clusterv1.AddToScheme(scheme)
	_ = infrav1.AddToScheme(scheme)
	_ = clientgoscheme.AddToScheme(scheme)
	return scheme
}

// asoSecretTestOwners returns an owner of each kind that references identityRef.
func asoSecretTestOwners(identityRef *corev1.ObjectReference) map[string]client.Object {
	return map[string]client.Object{
		infrav1.AzureClusterKind: getASOAzureCluster(func(c *infrav1.AzureCluster) {
			c.Spec.IdentityRef = identityRef
		}),
		infrav1.AzureManagedControlPlaneKind: getASOAzureManagedControlPlane(func(c *infrav1.AzureManagedControlPlane) {
			c.Spec.IdentityRef = identityRef
			c.Spec.SubscriptionID = "123"
		}),
	}
}

// TestASOSecretNamespaceNotAllowed checks that a cluster in a namespace the identity doesn't allow gets no
// credential, whatever the identity type, and that the identity's Secret isn't even read.
func TestASOSecretNamespaceNotAllowed(t *testing.T) {
	const identityNS = "identity-ns"
	ref := &corev1.ObjectReference{Name: "my-azure-cluster-identity", Namespace: identityNS}
	denials := map[string]*infrav1.AllowedNamespaces{
		"unset":           nil,
		"other namespace": {NamespaceList: []string{"other"}},
	}

	for _, idType := range []infrav1.IdentityType{
		infrav1.ServicePrincipal,
		infrav1.ManualServicePrincipal,
		infrav1.ServicePrincipalCertificate,
		infrav1.WorkloadIdentity,
		infrav1.UserAssignedMSI,
		infrav1.UserAssignedIdentityCredential,
	} {
		for kind, owner := range asoSecretTestOwners(ref) {
			for denial, allowed := range denials {
				newReconciler := func(identitySecretReads *int) *ASOSecretReconciler {
					identity := getASOAzureClusterIdentity(func(i *infrav1.AzureClusterIdentity) {
						i.Namespace = identityNS
						i.Spec.Type = idType
						i.Spec.ClientSecret = corev1.SecretReference{Name: "fooSecret", Namespace: identityNS}
						i.Spec.AllowedNamespaces = allowed
					})
					identitySecret := getASOAzureClusterIdentitySecret(func(s *corev1.Secret) { s.Namespace = identityNS })
					c := fake.NewClientBuilder().
						WithScheme(asoSecretTestScheme()).
						WithObjects(owner.DeepCopyObject().(client.Object), identity, identitySecret, getASOCluster()).
						WithInterceptorFuncs(interceptor.Funcs{
							Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
								if _, ok := obj.(*corev1.Secret); ok && key.Name == identitySecret.Name {
									*identitySecretReads++
								}
								return c.Get(ctx, key, obj, opts...)
							},
						}).
						Build()
					return &ASOSecretReconciler{Client: c, Recorder: record.NewFakeRecorder(128), CredentialCache: azure.NewCredentialCache()}
				}
				name := kind + "/" + string(idType) + "/" + denial

				t.Run(name+"/reconcile", func(t *testing.T) {
					g := NewWithT(t)
					reads := 0
					r := newReconciler(&reads)
					_, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(owner)})
					g.Expect(errors.Is(err, scope.ErrNamespaceNotAllowedByIdentity)).To(BeTrue(), "unexpected error: %v", err)
					g.Expect(reads).To(BeZero())
					err = r.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "my-cluster-aso-secret"}, &corev1.Secret{})
					g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "no ASO secret may be created, got %v", err)
				})

				// The builder must deny on its own, not only because creating the scope failed first.
				t.Run(name+"/secret builder", func(t *testing.T) {
					g := NewWithT(t)
					reads := 0
					secret, err := newReconciler(&reads).createSecretFromClusterIdentity(t.Context(), ref, getASOCluster(), scope.AzureClients{})
					g.Expect(errors.Is(err, scope.ErrNamespaceNotAllowedByIdentity)).To(BeTrue(), "unexpected error: %v", err)
					g.Expect(secret).To(BeNil())
					g.Expect(reads).To(BeZero())
				})
			}
		}
	}
}

// TestASOSecretIdentityReadErrorIsNotADenial checks that an API error isn't reported as a denied namespace.
func TestASOSecretIdentityReadErrorIsNotADenial(t *testing.T) {
	g := NewWithT(t)
	boom := errors.New("api server unavailable")
	c := fake.NewClientBuilder().WithScheme(asoSecretTestScheme()).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return boom
			},
		}).Build()
	r := &ASOSecretReconciler{Client: c}
	ref := &corev1.ObjectReference{Name: "my-azure-cluster-identity", Namespace: "default"}
	_, err := r.createSecretFromClusterIdentity(t.Context(), ref, getASOCluster(), scope.AzureClients{})
	g.Expect(errors.Is(err, boom)).To(BeTrue(), "unexpected error: %v", err)
	g.Expect(errors.Is(err, scope.ErrNamespaceNotAllowedByIdentity)).To(BeFalse())
}

// TestASOSecretUpdatesExistingSecret covers Palette's pivot, which copies <cluster>-aso-secret to the target
// cluster and, for IaaS, drops its owner references. CAPZ must take that copy over and keep it current,
// because the identity's client ID or client secret can change after the pivot. The identity is the one
// Palette creates, with the cluster's namespace in the list and an empty selector.
func TestASOSecretUpdatesExistingSecret(t *testing.T) {
	ref := &corev1.ObjectReference{Name: "my-azure-cluster-identity", Namespace: "default"}
	for _, idType := range []infrav1.IdentityType{infrav1.ServicePrincipal, infrav1.UserAssignedMSI} {
		for kind := range asoSecretTestOwners(ref) {
			for _, tc := range []struct {
				name          string
				owned, paused bool
			}{
				{name: "owner references dropped by pivot"},
				{name: "already owned", owned: true},
				{name: "paused cluster keeps its secret", owned: true, paused: true},
			} {
				t.Run(kind+"/"+string(idType)+"/"+tc.name, func(t *testing.T) {
					g := NewWithT(t)
					owner := asoSecretTestOwners(ref)[kind]
					identity := getASOAzureClusterIdentity(func(i *infrav1.AzureClusterIdentity) {
						i.Spec.Type = idType
						i.Spec.ClientID = "new-client-id"
						i.Spec.AllowedNamespaces = &infrav1.AllowedNamespaces{
							NamespaceList: []string{"default"},
							Selector:      &metav1.LabelSelector{},
						}
						if idType == infrav1.ServicePrincipal {
							i.Spec.ClientSecret = corev1.SecretReference{Name: "fooSecret", Namespace: "default"}
						}
					})
					existing := getASOSecret(owner, func(s *corev1.Secret) {
						if !tc.owned {
							s.OwnerReferences = nil
						}
						s.Data = map[string][]byte{
							"AZURE_CLIENT_ID":     []byte("old-client-id"),
							"AZURE_CLIENT_SECRET": []byte("old-secret"),
						}
					})
					cluster := getASOCluster(func(c *clusterv1.Cluster) { c.Spec.Paused = ptr.To(tc.paused) })
					c := fake.NewClientBuilder().WithScheme(asoSecretTestScheme()).
						WithObjects(owner, identity, getASOAzureClusterIdentitySecret(), existing, cluster).Build()
					r := &ASOSecretReconciler{Client: c, Recorder: record.NewFakeRecorder(128), CredentialCache: azure.NewCredentialCache()}

					_, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(owner)})
					g.Expect(err).NotTo(HaveOccurred())

					got := &corev1.Secret{}
					g.Expect(c.Get(t.Context(), client.ObjectKeyFromObject(existing), got)).To(Succeed())
					if tc.paused {
						g.Expect(got.Data).To(Equal(existing.Data))
						return
					}
					g.Expect(got.Data).To(HaveKeyWithValue("AZURE_CLIENT_ID", []byte("new-client-id")))
					if idType == infrav1.ServicePrincipal {
						g.Expect(got.Data).To(HaveKeyWithValue("AZURE_CLIENT_SECRET", []byte("fooSecret")))
					} else {
						g.Expect(got.Data).NotTo(HaveKeyWithValue("AZURE_CLIENT_SECRET", []byte("old-secret")))
					}
					g.Expect(got.OwnerReferences).To(HaveLen(1))
					g.Expect(got.OwnerReferences[0].Name).To(Equal(owner.GetName()))
				})
			}
		}
	}
}
