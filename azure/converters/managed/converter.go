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

// Package managed converts in-memory legacy AzureManagedControlPlane and AzureManagedMachinePool
// objects into the ASO objects that AzureASOManagedCluster, AzureASOManagedControlPlane and
// AzureASOManagedMachinePool embed in spec.resources. It reuses the legacy controllers' own
// defaulting, spec builders and patch logic, and needs no Kubernetes client or Azure credentials.
package managed

import (
	"context"
	"errors"
	"fmt"

	asocontainerservicev1 "github.com/Azure/azure-service-operator/v2/api/containerservice/v1api20250801"
	asonetworkv1 "github.com/Azure/azure-service-operator/v2/api/network/v1api20201101"
	asoresourcesv1 "github.com/Azure/azure-service-operator/v2/api/resources/v1api20200601"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	"sigs.k8s.io/cluster-api-provider-azure/azure"
	"sigs.k8s.io/cluster-api-provider-azure/azure/converters/managed/defaults"
	"sigs.k8s.io/cluster-api-provider-azure/azure/scope"
	"sigs.k8s.io/cluster-api-provider-azure/azure/services/aso"
)

// CredentialFromAnnotation names the Secret ASO authenticates with for a resource.
const CredentialFromAnnotation = "serviceoperator.azure.com/credential-from"

// ReconcilePolicyAnnotation is stamped on every emitted network object.
const (
	ReconcilePolicyAnnotation = "serviceoperator.azure.com/reconcile-policy"
	ReconcilePolicySkip       = "skip"
	ReconcilePolicyManage     = "manage"
)

var scheme = func() *runtime.Scheme {
	s := runtime.NewScheme()
	utilruntime.Must(asocontainerservicev1.AddToScheme(s))
	utilruntime.Must(asonetworkv1.AddToScheme(s))
	utilruntime.Must(asoresourcesv1.AddToScheme(s))
	return s
}()

// PoolInput pairs a legacy AzureManagedMachinePool with its CAPI MachinePool (Replicas, Version).
type PoolInput struct {
	InfraMachinePool *infrav1.AzureManagedMachinePool
	MachinePool      *clusterv1.MachinePool
}

// ConvertOptions configures the conversion.
type ConvertOptions struct {
	// Cluster is the owning CAPI Cluster (Name and ClusterNetwork CIDRs). Defaults to one named after the control plane.
	Cluster *clusterv1.Cluster
	// CredentialSecretName, if set, is stamped as serviceoperator.azure.com/credential-from on every emitted object.
	CredentialSecretName string
	// EmitNetworkResources emits the ResourceGroup(s), VirtualNetwork and Subnet the legacy controller creates.
	EmitNetworkResources bool
	// VNetReconcilePolicy is the reconcile-policy of the emitted VirtualNetwork and Subnet, required with
	// EmitNetworkResources: ReconcilePolicySkip for a user-brought VNet (ASO never creates or deletes it),
	// ReconcilePolicyManage for one CAPZ creates (dynamic VNet; ASO creates it and deletes it with the cluster).
	// Only the caller knows which; the converter cannot tell once defaulting has run. Legacy adopts any
	// network object missing in Azure, so do not key on "VNet name empty" alone: pass skip only for a VNet
	// that exists in Azure. ResourceGroups are always skip, so they must already exist.
	VNetReconcilePolicy string
	// ResourceManagerEndpoint is the ARM endpoint of the cluster's cloud. The legacy scope uses it, together with
	// spec.azureEnvironment == AzureUSSecretCloud, to normalize the region of the network objects.
	ResourceManagerEndpoint string
	// ExistingManagedCluster is the live ASO ManagedCluster, if any, so Parameters() keeps live state (migration).
	ExistingManagedCluster genruntime.MetaObject
	// ExistingAgentPools are the live ASO agent pools keyed by AzureManagedMachinePool name (migration).
	ExistingAgentPools map[string]genruntime.MetaObject
}

