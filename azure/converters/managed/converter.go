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

// Package managed provides an exported, client-free converter from legacy
// AzureManagedControlPlane and AzureManagedMachinePool objects into ASO
// ManagedCluster, ManagedClustersAgentPool, and network resources.
package managed

import (
	"context"
	"encoding/json"
	"fmt"

	asocontainerservicev1 "github.com/Azure/azure-service-operator/v2/api/containerservice/v1api20250801"
	asonetworkv1 "github.com/Azure/azure-service-operator/v2/api/network/v1api20201101"
	asoresourcesv1 "github.com/Azure/azure-service-operator/v2/api/resources/v1api20200601"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	jsonpatch "github.com/evanphx/json-patch/v5"
	"github.com/go-logr/logr"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	"sigs.k8s.io/cluster-api-provider-azure/azure/scope"
	"sigs.k8s.io/cluster-api-provider-azure/azure/services/aso"
	apiinternal "sigs.k8s.io/cluster-api-provider-azure/internal/api/v1beta1"
)

const credentialFromAnnotation = "serviceoperator.azure.com/credential-from"

// PoolInput pairs a legacy AzureManagedMachinePool with its CAPI MachinePool
// (used for Replicas and Version).
type PoolInput struct {
	InfraMachinePool *infrav1.AzureManagedMachinePool
	MachinePool      *clusterv1.MachinePool
}

// ConvertOptions configures the conversion output.
type ConvertOptions struct {
	// Cluster is the owning CAPI Cluster (used for Name and ClusterNetwork CIDRs).
	Cluster *clusterv1.Cluster
	// CredentialSecretName, if set, is stamped as serviceoperator.azure.com/credential-from on every emitted ASO object.
	CredentialSecretName string
	// EmitNetworkResources controls whether ResourceGroup, VirtualNetwork, and Subnet ASO objects are emitted.
	EmitNetworkResources bool
	// ExistingManagedCluster is optionally passed during migration so Parameters() preserves live state.
	ExistingManagedCluster genruntime.MetaObject
	// ExistingAgentPools is optionally keyed by AzureManagedMachinePool.Name so Parameters() preserves live state (e.g. autoscaled Count).
	ExistingAgentPools map[string]genruntime.MetaObject
}

// ConvertedCluster holds the ASO resources produced from legacy AzureManaged* inputs.
type ConvertedCluster struct {
	ManagedCluster *asocontainerservicev1.ManagedCluster
	AgentPools     []*asocontainerservicev1.ManagedClustersAgentPool
	ResourceGroup  *asoresourcesv1.ResourceGroup
	VirtualNetwork *asonetworkv1.VirtualNetwork
	Subnet         *asonetworkv1.VirtualNetworksSubnet
}

// DefaultAzureManagedControlPlane applies the legacy AzureManagedControlPlane webhook defaults.
func DefaultAzureManagedControlPlane(log logr.Logger, m *infrav1.AzureManagedControlPlane) error {
	m.Spec.Version = apiinternal.NormalizeVersion(m.Spec.Version)
	m.Spec.SKU = apiinternal.DefaultSku(log, m.Spec.SKU)
	m.Spec.FleetsMember = apiinternal.DefaultFleetsMember(m.Spec.FleetsMember, m.Labels)

	if err := apiinternal.SetDefaultAzureManagedControlPlaneSSHPublicKey(m); err != nil {
		return fmt.Errorf("setting default SSH public key: %w", err)
	}

	apiinternal.SetDefaultAzureManagedControlPlaneResourceGroupName(m)
	apiinternal.SetDefaultAzureManagedControlPlaneNodeResourceGroupName(m)
	apiinternal.SetDefaultAzureManagedControlPlaneVirtualNetwork(m)
	apiinternal.SetDefaultAzureManagedControlPlaneSubnet(m)
	apiinternal.SetDefaultAzureManagedControlPlaneOIDCIssuerProfile(m)
	apiinternal.SetDefaultAzureManagedControlPlaneDNSPrefix(m)
	apiinternal.SetDefaultAzureManagedControlPlaneAKSExtensions(m)
	return nil
}

// DefaultAzureManagedMachinePool applies the legacy AzureManagedMachinePool webhook defaults.
func DefaultAzureManagedMachinePool(m *infrav1.AzureManagedMachinePool) {
	if m.Labels == nil {
		m.Labels = make(map[string]string)
	}
	m.Labels[infrav1.LabelAgentPoolMode] = m.Spec.Mode

	if m.Spec.Name == nil || *m.Spec.Name == "" {
		m.Spec.Name = &m.Name
	}
	if m.Spec.OSType == nil {
		m.Spec.OSType = ptr.To(infrav1.DefaultOSType)
	}
}

