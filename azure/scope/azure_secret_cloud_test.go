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

package scope

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	azureautorest "github.com/Azure/go-autorest/autorest/azure"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	azurepkg "sigs.k8s.io/cluster-api-provider-azure/azure"
)

const (
	// goldenDataHash is gomi's pinned cross-component vector for configMapDataHash.
	goldenDataHash = "f5eed016243fe8ad01e0f483fa7018ede25b4e10fa79aa0216816f1134822c6b"
	// emptyDataHash is the SHA-256 of the canonical empty payload "{}"; it fails if omitempty is dropped.
	emptyDataHash = "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
)

const (
	testNamespace    = "cluster-abc"
	testEnvName      = "PCP8000TrustedCloud"
	untrustedEnvName = "PCP8000PlantedCloud"
)

func testResourceManagerEndpoint(name string) string {
	return "https://management." + name + ".example/"
}

func testEnvironmentJSON(name string) string {
	return `{"name":"` + name + `","resourceManagerEndpoint":"` + testResourceManagerEndpoint(name) + `"}`
}

func testCertificatePEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "pcp-8000-test-ca"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func paletteConfigMap(t *testing.T, name, key, value string) *corev1.ConfigMap {
	t.Helper()
	data := map[string]string{key: value}
	h, err := configMapDataHash(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   testNamespace,
			Labels:      map[string]string{managedByLabel: paletteOwner},
			Annotations: map[string]string{dataHashAnnotation: h},
		},
		Data: data,
	}
}

func testConfigMaps(env, cert *corev1.ConfigMap) []runtime.Object {
	var objs []runtime.Object
	if env != nil {
		objs = append(objs, env)
	}
	if cert != nil {
		objs = append(objs, cert)
	}
	return objs
}

func TestConfigMapDataHash(t *testing.T) {
	tests := []struct {
		name       string
		data       map[string]string
		binaryData map[string][]byte
		want       string
	}{
		{
			name:       "golden vector with escaping and binary data",
			data:       map[string]string{"b": "x<y&z", "a": "apiVersion: v1"},
			binaryData: map[string][]byte{"bin": []byte("hello")},
			want:       goldenDataHash,
		},
		{name: "nil maps", want: emptyDataHash},
		{name: "empty maps", data: map[string]string{}, binaryData: map[string][]byte{}, want: emptyDataHash},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			got, err := configMapDataHash(tt.data, tt.binaryData)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(got).To(Equal(tt.want))
		})
	}
}

