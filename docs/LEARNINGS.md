# cluster-api-provider-azure — Learnings

Captured patterns that future sessions should not have to re-learn.
Managed by `/capture-learnings` (spectro-guardrails) and the PCP agent pod.

## Recurring Pitfalls

- **Don't make `internal/webhooks` import a package that imports `azure/scope`** — `defaults.AzureManagedControlPlane` in `azure/converters/managed/defaults`. `azure/scope` tests import `internal/webhooks`, so the cycle shows only as `azure/scope [setup failed]` under `go test` while `go build ./...` stays green; put logic shared with the webhooks in a leaf package. (spectrocloud-public/cluster-api-provider-azure#209)

