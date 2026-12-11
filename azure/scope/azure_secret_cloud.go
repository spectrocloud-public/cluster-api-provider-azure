package scope

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/go-autorest/autorest/azure"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"
	azurepkg "sigs.k8s.io/cluster-api-provider-azure/azure"
	"sigs.k8s.io/cluster-api-provider-azure/util/tele"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// ConfigMap names for Azure secret cloud configuration
	AzureEnvConfigMapName  = "azure-capz-env-config"
	AzureCertConfigMapName = "azure-capz-cert-config"

	// ConfigMap keys
	AzureEnvConfigKey  = "azure-capz-env.json"
	AzureCertConfigKey = "azure-ca.crt"

	// Palette's ownership marker, from gomi's configmap package (private, so it cannot be imported here).
	managedByLabel     = "app.kubernetes.io/managed-by"
	dataHashAnnotation = "spectrocloud.com/data-sha256"
	paletteOwner       = "palette"
)

var (
	// Global certificate pool for custom Azure environments
	globalCertPool *x509.CertPool
	// Global HTTP transport for custom Azure environments
	globalTransport *http.Transport
	// Global HTTP client for custom Azure environments
	globalHTTPClient *http.Client
	// Mutex to protect concurrent access to global transport resources
	globalTransportMutex sync.RWMutex
	// Mutex to protect concurrent access to Azure environment map
	azureEnvironmentMutex sync.Mutex
)

func init() {
	_, log, done := tele.StartSpanWithLogger(context.Background(), "scope.AzureScope.init")
	defer done()

	log.Info("Azure secret cloud init completed - ConfigMap initialization will be performed during controller setup")
}

// InitializeAzureConfigForCluster initializes Azure environment and certificates from ConfigMaps
// in the specified cluster namespace
func InitializeAzureConfigForCluster(ctx context.Context, kubeClient client.Client, namespace, azureEnvironment string) error {
	_, log, done := tele.StartSpanWithLogger(ctx, "scope.InitializeAzureConfigForCluster")
	defer done()

	log.Info("Initializing Azure config for cluster", "namespace", namespace, "azureEnvironment", azureEnvironment)

	// Try to read environment ConfigMap from cluster namespace
	envConfigMap := &corev1.ConfigMap{}
	envKey := client.ObjectKey{Namespace: namespace, Name: AzureEnvConfigMapName}

	if err := kubeClient.Get(ctx, envKey, envConfigMap); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("Azure environment ConfigMap not found in cluster namespace, using default configuration", "namespace", namespace)
			return nil // No custom config, use defaults
		}
		return errors.Wrap(err, "failed to read Azure environment ConfigMap from cluster namespace")
	}

	// Read and verify both ConfigMaps before touching process-wide state, so a rejected or missing
	// certificate cannot leave the environment registered without its CA (PCP-8000).
	certConfigMap := &corev1.ConfigMap{}
	certKey := client.ObjectKey{Namespace: namespace, Name: AzureCertConfigMapName}
	if err := kubeClient.Get(ctx, certKey, certConfigMap); err != nil {
		if apierrors.IsNotFound(err) {
			return errors.New("Azure environment ConfigMap found but certificate ConfigMap is missing - custom Azure environments require certificates")
		}
		return errors.Wrap(err, "failed to read Azure certificate ConfigMap from cluster namespace")
	}

	// The environment and CA are process-wide, so a ConfigMap palette did not write must not change them
	// for every cluster this controller manages.
	if err := verifyPaletteOwned(envConfigMap); err != nil {
		// logr has no warning level; the repo logs non-fatal warnings as an Info line prefixed "WARNING:".
		log.Info("WARNING: Rejected Azure environment ConfigMap that palette does not own; keeping the current environment",
			"namespace", namespace, "name", AzureEnvConfigMapName, "reason", err.Error())
		return nil
	}
	if err := verifyPaletteOwned(certConfigMap); err != nil {
		// Keep the current trust pool rather than resetting to the system pool: a reset would let a
		// rejected ConfigMap in one namespace drop a CA another namespace's clusters depend on.
		log.Info("WARNING: Rejected Azure certificate ConfigMap that palette does not own; keeping the current trust pool",
			"namespace", namespace, "name", AzureCertConfigMapName, "reason", err.Error())
		return nil
	}

	// ConfigMap found, process environment JSON
	envJSON, hasEnvJSON := envConfigMap.Data[AzureEnvConfigKey]
	if !hasEnvJSON || envJSON == "" {
		return errors.New("Azure environment ConfigMap found but JSON data is missing")
	}

	// Certificate ConfigMap found, process certificate data
	certPEM, hasCertPEM := certConfigMap.Data[AzureCertConfigKey]
	if !hasCertPEM || certPEM == "" {
		return errors.New("Azure certificate ConfigMap found but certificate data is missing")
	}

	// Build the transport first: a certificate that cannot be parsed must fail before the environment is
	// registered, or the cluster is left pointing at an endpoint with no CA.
	certData := []byte(certPEM)
	transport, pool, httpClient, err := buildTransportWithCertData(certData)
	if err != nil {
		return errors.Wrap(err, "failed to initialize global transport with certificate")
	}

	log.Info("Processing Azure environment JSON from cluster ConfigMap")
	if err := processAzureEnvironmentJSON(envJSON); err != nil {
		return errors.Wrap(err, "failed to process Azure environment JSON")
	}

	log.Info("Successfully loaded certificate from cluster ConfigMap", "bytes", len(certData))
	globalTransportMutex.Lock()
	installGlobalTransportLocked(transport, pool, httpClient, certData)
	globalTransportMutex.Unlock()

	log.Info("Azure config initialization completed successfully for cluster", "namespace", namespace)
	return nil
}

