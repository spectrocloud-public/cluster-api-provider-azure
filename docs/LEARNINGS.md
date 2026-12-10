# cluster-api-provider-azure — Learnings

Captured patterns that future sessions should not have to re-learn.
Managed by `/capture-learnings` (spectro-guardrails) and the PCP agent pod.

## Recurring Pitfalls

- **Don't make `internal/webhooks` import a package that imports `azure/scope`** — `defaults.AzureManagedControlPlane` in `azure/converters/managed/defaults`. `azure/scope` tests import `internal/webhooks`, so the cycle shows only as `azure/scope [setup failed]` under `go test` while `go build ./...` stays green; put logic shared with the webhooks in a leaf package. (spectrocloud-public/cluster-api-provider-azure#209)

- **Don't pause ASO resources on a delete path via `ResourceReconciler.Pause` without filtering out absent ones** — `ResourceReconciler.Pause` in `controllers/resource_reconciler.go`. It SSA-applies spec.resources, which re-creates absent objects (orphans) and fails Forbidden in a terminating namespace, so the finalizer never drops. On delete paths pause only objects a `Get` still finds (or Get + merge-patch and skip NotFound, as `aso.PauseResource` does). (spectrocloud-public/cluster-api-provider-azure#209)