// Convert converts in-memory legacy AzureManagedControlPlane and AzureManagedMachinePool
// objects into ASO objects without requiring a Kubernetes client or Azure credentials.
func Convert(ctx context.Context, legacyCP *infrav1.AzureManagedControlPlane, legacyPools []PoolInput, opts ConvertOptions) (*ConvertedCluster, error) {
	if legacyCP == nil {
		return nil, fmt.Errorf("legacyCP must not be nil")
	}
	cluster := opts.Cluster
	if cluster == nil {
		cluster = &clusterv1.Cluster{}
		cluster.Name = legacyCP.Name
		cluster.Namespace = legacyCP.Namespace
	}

	cp := legacyCP.DeepCopy()
	if err := DefaultAzureManagedControlPlane(logr.Discard(), cp); err != nil {
		return nil, err
	}

	scopePools := make([]scope.ManagedMachinePool, 0, len(legacyPools))
	for _, p := range legacyPools {
		ammp := p.InfraMachinePool.DeepCopy()
		DefaultAzureManagedMachinePool(ammp)
		mp := p.MachinePool
		if mp == nil {
			mp = &clusterv1.MachinePool{}
			mp.Name = ammp.Name
			mp.Namespace = ammp.Namespace
		}
		scopePools = append(scopePools, scope.ManagedMachinePool{
			InfraMachinePool: ammp,
			MachinePool:      mp.DeepCopy(),
		})
	}

	cpScope := scope.NewStaticManagedControlPlaneScope(cluster.DeepCopy(), cp, scopePools, true)

	mcSpec := cpScope.ManagedClusterSpec()
	mcObj, err := mcSpec.Parameters(ctx, opts.ExistingManagedCluster)
	if err != nil {
		return nil, fmt.Errorf("building ManagedCluster parameters: %w", err)
	}
	if patcher, ok := mcSpec.(aso.Patcher); ok {
		if err := applyExtraPatches(mcObj, patcher.ExtraPatches()); err != nil {
			return nil, fmt.Errorf("applying ManagedCluster patches: %w", err)
		}
	}
	mc, ok := mcObj.(*asocontainerservicev1.ManagedCluster)
	if !ok {
		return nil, fmt.Errorf("unexpected ManagedCluster type %T", mcObj)
	}
	mc.Name = mcSpec.ResourceRef().GetName()
	mc.Namespace = cp.Namespace
	stampCredentialFrom(mc, opts.CredentialSecretName)

	result := &ConvertedCluster{
		ManagedCluster: mc,
		AgentPools:     make([]*asocontainerservicev1.ManagedClustersAgentPool, 0, len(scopePools)),
	}

	for _, p := range scopePools {
		mpScope := &scope.ManagedMachinePoolScope{
			ManagedClusterScoper: cpScope,
			Cluster:              cpScope.Cluster,
			ControlPlane:         cp,
			MachinePool:          p.MachinePool,
			InfraMachinePool:     p.InfraMachinePool,
		}
		apSpec := mpScope.AgentPoolSpec()
		var existingAP genruntime.MetaObject
		if opts.ExistingAgentPools != nil {
			existingAP = opts.ExistingAgentPools[p.InfraMachinePool.Name]
		}
		apObj, err := apSpec.Parameters(ctx, existingAP)
		if err != nil {
			return nil, fmt.Errorf("building AgentPool %q parameters: %w", p.InfraMachinePool.Name, err)
		}
		if patcher, ok := apSpec.(aso.Patcher); ok {
			if err := applyExtraPatches(apObj, patcher.ExtraPatches()); err != nil {
				return nil, fmt.Errorf("applying AgentPool %q patches: %w", p.InfraMachinePool.Name, err)
			}
		}
		ap, ok := apObj.(*asocontainerservicev1.ManagedClustersAgentPool)
		if !ok {
			return nil, fmt.Errorf("unexpected AgentPool type %T", apObj)
		}
		ap.Name = apSpec.ResourceRef().GetName()
		ap.Namespace = cp.Namespace
		stampCredentialFrom(ap, opts.CredentialSecretName)
		result.AgentPools = append(result.AgentPools, ap)
	}

	if opts.EmitNetworkResources {
		for _, rgSpec := range cpScope.GroupSpecs() {
			rg, err := rgSpec.Parameters(ctx, nil)
			if err != nil {
				return nil, fmt.Errorf("building ResourceGroup parameters: %w", err)
			}
			rg.Name = rgSpec.ResourceRef().GetName()
			rg.Namespace = cp.Namespace
			stampCredentialFrom(rg, opts.CredentialSecretName)
			result.ResourceGroup = rg
		}
		if vnetSpec := cpScope.VNetSpec(); vnetSpec != nil {
			vnet, err := vnetSpec.Parameters(ctx, nil)
			if err != nil {
				return nil, fmt.Errorf("building VirtualNetwork parameters: %w", err)
			}
			vnet.Name = vnetSpec.ResourceRef().GetName()
			vnet.Namespace = cp.Namespace
			stampCredentialFrom(vnet, opts.CredentialSecretName)
			result.VirtualNetwork = vnet
		}
		for _, subnetSpec := range cpScope.SubnetSpecs() {
			subnet, err := subnetSpec.Parameters(ctx, nil)
			if err != nil {
				return nil, fmt.Errorf("building Subnet parameters: %w", err)
			}
			subnet.Name = subnetSpec.ResourceRef().GetName()
			subnet.Namespace = cp.Namespace
			stampCredentialFrom(subnet, opts.CredentialSecretName)
			result.Subnet = subnet
		}
	}

	return result, nil
}

func applyExtraPatches(obj any, patches []string) error {
	if len(patches) == 0 {
		return nil
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	for i, p := range patches {
		data, err = jsonpatch.MergePatch(data, []byte(p))
		if err != nil {
			return fmt.Errorf("patch %d: %w", i, err)
		}
	}
	return json.Unmarshal(data, obj)
}

func stampCredentialFrom(obj genruntime.MetaObject, secretName string) {
	if secretName == "" {
		return
	}
	anns := obj.GetAnnotations()
	if anns == nil {
		anns = map[string]string{}
	}
	anns[credentialFromAnnotation] = secretName
	obj.SetAnnotations(anns)
}
