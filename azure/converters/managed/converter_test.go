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

package managed

import (
	"context"
	"testing"

	asocontainerservicev1 "github.com/Azure/azure-service-operator/v2/api/containerservice/v1api20250801"
	"github.com/go-logr/logr"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	"sigs.k8s.io/cluster-api-provider-azure/azure/scope"
	"sigs.k8s.io/cluster-api-provider-azure/azure/services/aso"
)

func TestConvert_MatchesLegacyParameters(t *testing.T) {
	tests := []struct {
		name  string
		cp    *infrav1.AzureManagedControlPlane
		pools []PoolInput
	}{
		{
			name: "single pool",
			cp: &infrav1.AzureManagedControlPlane{
				ObjectMeta: metav1.ObjectMeta{Name: "test-aks", Namespace: "default"},
				Spec: infrav1.AzureManagedControlPlaneSpec{
					AzureManagedControlPlaneClassSpec: infrav1.AzureManagedControlPlaneClassSpec{
						SubscriptionID: "00000000-0000-0000-0000-000000000000",
						Location:       "centralus",
						Version:        "v1.35.9",
					},
					SSHPublicKey: ptr.To("c3NoLXJzYSBBQUFB"),
				},
			},
			pools: []PoolInput{
				{
					InfraMachinePool: &infrav1.AzureManagedMachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec: infrav1.AzureManagedMachinePoolSpec{
							AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
								Mode:         "System",
								SKU:          "Standard_D4s_v3",
								OSDiskSizeGB: ptr.To(128),
							},
						},
					},
					MachinePool: &clusterv1.MachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec: clusterv1.MachinePoolSpec{
							Replicas: ptr.To[int32](3),
						},
					},
				},
			},
		},
		{
			name: "multi-pool with autoscaling and taints",
			cp: &infrav1.AzureManagedControlPlane{
				ObjectMeta: metav1.ObjectMeta{Name: "test-aks-multi", Namespace: "default"},
				Spec: infrav1.AzureManagedControlPlaneSpec{
					AzureManagedControlPlaneClassSpec: infrav1.AzureManagedControlPlaneClassSpec{
						SubscriptionID: "00000000-0000-0000-0000-000000000000",
						Location:       "eastus",
						Version:        "v1.35.9",
					},
					SSHPublicKey: ptr.To("c3NoLXJzYSBBQUFB"),
				},
			},
			pools: []PoolInput{
				{
					InfraMachinePool: &infrav1.AzureManagedMachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec: infrav1.AzureManagedMachinePoolSpec{
							AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
								Mode:         "System",
								SKU:          "Standard_D4s_v3",
								OSDiskSizeGB: ptr.To(128),
							},
						},
					},
					MachinePool: &clusterv1.MachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec:       clusterv1.MachinePoolSpec{Replicas: ptr.To[int32](2)},
					},
				},
				{
					InfraMachinePool: &infrav1.AzureManagedMachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "userpool", Namespace: "default"},
						Spec: infrav1.AzureManagedMachinePoolSpec{
							AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
								Mode:         "User",
								SKU:          "Standard_D8s_v3",
								OSDiskSizeGB: ptr.To(128),
								Scaling: &infrav1.ManagedMachinePoolScaling{
									MinSize: ptr.To(1),
									MaxSize: ptr.To(5),
								},
								Taints: infrav1.Taints{
									{Key: "workload", Value: "gpu", Effect: infrav1.TaintEffect("NoSchedule")},
								},
								NodeLabels: map[string]string{"role": "worker"},
							},
						},
					},
					MachinePool: &clusterv1.MachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "userpool", Namespace: "default"},
						Spec:       clusterv1.MachinePoolSpec{Replicas: ptr.To[int32](1)},
					},
				},
			},
		},
		{
			name: "kata pool using asoManagedClustersAgentPoolPatches",
			cp: &infrav1.AzureManagedControlPlane{
				ObjectMeta: metav1.ObjectMeta{Name: "test-aks-kata", Namespace: "default"},
				Spec: infrav1.AzureManagedControlPlaneSpec{
					AzureManagedControlPlaneClassSpec: infrav1.AzureManagedControlPlaneClassSpec{
						SubscriptionID: "00000000-0000-0000-0000-000000000000",
						Location:       "centralus",
						Version:        "v1.35.9",
					},
					SSHPublicKey: ptr.To("c3NoLXJzYSBBQUFB"),
				},
			},
			pools: []PoolInput{
				{
					InfraMachinePool: &infrav1.AzureManagedMachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec: infrav1.AzureManagedMachinePoolSpec{
							AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
								Mode:         "System",
								SKU:          "Standard_D4s_v3",
								OSDiskSizeGB: ptr.To(128),
							},
						},
					},
					MachinePool: &clusterv1.MachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "syspool", Namespace: "default"},
						Spec:       clusterv1.MachinePoolSpec{Replicas: ptr.To[int32](1)},
					},
				},
				{
					InfraMachinePool: &infrav1.AzureManagedMachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "katapool", Namespace: "default"},
						Spec: infrav1.AzureManagedMachinePoolSpec{
							AzureManagedMachinePoolClassSpec: infrav1.AzureManagedMachinePoolClassSpec{
								Mode:         "User",
								SKU:          "Standard_D8s_v3",
								OSDiskSizeGB: ptr.To(128),
								ASOManagedClustersAgentPoolPatches: []string{
									`{"spec":{"osSKU":"AzureLinux","workloadRuntime":"KataVmIsolation"}}`,
								},
							},
						},
					},
					MachinePool: &clusterv1.MachinePool{
						ObjectMeta: metav1.ObjectMeta{Name: "katapool", Namespace: "default"},
						Spec:       clusterv1.MachinePoolSpec{Replicas: ptr.To[int32](1)},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()

			cluster := &clusterv1.Cluster{
				ObjectMeta: metav1.ObjectMeta{Name: tt.cp.Name, Namespace: tt.cp.Namespace},
				Spec: clusterv1.ClusterSpec{
					ClusterNetwork: clusterv1.ClusterNetwork{
						Pods:     clusterv1.NetworkRanges{CIDRBlocks: []string{"192.168.0.0/16"}},
						Services: clusterv1.NetworkRanges{CIDRBlocks: []string{"10.96.0.0/12"}},
					},
				},
			}

			got, err := Convert(ctx, tt.cp, tt.pools, ConvertOptions{
				Cluster:              cluster,
				CredentialSecretName: tt.cp.Name + "-aso-secret",
				EmitNetworkResources: true,
			})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(got.ManagedCluster).NotTo(BeNil())
			g.Expect(got.AgentPools).To(HaveLen(len(tt.pools)))
			g.Expect(got.ResourceGroup).NotTo(BeNil())
			g.Expect(got.VirtualNetwork).NotTo(BeNil())
			g.Expect(got.Subnet).NotTo(BeNil())

			// Compare directly against legacy scope -> Parameters() + ExtraPatches().
			legacyCP := tt.cp.DeepCopy()
			g.Expect(DefaultAzureManagedControlPlane(logr.Discard(), legacyCP)).To(Succeed())
			var legacyPools []scope.ManagedMachinePool
			for _, p := range tt.pools {
				ammp := p.InfraMachinePool.DeepCopy()
				DefaultAzureManagedMachinePool(ammp)
				legacyPools = append(legacyPools, scope.ManagedMachinePool{
					InfraMachinePool: ammp,
					MachinePool:      p.MachinePool.DeepCopy(),
				})
			}
			legacyScope := &scope.ManagedControlPlaneScope{
				Cluster:             cluster.DeepCopy(),
				ControlPlane:        legacyCP,
				ManagedMachinePools: legacyPools,
			}
			legacyMCSpec := legacyScope.ManagedClusterSpec()
			legacyMCObj, err := legacyMCSpec.Parameters(ctx, nil)
			g.Expect(err).NotTo(HaveOccurred())
			if patcher, ok := legacyMCSpec.(aso.Patcher); ok {
				g.Expect(applyExtraPatches(legacyMCObj, patcher.ExtraPatches())).To(Succeed())
			}
			g.Expect(got.ManagedCluster.Spec).To(Equal(legacyMCObj.(*asocontainerservicev1.ManagedCluster).Spec))

			for i, lp := range legacyPools {
				mpScope := &scope.ManagedMachinePoolScope{
					ManagedClusterScoper: legacyScope,
					Cluster:              legacyScope.Cluster,
					ControlPlane:         legacyCP,
					MachinePool:          lp.MachinePool,
					InfraMachinePool:     lp.InfraMachinePool,
				}
				legacyAPSpec := mpScope.AgentPoolSpec()
				legacyAPObj, err := legacyAPSpec.Parameters(ctx, nil)
				g.Expect(err).NotTo(HaveOccurred())
				if patcher, ok := legacyAPSpec.(aso.Patcher); ok {
					g.Expect(applyExtraPatches(legacyAPObj, patcher.ExtraPatches())).To(Succeed())
				}
				g.Expect(got.AgentPools[i].Spec).To(Equal(legacyAPObj.(*asocontainerservicev1.ManagedClustersAgentPool).Spec))
			}
		})
	}
}