func TestInitializeAzureConfigForCluster_Trust(t *testing.T) {
	testCertPEM := testCertificatePEM(t)
	plantedCertPEM := testCertificatePEM(t)
	t.Cleanup(func() { resetAzureSecretCloudState(t) })
	validEnv := func() *corev1.ConfigMap {
		return paletteConfigMap(t, AzureEnvConfigMapName, AzureEnvConfigKey, testEnvironmentJSON(testEnvName))
	}
	validCert := func() *corev1.ConfigMap {
		return paletteConfigMap(t, AzureCertConfigMapName, AzureCertConfigKey, testCertPEM)
	}
	missingLabel := func() *corev1.ConfigMap {
		cm := validEnv()
		delete(cm.Labels, managedByLabel)
		return cm
	}
	wrongOwner := func() *corev1.ConfigMap {
		cm := validEnv()
		cm.Labels[managedByLabel] = "jet"
		return cm
	}
	missingHash := func() *corev1.ConfigMap {
		cm := validEnv()
		delete(cm.Annotations, dataHashAnnotation)
		return cm
	}
	tamperedEnv := func() *corev1.ConfigMap {
		cm := validEnv()
		cm.Data[AzureEnvConfigKey] = testEnvironmentJSON(untrustedEnvName)
		return cm
	}
	tamperedCert := func() *corev1.ConfigMap {
		cm := validCert()
		cm.Data[AzureCertConfigKey] = plantedCertPEM
		return cm
	}
	certWithoutMarker := func() *corev1.ConfigMap {
		cm := validCert()
		delete(cm.Annotations, dataHashAnnotation)
		return cm
	}
	certWrongOwner := func() *corev1.ConfigMap {
		cm := validCert()
		cm.Labels[managedByLabel] = "jet"
		return cm
	}

	tests := []struct {
		name              string
		env               *corev1.ConfigMap
		cert              *corev1.ConfigMap
		wantEnvApplied    bool
		wantCertApplied   bool
		wantErrorContains string
	}{
		{
			name:            "palette-owned ConfigMaps are accepted",
			env:             validEnv(),
			cert:            validCert(),
			wantEnvApplied:  true,
			wantCertApplied: true,
		},
		{
			name:            "no ConfigMaps falls back to defaults",
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "environment ConfigMap without owner label is ignored",
			env:             missingLabel(),
			cert:            validCert(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "environment ConfigMap owned by another component is ignored",
			env:             wrongOwner(),
			cert:            validCert(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "environment ConfigMap without data hash is ignored",
			env:             missingHash(),
			cert:            validCert(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "tampered environment data is ignored",
			env:             tamperedEnv(),
			cert:            validCert(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "certificate ConfigMap without palette marker is ignored, applying neither",
			env:             validEnv(),
			cert:            certWithoutMarker(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "certificate ConfigMap owned by another component is ignored, applying neither",
			env:             validEnv(),
			cert:            certWrongOwner(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:            "tampered certificate data is ignored, applying neither",
			env:             validEnv(),
			cert:            tamperedCert(),
			wantEnvApplied:  false,
			wantCertApplied: false,
		},
		{
			name:              "palette-owned environment without certificate reports the missing ConfigMap",
			env:               validEnv(),
			wantErrorContains: "certificate ConfigMap is missing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			resetAzureSecretCloudState(t)

			scheme := runtime.NewScheme()
			g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
			kubeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(testConfigMaps(tt.env, tt.cert)...).Build()

			err := InitializeAzureConfigForCluster(context.Background(), kubeClient, testNamespace, "")
			if tt.wantErrorContains != "" {
				g.Expect(err).To(HaveOccurred())
				g.Expect(err.Error()).To(ContainSubstring(tt.wantErrorContains))
			} else {
				g.Expect(err).NotTo(HaveOccurred())
			}

			env, envErr := azureautorest.EnvironmentFromName(testEnvName)
			g.Expect(envErr).NotTo(HaveOccurred())
			envApplied := env.ResourceManagerEndpoint == testResourceManagerEndpoint(testEnvName)
			g.Expect(envApplied).To(Equal(tt.wantEnvApplied), "environment applied")
			planted, plantedErr := azureautorest.EnvironmentFromName(untrustedEnvName)
			g.Expect(plantedErr).NotTo(HaveOccurred())
			g.Expect(planted.ResourceManagerEndpoint).To(BeEmpty(), "planted environment must never be registered")

			g.Expect(GetGlobalCertPool() != nil).To(Equal(tt.wantCertApplied), "certificate pool")
			if tt.wantCertApplied {
				g.Expect(string(azurepkg.AzSecretCertData)).To(Equal(testCertPEM))
			} else {
				g.Expect(azurepkg.AzSecretCertData).To(BeNil())
			}
		})
	}
}

func TestInitializeAzureConfigForCluster_RejectedCertKeepsInstalledPool(t *testing.T) {
	g := NewWithT(t)
	resetAzureSecretCloudState(t)

	presetCertPEM := testCertificatePEM(t)
	g.Expect(initializeGlobalTransportWithCertData([]byte(presetCertPEM))).To(Succeed())
	installed := GetGlobalCertPool()

	env := paletteConfigMap(t, AzureEnvConfigMapName, AzureEnvConfigKey, testEnvironmentJSON(testEnvName))
	cert := paletteConfigMap(t, AzureCertConfigMapName, AzureCertConfigKey, testCertificatePEM(t))
	cert.Labels[managedByLabel] = "jet"

	scheme := runtime.NewScheme()
	g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
	kubeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(env, cert).Build()

	g.Expect(InitializeAzureConfigForCluster(context.Background(), kubeClient, testNamespace, "")).To(Succeed())

	// The pool another namespace installed must survive a rejected ConfigMap here, and nothing else is applied.
	g.Expect(GetGlobalCertPool()).To(BeIdenticalTo(installed))
	g.Expect(string(azurepkg.AzSecretCertData)).To(Equal(presetCertPEM))
	envAfter, err := azureautorest.EnvironmentFromName(testEnvName)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(envAfter.ResourceManagerEndpoint).To(BeEmpty(), "environment must not be applied")
}

func TestInitializeAzureConfigForCluster_UnparseableCertLeavesStateUntouched(t *testing.T) {
	g := NewWithT(t)
	resetAzureSecretCloudState(t)

	presetCertPEM := testCertificatePEM(t)
	g.Expect(initializeGlobalTransportWithCertData([]byte(presetCertPEM))).To(Succeed())
	installed := GetGlobalCertPool()

	env := paletteConfigMap(t, AzureEnvConfigMapName, AzureEnvConfigKey, testEnvironmentJSON(testEnvName))
	cert := paletteConfigMap(t, AzureCertConfigMapName, AzureCertConfigKey, "this-is-not-a-pem-certificate")

	scheme := runtime.NewScheme()
	g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
	kubeClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(env, cert).Build()

	err := InitializeAzureConfigForCluster(context.Background(), kubeClient, testNamespace, "")
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("failed to append certificate to pool"))

	// A certificate that cannot be parsed is refused before the environment is registered or the pool replaced.
	g.Expect(GetGlobalCertPool()).To(BeIdenticalTo(installed))
	g.Expect(string(azurepkg.AzSecretCertData)).To(Equal(presetCertPEM))
	envAfter, envErr := azureautorest.EnvironmentFromName(testEnvName)
	g.Expect(envErr).NotTo(HaveOccurred())
	g.Expect(envAfter.ResourceManagerEndpoint).To(BeEmpty(), "environment must not be applied")
}

func resetAzureSecretCloudState(t *testing.T) {
	t.Helper()
	globalTransportMutex.Lock()
	defer globalTransportMutex.Unlock()
	globalCertPool = nil
	globalTransport = nil
	globalHTTPClient = nil
	azurepkg.AzSecretCertPool = nil
	azurepkg.AzSecretCertData = nil
	azurepkg.GlobalHTTPClient = nil
	// go-autorest cannot unregister an environment, so blank it; cases assert on its endpoint.
	azureEnvironmentMutex.Lock()
	defer azureEnvironmentMutex.Unlock()
	azureautorest.SetEnvironment(testEnvName, azureautorest.Environment{Name: testEnvName})
	azureautorest.SetEnvironment(untrustedEnvName, azureautorest.Environment{Name: untrustedEnvName})
}