// verifyPaletteOwned returns an error unless cm carries palette's managed-by label and a data hash that
// matches its contents. The hash is unkeyed: it rejects unmarked and edited objects, not a writer that
// recomputes it.
func verifyPaletteOwned(cm *corev1.ConfigMap) error {
	if owner := cm.Labels[managedByLabel]; owner != paletteOwner {
		return errors.Errorf("label %s=%q, expected %q", managedByLabel, owner, paletteOwner)
	}
	want, ok := cm.Annotations[dataHashAnnotation]
	if !ok {
		return errors.Errorf("annotation %s is missing", dataHashAnnotation)
	}
	got, err := configMapDataHash(cm.Data, cm.BinaryData)
	if err != nil {
		return errors.Wrap(err, "failed to compute ConfigMap data hash")
	}
	if got != want {
		return errors.Errorf("annotation %s does not match the data", dataHashAnnotation)
	}
	return nil
}

// configMapDataHashPayload is the canonical form that is hashed; json.Marshal sorts map keys.
type configMapDataHashPayload struct {
	Data       map[string]string `json:"data,omitempty"`
	BinaryData map[string][]byte `json:"binaryData,omitempty"`
}

// configMapDataHash must return the same lowercase-hex SHA-256 as gomi's configmap.DataHash, which palette
// stamps; the golden vector in the test pins it.
func configMapDataHash(data map[string]string, binaryData map[string][]byte) (string, error) {
	b, err := json.Marshal(configMapDataHashPayload{Data: data, BinaryData: binaryData})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// processAzureEnvironmentJSON processes the Azure environment JSON configuration
func processAzureEnvironmentJSON(envJSON string) error {
	// Create a temporary file for azure.EnvironmentFromFile to read
	tmpFile, err := os.CreateTemp("", "azure-env-*.json")
	if err != nil {
		return errors.Wrap(err, "failed to create temporary file for Azure environment")
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	// Write JSON content to temporary file
	if _, err := tmpFile.WriteString(envJSON); err != nil {
		return errors.Wrap(err, "failed to write Azure environment JSON to temporary file")
	}

	// Parse Azure environment from file
	env, err := azure.EnvironmentFromFile(tmpFile.Name())
	if err != nil {
		return errors.Wrap(err, "failed to parse Azure environment JSON")
	}

	//Protect concurrent access to Azure environment map
	azureEnvironmentMutex.Lock()
	azure.SetEnvironment(env.Name, env)
	azureEnvironmentMutex.Unlock()

	fmt.Printf("CAPZ: Loaded Azure environment: %s\n", env.Name)
	return nil
}

// initializeDefaultTransport initializes the default transport for public clouds
func initializeDefaultTransport() error {
	return initializeGlobalTransportWithCertData(nil)
}

// initializeGlobalTransportWithCertData initializes the global transport with provided certificate data
// This is called during init() when certificate files are found in the environment folder
func initializeGlobalTransportWithCertData(certData []byte) error {
	transport, pool, httpClient, err := buildTransportWithCertData(certData)
	if err != nil {
		return err
	}
	globalTransportMutex.Lock()
	defer globalTransportMutex.Unlock()
	installGlobalTransportLocked(transport, pool, httpClient, certData)
	return nil
}

// buildTransportWithCertData builds a transport and client for certData without touching process-wide
// state, so a certificate that cannot be appended fails before anything is installed.
func buildTransportWithCertData(certData []byte) (*http.Transport, *x509.CertPool, *http.Client, error) {
	if len(certData) == 0 {
		// No custom certificate, use system defaults
		transport := &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		return transport, nil, &http.Client{Transport: transport, Timeout: 60 * time.Second}, nil
	}

	// Create certificate pool with custom certificate
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if ok := pool.AppendCertsFromPEM(certData); !ok {
		return nil, nil, nil, errors.New("failed to append certificate to pool")
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			RootCAs:            pool,
			InsecureSkipVerify: false,
		},
		Proxy:                 http.ProxyFromEnvironment,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return transport, pool, &http.Client{Transport: transport, Timeout: 60 * time.Second}, nil
}

// installGlobalTransportLocked installs an already-built transport; the caller holds globalTransportMutex.
func installGlobalTransportLocked(transport *http.Transport, pool *x509.CertPool, httpClient *http.Client, certData []byte) {
	globalCertPool = pool
	globalTransport = transport
	globalHTTPClient = httpClient
	azurepkg.GlobalHTTPClient = httpClient
	if len(certData) > 0 {
		// Store in azure package globals for backward compatibility
		azurepkg.AzSecretCertPool = pool
		azurepkg.AzSecretCertData = certData
	}
}

// GetGlobalCertPool returns the global certificate pool for custom Azure environments
func GetGlobalCertPool() *x509.CertPool {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()
	return globalCertPool
}

// GetGlobalTransport returns the global HTTP transport for custom Azure environments
func GetGlobalTransport() *http.Transport {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()
	return globalTransport
}

// GetGlobalHTTPClient returns the global HTTP client for custom Azure environments
func GetGlobalHTTPClient() *http.Client {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()
	return globalHTTPClient
}

// ConfigureAzureClientOptions configures Azure SDK client options with global transport
func ConfigureAzureClientOptions(opts *azcore.ClientOptions) {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()

	if globalHTTPClient != nil {
		opts.Transport = globalHTTPClient
	}
}

// ConfigureARMClientOptions configures ARM client options with global transport
func ConfigureARMClientOptions(opts *arm.ClientOptions) {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()

	if globalHTTPClient != nil {
		opts.ClientOptions.Transport = globalHTTPClient
	}
}

// ConfigureAzIdentityOptions configures Azure Identity options with global transport
func ConfigureAzIdentityOptions(opts *azcore.ClientOptions) {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()

	if globalHTTPClient != nil {
		opts.Transport = globalHTTPClient
	}
}

// ConfigureRestConfig configures Kubernetes REST config with global transport
func ConfigureRestConfig(config *rest.Config) {
	globalTransportMutex.RLock()
	defer globalTransportMutex.RUnlock()

	if globalTransport != nil {
		config.Transport = globalTransport
	}
}
