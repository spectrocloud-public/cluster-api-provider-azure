/*
Copyright 2026 The Kubernetes Authors.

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

package managed_test

import (
	"context"
	"testing"

	asocontainerservicev1 "github.com/Azure/azure-service-operator/v2/api/containerservice/v1api20250801"
	asonetworkv1 "github.com/Azure/azure-service-operator/v2/api/network/v1api20201101"
	asoresourcesv1 "github.com/Azure/azure-service-operator/v2/api/resources/v1api20200601"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	"sigs.k8s.io/cluster-api-provider-azure/azure"
	"sigs.k8s.io/cluster-api-provider-azure/azure/converters/managed"
	"sigs.k8s.io/cluster-api-provider-azure/azure/scope"
	"sigs.k8s.io/cluster-api-provider-azure/azure/services/aso"
	"sigs.k8s.io/cluster-api-provider-azure/internal/webhooks"
)

const usSecretARM = "https://management.azure.ussec.scombine.scloud/"

func controlPlane(name string, mutate func(*infrav1.AzureManagedControlPlane)) *infrav1.AzureManagedControlPlane {
	cp := &infrav1.AzureManagedControlPlane{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: infrav1.AzureManagedControlPlaneSpec{
			AzureManagedControlPlaneClassSpec: infrav1.AzureManagedControlPlaneClassSpec{
				ResourceGroupName: name + "-rg",
				SubscriptionID:    "00000000-0000-0000-0000-000000000000",
				Location:          "centralus",
				Version:           "v1.35.9",
			},
			SSHPublicKey: ptr.To("c3NoLXJzYSBBQUFB"),
		},
	}
	if mutate != nil {
		mutate(cp)
	}
	return cp
}

func pool(name, mode string, replicas int32, mutate func(*infrav1.AzureManagedMachinePool)) managed.PoolInput {
	ammp := &infrav1.AzureManagedMachinePool{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: infrav1.AzureManagedMachinePoolSpec{
			AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
				Mode:         mode,
				SKU:          "Standard_D4s_v3",
				OSDiskSizeGB: ptr.To(128),
			},
		},
	}
	if mutate != nil {
		mutate(ammp)
	}
	return managed.PoolInput{
		InfraMachinePool: ammp,
		MachinePool: &clusterv1.MachinePool{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       clusterv1.MachinePoolSpec{Replicas: ptr.To(replicas)},
		},
	}
}

func testCluster(name string) *clusterv1.Cluster {
	return &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: clusterv1.ClusterSpec{
			ClusterNetwork: clusterv1.ClusterNetwork{
				Pods:     clusterv1.NetworkRanges{CIDRBlocks: []string{"192.168.0.0/16"}},
				Services: clusterv1.NetworkRanges{CIDRBlocks: []string{"10.96.0.0/12"}},
			},
		},
	}
}

func legacyScheme(g Gomega) *runtime.Scheme {
	s := runtime.NewScheme()
	g.Expect(asocontainerservicev1.AddToScheme(s)).To(Succeed())
	g.Expect(asoresourcesv1.AddToScheme(s)).To(Succeed())
	g.Expect(asonetworkv1.AddToScheme(s)).To(Succeed())
	return s
}

func legacyApply[T genruntime.MetaObject](g Gomega, s *runtime.Scheme, spec azure.ASOResourceSpecGetter[T]) T {
	obj, err := aso.PatchedParameters(testCtx, s, spec, *new(T))
	g.Expect(err).NotTo(HaveOccurred())
	return obj
}

// legacy reproduces what the legacy path sends to ASO: the admission webhooks' Default(), the legacy scope's
// spec builders, and the ASO reconciler's patch step.
func legacy(g Gomega, cluster *clusterv1.Cluster, cp *infrav1.AzureManagedControlPlane, pools []managed.PoolInput, armEndpoint string) (*asocontainerservicev1.ManagedCluster, []*asocontainerservicev1.ManagedClustersAgentPool, []*asoresourcesv1.ResourceGroup) {
	s := legacyScheme(g)
	cp = cp.DeepCopy()
	g.Expect((&webhooks.AzureManagedControlPlaneWebhook{}).Default(testCtx, cp)).To(Succeed())
	var mps []scope.ManagedMachinePool
	for _, p := range pools {
		ammp := p.InfraMachinePool.DeepCopy()
		g.Expect((&webhooks.AzureManagedMachinePoolWebhook{}).Default(testCtx, ammp)).To(Succeed())
		mps = append(mps, scope.ManagedMachinePool{InfraMachinePool: ammp, MachinePool: p.MachinePool.DeepCopy()})
	}
	cpScope := &scope.ManagedControlPlaneScope{Cluster: cluster.DeepCopy(), ControlPlane: cp, ManagedMachinePools: mps}
	cpScope.AzureClients.ResourceManagerEndpoint = armEndpoint

	mc := legacyApply(g, s, cpScope.ManagedClusterSpec()).(*asocontainerservicev1.ManagedCluster)
	var aps []*asocontainerservicev1.ManagedClustersAgentPool
	for _, mp := range mps {
		mpScope := &scope.ManagedMachinePoolScope{
			ManagedClusterScoper: cpScope,
			Cluster:              cpScope.Cluster,
			ControlPlane:         cp,
			MachinePool:          mp.MachinePool,
			InfraMachinePool:     mp.InfraMachinePool,
		}
		aps = append(aps, legacyApply(g, s, mpScope.AgentPoolSpec()).(*asocontainerservicev1.ManagedClustersAgentPool))
	}
	var rgs []*asoresourcesv1.ResourceGroup
	for _, rg := range cpScope.GroupSpecs() {
		rgs = append(rgs, legacyApply(g, s, rg))
	}
	return mc, aps, rgs
}

var testCtx = context.Background()

func TestConvertMatchesLegacy(t *testing.T) {
	tests := []struct {
		name        string
		cp          *infrav1.AzureManagedControlPlane
		pools       []managed.PoolInput
		armEndpoint string
		check       func(g Gomega, got *managed.ConvertedCluster)
	}{
		{
			name:  "single pool",
			cp:    controlPlane("single", nil),
			pools: []managed.PoolInput{pool("syspool", "System", 3, nil)},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ManagedCluster.Spec.AgentPoolProfiles).To(HaveLen(1))
				g.Expect(*got.AgentPools[0].Spec.Count).To(Equal(3))
			},
		},
		{
			name: "multi-pool with autoscaling and taints",
			cp:   controlPlane("multi", nil),
			pools: []managed.PoolInput{
				pool("syspool", "System", 2, nil),
				pool("userpool", "User", 1, func(m *infrav1.AzureManagedMachinePool) {
					m.Spec.Scaling = &infrav1.ManagedMachinePoolScaling{MinSize: ptr.To(1), MaxSize: ptr.To(5)}
					m.Spec.Taints = infrav1.Taints{{Key: "workload", Value: "gpu", Effect: "NoSchedule"}}
					m.Spec.NodeLabels = map[string]string{"role": "worker"}
				}),
			},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				ap := got.AgentPools[1].Spec
				g.Expect(ap.EnableAutoScaling).To(Equal(ptr.To(true)))
				g.Expect(ap.MinCount).To(Equal(ptr.To(1)))
				g.Expect(ap.MaxCount).To(Equal(ptr.To(5)))
				g.Expect(ap.NodeTaints).To(ConsistOf("workload=gpu:NoSchedule"))
			},
		},
		{
			name: "kata pool using asoManagedClustersAgentPoolPatches",
			cp:   controlPlane("kata", nil),
			pools: []managed.PoolInput{
				pool("syspool", "System", 1, nil),
				pool("katapool", "User", 1, func(m *infrav1.AzureManagedMachinePool) {
					// YAML, as users write it; the legacy reconciler converts it to JSON first.
					m.Spec.ASOManagedClustersAgentPoolPatches = []string{"spec:\n  osSKU: AzureLinux\n  workloadRuntime: KataVmIsolation\n"}
				}),
			},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(string(ptr.Deref(got.AgentPools[1].Spec.WorkloadRuntime, ""))).To(Equal("KataVmIsolation"))
				g.Expect(string(ptr.Deref(got.AgentPools[1].Spec.OsSKU, ""))).To(Equal("AzureLinux"))
			},
		},
		{
			name: "asoManagedClusterPatches",
			cp: controlPlane("mcpatch", func(cp *infrav1.AzureManagedControlPlane) {
				cp.Spec.ASOManagedClusterPatches = []string{`{"spec":{"disableLocalAccounts":true}}`}
			}),
			pools: []managed.PoolInput{pool("syspool", "System", 1, nil)},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ManagedCluster.Spec.DisableLocalAccounts).To(Equal(ptr.To(true)))
			},
		},
		{
			name: "fork fqdnSubdomain",
			cp: controlPlane("fqdn", func(cp *infrav1.AzureManagedControlPlane) {
				cp.Spec.FqdnSubdomain = ptr.To("my-sub")
			}),
			pools: []managed.PoolInput{pool("syspool", "System", 1, nil)},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ManagedCluster.Spec.FqdnSubdomain).To(Equal(ptr.To("my-sub")))
			},
		},
		{
			name: "fork aadProfile.enableAzureRBAC",
			cp: controlPlane("rbac", func(cp *infrav1.AzureManagedControlPlane) {
				cp.Spec.AADProfile = &infrav1.AADProfile{Managed: true, EnableAzureRBAC: true, AdminGroupObjectIDs: []string{"00000000-0000-0000-0000-000000000001"}}
			}),
			pools: []managed.PoolInput{pool("syspool", "System", 1, nil)},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ManagedCluster.Spec.AadProfile).NotTo(BeNil())
				g.Expect(got.ManagedCluster.Spec.AadProfile.EnableAzureRBAC).To(Equal(ptr.To(true)))
			},
		},
		{
			name: "AzureUSSecretCloud region normalization",
			cp: controlPlane("ussec", func(cp *infrav1.AzureManagedControlPlane) {
				cp.Spec.Location = "ussec"
				cp.Spec.AzureEnvironment = azure.AzSecretCloudName
				cp.Spec.VirtualNetwork.ResourceGroup = "vnet-rg"
			}),
			pools:       []managed.PoolInput{pool("syspool", "System", 1, nil)},
			armEndpoint: usSecretARM,
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ResourceGroups).To(HaveLen(2))
				for _, rg := range got.ResourceGroups {
					g.Expect(rg.Spec.Location).To(Equal(ptr.To("eastus2")))
				}
				g.Expect(got.VirtualNetwork.Spec.Location).To(Equal(ptr.To("eastus2")))
				// The legacy ManagedClusterSpec passes spec.location through unnormalized.
				g.Expect(got.ManagedCluster.Spec.Location).To(Equal(ptr.To("ussec")))
			},
		},
		{
			name: "ussec location outside the emulator is not normalized",
			cp: controlPlane("ussec-public", func(cp *infrav1.AzureManagedControlPlane) {
				cp.Spec.Location = "ussec"
			}),
			pools: []managed.PoolInput{pool("syspool", "System", 1, nil)},
			check: func(g Gomega, got *managed.ConvertedCluster) {
				g.Expect(got.ResourceGroups[0].Spec.Location).To(Equal(ptr.To("ussec")))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			cluster := testCluster(tt.cp.Name)

			got, err := managed.Convert(testCtx, tt.cp, tt.pools, managed.ConvertOptions{
				Cluster:                 cluster,
				CredentialSecretName:    "aso-secret",
				EmitNetworkResources:    true,
				VNetReconcilePolicy:     managed.ReconcilePolicySkip,
				ResourceManagerEndpoint: tt.armEndpoint,
			})
			g.Expect(err).NotTo(HaveOccurred())

			wantMC, wantAPs, wantRGs := legacy(g, cluster, tt.cp, tt.pools, tt.armEndpoint)
			g.Expect(got.ManagedCluster.Spec).To(Equal(wantMC.Spec))
			g.Expect(got.ManagedCluster.Spec.AgentPoolProfiles).To(HaveLen(len(tt.pools)))
			g.Expect(got.AgentPools).To(HaveLen(len(wantAPs)))
			for i := range wantAPs {
				g.Expect(got.AgentPools[i].Spec).To(Equal(wantAPs[i].Spec))
			}
			g.Expect(got.ResourceGroups).To(HaveLen(len(wantRGs)))
			for i := range wantRGs {
				g.Expect(got.ResourceGroups[i].Spec).To(Equal(wantRGs[i].Spec))
			}
			g.Expect(got.VirtualNetwork).NotTo(BeNil())
			g.Expect(got.Subnet).NotTo(BeNil())

			// Every object is ready to embed in an AzureASOManaged* spec.resources entry.
			for _, obj := range []genruntime.MetaObject{got.ManagedCluster, got.AgentPools[0], got.ResourceGroups[0], got.VirtualNetwork, got.Subnet} {
				g.Expect(obj.GetObjectKind().GroupVersionKind().Kind).NotTo(BeEmpty())
				g.Expect(obj.GetName()).NotTo(BeEmpty())
				g.Expect(obj.GetNamespace()).To(Equal("default"))
				g.Expect(obj.GetAnnotations()).To(HaveKeyWithValue(managed.CredentialFromAnnotation, "aso-secret"))
			}
			// Network objects may be pre-existing customer resources: ASO must not adopt and delete them.
			network := []genruntime.MetaObject{got.VirtualNetwork, got.Subnet}
			for _, rg := range got.ResourceGroups {
				network = append(network, rg)
			}
			for _, obj := range network {
				g.Expect(obj.GetAnnotations()).To(HaveKeyWithValue(managed.ReconcilePolicyAnnotation, managed.ReconcilePolicySkip))
			}
			g.Expect(got.ManagedCluster.GetAnnotations()).NotTo(HaveKey(managed.ReconcilePolicyAnnotation))
			tt.check(g, got)
		})
	}
}

func TestConvertKeepsAgentPoolProfilesForExistingCluster(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("existing", nil)
	pools := []managed.PoolInput{pool("syspool", "System", 1, nil), pool("userpool", "User", 2, nil)}
	existing := &asocontainerservicev1.ManagedCluster{
		Status: asocontainerservicev1.ManagedCluster_STATUS{
			AgentPoolProfiles: []asocontainerservicev1.ManagedClusterAgentPoolProfile_STATUS{{Name: ptr.To("syspool")}},
		},
	}

	got, err := managed.Convert(testCtx, cp, pools, managed.ConvertOptions{Cluster: testCluster("existing"), ExistingManagedCluster: existing})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.ManagedCluster.Spec.AgentPoolProfiles).To(HaveLen(2))
	g.Expect(got.ResourceGroups).To(BeEmpty())
	g.Expect(got.VirtualNetwork).To(BeNil())
}

func TestConvertRejectsPreview(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("preview", func(cp *infrav1.AzureManagedControlPlane) { cp.Spec.EnablePreviewFeatures = ptr.To(true) })
	_, err := managed.Convert(testCtx, cp, nil, managed.ConvertOptions{})
	g.Expect(err).To(MatchError(ContainSubstring("enablePreviewFeatures")))
}

// A dynamic VNet (Palette sends no VNet name, so defaulting names it after the cluster) must be created by
// ASO: the caller asks for manage on the VNet and Subnet, while resource groups stay skip.
func TestConvertVNetReconcilePolicy(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("dyn", nil)
	pools := []managed.PoolInput{pool("syspool", "System", 1, nil)}
	opts := managed.ConvertOptions{Cluster: testCluster("dyn"), EmitNetworkResources: true}

	_, err := managed.Convert(testCtx, cp, pools, opts)
	g.Expect(err).To(MatchError(ContainSubstring("VNetReconcilePolicy")))

	// Not just non-empty: a value ASO does not know (here a mis-cased skip) must be rejected too.
	opts.VNetReconcilePolicy = "Skip"
	_, err = managed.Convert(testCtx, cp, pools, opts)
	g.Expect(err).To(MatchError(ContainSubstring(`got "Skip"`)))

	opts.VNetReconcilePolicy = managed.ReconcilePolicyManage
	got, err := managed.Convert(testCtx, cp, pools, opts)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.VirtualNetwork.GetAnnotations()).To(HaveKeyWithValue(managed.ReconcilePolicyAnnotation, managed.ReconcilePolicyManage))
	g.Expect(got.Subnet.GetAnnotations()).To(HaveKeyWithValue(managed.ReconcilePolicyAnnotation, managed.ReconcilePolicyManage))
	for _, rg := range got.ResourceGroups {
		g.Expect(rg.GetAnnotations()).To(HaveKeyWithValue(managed.ReconcilePolicyAnnotation, managed.ReconcilePolicySkip))
	}
}

func TestConvertRejectsEmptySSHPublicKey(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("nokey", func(cp *infrav1.AzureManagedControlPlane) { cp.Spec.SSHPublicKey = ptr.To("") })
	_, err := managed.Convert(testCtx, cp, nil, managed.ConvertOptions{})
	g.Expect(err).To(MatchError(ContainSubstring("sshPublicKey")))

	// nil means no key: deterministic output without a linuxProfile.
	cp.Spec.SSHPublicKey = nil
	got, err := managed.Convert(testCtx, cp, []managed.PoolInput{pool("syspool", "System", 1, nil)}, managed.ConvertOptions{Cluster: testCluster("nokey")})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.ManagedCluster.Spec.LinuxProfile).To(BeNil())
}

func TestConvertKeepsLiveAgentPoolCountAndSkipsCredentialAnnotation(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("live", nil)
	pools := []managed.PoolInput{pool("autopool", "System", 2, func(m *infrav1.AzureManagedMachinePool) {
		m.Spec.Scaling = &infrav1.ManagedMachinePoolScaling{MinSize: ptr.To(1), MaxSize: ptr.To(10)}
	})}
	existing := &asocontainerservicev1.ManagedClustersAgentPool{
		Status: asocontainerservicev1.ManagedClustersAgentPool_STATUS{Count: ptr.To(7)},
	}

	got, err := managed.Convert(testCtx, cp, pools, managed.ConvertOptions{
		Cluster:            testCluster("live"),
		ExistingAgentPools: map[string]genruntime.MetaObject{"autopool": existing},
	})
	g.Expect(err).NotTo(HaveOccurred())
	// An autoscaled pool keeps the live node count instead of resetting it to MachinePool replicas.
	g.Expect(got.AgentPools[0].Spec.Count).To(Equal(ptr.To(7)))
	g.Expect(got.ManagedCluster.GetAnnotations()).NotTo(HaveKey(managed.CredentialFromAnnotation))
	g.Expect(got.AgentPools[0].GetAnnotations()).NotTo(HaveKey(managed.CredentialFromAnnotation))
}

// Callers pass live objects: defaulting must run on copies, never write back into them.
func TestConvertDoesNotMutateInputs(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("immut", func(cp *infrav1.AzureManagedControlPlane) { cp.Spec.Version = "1.35.9" })
	pools := []managed.PoolInput{pool("syspool", "System", 1, nil)}
	wantCP, wantAMMP := cp.DeepCopy(), pools[0].InfraMachinePool.DeepCopy()

	_, err := managed.Convert(testCtx, cp, pools, managed.ConvertOptions{
		Cluster: testCluster("immut"), EmitNetworkResources: true, VNetReconcilePolicy: managed.ReconcilePolicySkip,
	})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(cp).To(Equal(wantCP))
	g.Expect(pools[0].InfraMachinePool).To(Equal(wantAMMP))
}

// A nil Cluster defaults to one named after the control plane, and a nil MachinePool to one named after its pool.
func TestConvertDefaultsNilClusterAndMachinePool(t *testing.T) {
	g := NewWithT(t)
	cp := controlPlane("nilcluster", nil)
	ammp := pool("syspool", "System", 1, nil).InfraMachinePool

	got, err := managed.Convert(testCtx, cp, []managed.PoolInput{{InfraMachinePool: ammp}}, managed.ConvertOptions{})
	g.Expect(err).NotTo(HaveOccurred())

	want, err := managed.Convert(testCtx, cp, []managed.PoolInput{{
		InfraMachinePool: ammp,
		MachinePool:      &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"}},
	}}, managed.ConvertOptions{Cluster: &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "nilcluster", Namespace: "default"}}})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.ManagedCluster.Spec).To(Equal(want.ManagedCluster.Spec))
	g.Expect(got.AgentPools[0].Spec).To(Equal(want.AgentPools[0].Spec))

	_, err = managed.Convert(testCtx, cp, []managed.PoolInput{{}}, managed.ConvertOptions{})
	g.Expect(err).To(MatchError(ContainSubstring("InfraMachinePool must not be nil")))
}