// ConvertedCluster holds the ASO objects built from the legacy inputs. Every object has apiVersion, kind,
// name, namespace and (if requested) the credential annotation set, so it can be embedded as-is in an
// AzureASOManaged* spec.resources entry (runtime.RawExtension{Object: obj}).
type ConvertedCluster struct {
	// ManagedCluster goes in AzureASOManagedControlPlane.spec.resources.
	ManagedCluster *asocontainerservicev1.ManagedCluster
	// AgentPools has one entry per input pool, in input order; each goes in its AzureASOManagedMachinePool.
	AgentPools []*asocontainerservicev1.ManagedClustersAgentPool
	// ResourceGroups, VirtualNetwork and Subnet go in AzureASOManagedCluster.spec.resources (EmitNetworkResources
	// only). ResourceGroups carry reconcile-policy: skip; VirtualNetwork and Subnet carry opts.VNetReconcilePolicy.
	ResourceGroups []*asoresourcesv1.ResourceGroup
	VirtualNetwork *asonetworkv1.VirtualNetwork
	Subnet         *asonetworkv1.VirtualNetworksSubnet
}

// Convert defaults copies of the legacy objects and builds the ASO objects the legacy controllers would send to
// ASO for them. Output is pinned to ASO containerservice v1api20250801; a control plane with
// spec.enablePreviewFeatures is rejected because the legacy path would emit the preview API version.
func Convert(ctx context.Context, legacyCP *infrav1.AzureManagedControlPlane, legacyPools []PoolInput, opts ConvertOptions) (*ConvertedCluster, error) {
	if legacyCP == nil {
		return nil, errors.New("legacyCP must not be nil")
	}
	if ptr.Deref(legacyCP.Spec.EnablePreviewFeatures, false) {
		return nil, errors.New("spec.enablePreviewFeatures is not supported: converter output is pinned to containerservice v1api20250801")
	}
	if k := legacyCP.Spec.SSHPublicKey; k != nil && *k == "" {
		// The webhook generates (and persists) a random key once at admission; here it would change on every
		// call. Pass the persisted key, or nil for no linuxProfile.
		return nil, errors.New("spec.sshPublicKey must not be empty: pass the persisted key, or nil to omit linuxProfile")
	}
	cluster := opts.Cluster
	if cluster == nil {
		cluster = &clusterv1.Cluster{}
		cluster.Name = legacyCP.Name
		cluster.Namespace = legacyCP.Namespace
	}

	cp := legacyCP.DeepCopy()
	if err := defaults.AzureManagedControlPlane(logr.Discard(), cp); err != nil {
		return nil, fmt.Errorf("defaulting AzureManagedControlPlane: %w", err)
	}

	pools := make([]scope.ManagedMachinePool, 0, len(legacyPools))
	for _, p := range legacyPools {
		if p.InfraMachinePool == nil {
			return nil, errors.New("PoolInput.InfraMachinePool must not be nil")
		}
		ammp := p.InfraMachinePool.DeepCopy()
		defaults.AzureManagedMachinePool(ammp)
		mp := &clusterv1.MachinePool{}
		if p.MachinePool != nil {
			mp = p.MachinePool.DeepCopy()
		} else {
			mp.Name, mp.Namespace = ammp.Name, ammp.Namespace
		}
		pools = append(pools, scope.ManagedMachinePool{InfraMachinePool: ammp, MachinePool: mp})
	}

	cpScope := scope.NewStaticManagedControlPlaneScope(cluster.DeepCopy(), cp, pools, true)
	cpScope.AzureClients.ResourceManagerEndpoint = opts.ResourceManagerEndpoint

	mcSpec := cpScope.ManagedClusterSpec()
	mc, err := build(ctx, mcSpec, opts.ExistingManagedCluster, cp.Namespace, opts.CredentialSecretName)
	if err != nil {
		return nil, fmt.Errorf("building ManagedCluster: %w", err)
	}
	// Parameters() drops agentPoolProfiles once the live object reports them (agent pools are reconciled
	// separately after creation). An AzureASOManagedControlPlane PUT without them blocks readiness, so keep
	// the creation-time profiles.
	if opts.ExistingManagedCluster != nil {
		fresh, err := build(ctx, mcSpec, nil, cp.Namespace, opts.CredentialSecretName)
		if err != nil {
			return nil, fmt.Errorf("building ManagedCluster agent pool profiles: %w", err)
		}
		mc.(*asocontainerservicev1.ManagedCluster).Spec.AgentPoolProfiles = fresh.(*asocontainerservicev1.ManagedCluster).Spec.AgentPoolProfiles
	}

	out := &ConvertedCluster{ManagedCluster: mc.(*asocontainerservicev1.ManagedCluster)}

	for _, p := range pools {
		mpScope := &scope.ManagedMachinePoolScope{
			ManagedClusterScoper: cpScope,
			Cluster:              cpScope.Cluster,
			ControlPlane:         cp,
			MachinePool:          p.MachinePool,
			InfraMachinePool:     p.InfraMachinePool,
		}
		ap, err := build(ctx, mpScope.AgentPoolSpec(), opts.ExistingAgentPools[p.InfraMachinePool.Name], cp.Namespace, opts.CredentialSecretName)
		if err != nil {
			return nil, fmt.Errorf("building agent pool %q: %w", p.InfraMachinePool.Name, err)
		}
		out.AgentPools = append(out.AgentPools, ap.(*asocontainerservicev1.ManagedClustersAgentPool))
	}

	if !opts.EmitNetworkResources {
		return out, nil
	}
	if p := opts.VNetReconcilePolicy; p != ReconcilePolicySkip && p != ReconcilePolicyManage {
		return nil, fmt.Errorf("VNetReconcilePolicy must be %q or %q with EmitNetworkResources, got %q", ReconcilePolicySkip, ReconcilePolicyManage, p)
	}
	for _, s := range cpScope.GroupSpecs() {
		rg, err := build(ctx, s, nil, cp.Namespace, opts.CredentialSecretName)
		if err != nil {
			return nil, fmt.Errorf("building ResourceGroup: %w", err)
		}
		out.ResourceGroups = append(out.ResourceGroups, rg)
	}
	if out.VirtualNetwork, err = build(ctx, cpScope.VNetSpec(), nil, cp.Namespace, opts.CredentialSecretName); err != nil {
		return nil, fmt.Errorf("building VirtualNetwork: %w", err)
	}
	if out.Subnet, err = build(ctx, cpScope.SubnetSpecs()[0], nil, cp.Namespace, opts.CredentialSecretName); err != nil {
		return nil, fmt.Errorf("building Subnet: %w", err)
	}
	// The legacy reconciler only lets ASO manage (and so delete) these when Azure reports them missing or
	// they carry the CAPZ owned tag; the converter cannot check either. Palette AKS resource groups are
	// pre-existing, so skip. The VNet is pre-existing or CAPZ-created depending on the cluster: caller decides.
	for _, rg := range out.ResourceGroups {
		setAnnotation(rg, ReconcilePolicyAnnotation, ReconcilePolicySkip)
	}
	setAnnotation(out.VirtualNetwork, ReconcilePolicyAnnotation, opts.VNetReconcilePolicy)
	setAnnotation(out.Subnet, ReconcilePolicyAnnotation, opts.VNetReconcilePolicy)
	return out, nil
}

// build runs Parameters() and the legacy ASO reconciler's patch step, then sets what embedding needs.
func build[T genruntime.MetaObject](ctx context.Context, spec azure.ASOResourceSpecGetter[T], existing T, namespace, secret string) (T, error) {
	var zero T
	obj, err := aso.PatchedParameters(ctx, scheme, spec, existing)
	if err != nil {
		return zero, err
	}
	gvks, _, err := scheme.ObjectKinds(obj)
	if err != nil {
		return zero, err
	}
	obj.GetObjectKind().SetGroupVersionKind(gvks[0])
	obj.SetName(spec.ResourceRef().GetName())
	obj.SetNamespace(namespace)
	if secret != "" {
		setAnnotation(obj, CredentialFromAnnotation, secret)
	}
	return obj, nil
}

func setAnnotation(obj genruntime.MetaObject, key, value string) {
	anns := obj.GetAnnotations()
	if anns == nil {
		anns = map[string]string{}
	}
	anns[key] = value
	obj.SetAnnotations(anns)
}
