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

// Package defaults holds the legacy AzureManagedControlPlane and AzureManagedMachinePool webhook defaults as
// plain functions, so the admission webhooks and the managed converter apply exactly the same defaults.
package defaults

import (
	"github.com/go-logr/logr"
	"k8s.io/utils/ptr"

	infrav1 "sigs.k8s.io/cluster-api-provider-azure/api/v1beta1"
	apiinternal "sigs.k8s.io/cluster-api-provider-azure/internal/api/v1beta1"
)

// AzureManagedControlPlane applies the AzureManagedControlPlane webhook defaults. All defaults are
// applied even if generating the SSH key fails; that error is returned at the end.
func AzureManagedControlPlane(log logr.Logger, m *infrav1.AzureManagedControlPlane) error {
	m.Spec.Version = apiinternal.NormalizeVersion(m.Spec.Version)
	m.Spec.SKU = apiinternal.DefaultSku(log, m.Spec.SKU)
	m.Spec.FleetsMember = apiinternal.DefaultFleetsMember(m.Spec.FleetsMember, m.Labels)

	sshErr := apiinternal.SetDefaultAzureManagedControlPlaneSSHPublicKey(m)

	apiinternal.SetDefaultAzureManagedControlPlaneResourceGroupName(m)
	apiinternal.SetDefaultAzureManagedControlPlaneNodeResourceGroupName(m)
	apiinternal.SetDefaultAzureManagedControlPlaneVirtualNetwork(m)
	apiinternal.SetDefaultAzureManagedControlPlaneSubnet(m)
	apiinternal.SetDefaultAzureManagedControlPlaneOIDCIssuerProfile(m)
	apiinternal.SetDefaultAzureManagedControlPlaneDNSPrefix(m)
	apiinternal.SetDefaultAzureManagedControlPlaneAKSExtensions(m)

	return sshErr
}

// AzureManagedMachinePool applies the AzureManagedMachinePool webhook defaults.
func AzureManagedMachinePool(m *infrav1.AzureManagedMachinePool) {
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
