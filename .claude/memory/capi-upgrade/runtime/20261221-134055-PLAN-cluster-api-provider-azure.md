# CAPI reconcile — cluster-api-provider-azure — 2026-12-21 — mode=plan

| field | value |
|--|--|
| source S | `origin/spectro-master` @ 50730dec |
| target T | `v1.29.0` @ ac4de287 |
| fork-point F | 19ff8216 |
| upstream U | upstream/main |
| CAPI | v1.13.3 -> v1.15.1 · go 1.26.0 · contract v1beta1 · axis 1(version-bump) · n-3 PASS(gap=2) |
| new branch | `spectro-v1.29.0-master` |
| engine hash | a0585e3f5714ec09e54d560657fff58a |
| ⚠ merges in F..S (evil-merge check) | 50730dec26416b5912a2f47aa4426f6e8a1fd4a0 c418e668488c485cebe44822048332d9d87b1cb2 ca0b18f8214c58e8f4489aa5ffc08cf5387949c3 06733c9c9cb5dccb062ad1f1980210959d63b51d 8593fc36f179ea4a1d0e1260bd6a73a27461113c 6ff8fe608cba960509faafdf8a9b90c3712f1ecd 60e01165fa5ff9a9a71836c7c6c2a416c9b70f56  |

## ⚠️ Regression Watch
40 parity-review candidate(s) — reviewer/human must confirm the target covers the fork's behavior; set risk L/M/H. **High risk blocks auto-progression and requires explicit human sign-off.**

| sha | decision | files (parity-check) | risk | confirm |
|--|--|--|--|--|
| `7a79d3dd` | PICK-VERIFY | main.go  | Med | yes |
| `0582aa4a` | MIXED | config/crd/bases/infrastructure.cluster.x-k8s.io_azurecluste | Low | yes |
| `2d521884` | PICK-VERIFY | azure/defaults.go azure/scope/cluster.go  | Low | yes |
| `faf275a6` | PICK-VERIFY | internal/webhooks/azuremanagedcontrolplane_validation.go  | REVIEW | yes |
| `5c0d5068` | MIXED | api/v1beta1/azuremanagedcontrolplane_types.go azure/scope/ma | Med | yes |
| `7969ed15` | PICK-RESOLVE | Dockerfile   | Med | yes |
| `4b5d29ed` | PICK-RESOLVE | Dockerfile   | Low | yes |
| `8249b073` | PICK-VERIFY | controllers/azurejson_machine_controller.go controllers/azur | REVIEW | yes |
| `336f279d` | MIXED | api/v1beta1/types.go api/v1beta1/types_class.go azure/scope/ | Med | yes |
| `ae1651ce` | PICK-VERIFY | api/v1beta1/azuremanagedcontrolplane_types.go azure/scope/ma | Low | yes |
| `ae1651ce` | CRD/API | api/v1beta1/azuremanagedcontrolplane_types.go azure/scope/ma | Low | yes |
| `0ecd0d48` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `76eac1b8` | PICK-VERIFY | azure/defaults.go azure/scope/cluster.go  | Low | yes |
| `4cb0bde3` | PICK-VERIFY | azure/scope/cluster.go azure/scope/machinepool.go azure/scop | Med | yes |
| `cb1a02fb` | PICK-VERIFY | azure/scope/cluster.go  | Low | yes |
| `cefd1dc7` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `5517636f` | PICK-VERIFY | controllers/azureasomanagedcontrolplane_controller.go contro | REVIEW | yes |
| `62aa2ace` | PICK-VERIFY | azure/scope/cluster_test.go azure/scope/managedcontrolplane_ | Low | yes |
| `810850a3` | PICK-VERIFY | azure/services/loadbalancers/loadbalancers_test.go  | Low | yes |
| `d3fbc42c` | PICK-RESOLVE | Makefile   | Low | yes |
| `96a70b07` | PICK-RESOLVE | .github/workflows/spectro-release.yaml Makefile   | Low | yes |
| `76b616ff` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `0379186e` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `bf678da9` | MIXED | azure/scope/machinepool.go config/default/aad-pod-identity-d | High | yes |
| `6f22cc41` | PICK-VERIFY | controllers/azuremanagedmachinepool_controller.go controller | Low | yes |
| `4e66e9e9` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `9329873c` | PICK-VERIFY | Makefile  | Low | yes |
| `03552cf4` | PICK-RESOLVE | go.mod hack/tools/go.mod   | Med | yes |
| `00aff302` | PICK-RESOLVE | go.mod go.sum   | Med | yes |
| `94ee1caa` | MIXED | azure/converters/managedagentpool.go azure/converters/manage | High | yes |
| `1f7b5930` | PICK-RESOLVE | config/spectro/README.md config/spectro/crd-patch.yaml   | High | yes |
| `79af2057` | PICK-RESOLVE | go.mod   | Med | yes |
| `99b3851b` | PICK-RESOLVE | Makefile   | Low | yes |
| `1c3fa3e1` | PICK-RESOLVE | azure/converters/managed/converter.go azure/converters/manag | Med | yes |
| `5297ada1` | PICK-RESOLVE | azure/converters/managed/converter.go azure/converters/manag | Low | yes |
| `96d27b96` | PICK-RESOLVE | controllers/azureasomanagedmachinepool_controller_test.go  | Low | yes |
| `30a84758` | PICK-RESOLVE | azure/converters/managed/converter.go azure/converters/manag | Low | yes |
| `83cd76a6` | PICK-RESOLVE | azure/converters/managed/converter_test.go  | Low | yes |
| `6b1db979` | PICK-RESOLVE | azure/converters/managed/converter.go  | Low | yes |
| `e2cc045f` | PICK-RESOLVE | controllers/azureasomanagedmachinepool_controller.go control | Low | yes |

## Decisions (baseline=T · cumulative rehearsal)
| # | sha | cat | subject | decision | reason |
|--|--|--|--|--|--|
| 1 | `7a79d3dd` | F4? | Controller & Webhook Separation | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 2 | `0582aa4a` | MIXED | Added Spectro Manifests | NEEDS-DECISION | mixed generated+code — split: regen the generated part, pick the code part (human) |
| 3 | `a8fc1f07` | M | Spectro CICD integration | PICK | applies cleanly (fork-only) [confidence=heuristic] [rules.tsv: spectro build/CICD/runner wiring — never exists upstream (fork-owned)] |
| 4 | `2d521884` | F4? | PEM-484: palette changes to input privatednszone | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 5 | `4d5f5457` | F2? | PEM-7501: Loaded custom azure environment from file | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 6 | `faf275a6` | F4? | Fix for webhook validation of AzureManagedControlPlane VNET Resource G | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 7 | `c83acb7e` | F2? | PEM-7501: Changed to load all json files instead of a single file for  | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 8 | `00a3250e` | F2? | PEM-7501: Fixed log statements | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 9 | `f63563b9` | F2? | Minor fix for the path reading | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 10 | `ba42c042` | F4? | Adding enhanced logic for checking the vm deletions | NEEDS-DECISION | conflict on: azure/errors.go  |
| 11 | `af5cc5dd` | F4? | Final fix for azuremachine_controller | NEEDS-DECISION | conflict on: azure/services/async/async.go controllers/azuremachine_controller.go  |
| 12 | `93204597` | F4? | remove uncessary file changes | SKIP | empty on cumulative tree (duplicate — already applied by a prior pick) |
| 13 | `41aca21f` | F4? | Change the Fix to service level | NEEDS-DECISION | conflict on: controllers/azuremachine_controller.go  |
| 14 | `7f3b1681` | M | Update Go version in spectro-release workflow to 1.24.12 | PICK | applies cleanly (fork-only) |
| 15 | `ccf111be` | M | PCP-6027 Update go version in spectro release yaml (#132) | PICK | applies cleanly (fork-only) |
| 16 | `5c0d5068` | MIXED | PCP-6412: added enableAzureRBAC flag for aadProfile (#142) | NEEDS-DECISION | mixed generated+code — split: regen the generated part, pick the code part (human) |
| 17 | `7969ed15` | M | resolve(1a8918cf): Spectro CICD integration II — FIPS build chain on | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: Dockerfile  |
| 18 | `27b3f99d` | M | resolve(fc3e22b4): add autobackport — backport workflow + .gitignore | PICK | applies cleanly (fork-only) |
| 19 | `4b5d29ed` | M | resolve(364fe27b): dockerfile fixed duplicate builds — dedup to S-ti | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: Dockerfile  |
| 20 | `8249b073` | F4? | resolve(9972a7a1): Suppress SP-auth warning — re-applied fork intent | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 21 | `336f279d` | MIXED | resolve(5fb2ad0a): Use same subnet for cp and workers (SubnetAll) —  | NEEDS-DECISION | mixed generated+code — split: regen the generated part, pick the code part (human) |
| 22 | `ae1651ce` | F4? | resolve(15ec55de): PCP-1595/1596 — carry ONLY the FqdnSubdomain slic | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 23 | `0ecd0d48` | F4? | resolve(build): restore go-autorest require (pre-existing, unblocks go | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 24 | `ac43fbd3` | F4? | resolve(601023f0): private cluster change — LB private-IP unit NET o | NEEDS-DECISION | conflict on: azure/scope/cluster.go azure/services/loadbalancers/spec.go internal/webhooks/azurecluster_validation.go  |
| 25 | `76eac1b8` | F4? | resolve(unit): private-dns — folded content per approved ledger | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 26 | `61a29947` | F2? | resolve(45d9bb84): dual-gallery webhook validation — re-targeted to  | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 27 | `296da966` | F4? | resolve(unit): main.go split-pod + TLS — folded content per approved | NEEDS-DECISION | conflict on: main.go  |
| 28 | `3144572c` | F4? | resolve(ee19ef20): AzureSecret #117 chain — reconstruct S-tip NET on | NEEDS-DECISION | conflict on: azure/defaults.go azure/scope/identity.go  |
| 29 | `4cb0bde3` | F4? | resolve(e8b25112): AzureSecret location mapping unit — guarded ussec | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 30 | `cb1a02fb` | F4? | resolve(b3a9f3b5): AzureSecret env-split — nil-safe guards, Standard | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 31 | `cefd1dc7` | F4? | resolve(build): go mod tidy — promote go-autorest/autorest to direct | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 32 | `5517636f` | F4? | resolve(b86eb725): AzureSecret AKS kubeconfig CA injection — re-targ | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 33 | `57dd0bea` | REGEN | resolve(regen): make generate + generate-manifests — CRD bases/deepc | REGENERATE | generated artifact — regenerate via make (not cherry-picked) |
| 34 | `b3084622` | F2? | resolve: f1f1ebc2 subsumed — SetEnvironment mutex carried in resolve | SKIP | empty on cumulative tree (duplicate — already applied by a prior pick) |
| 35 | `dc5e4b7d` | F4? | fix(api): re-comment SubnetSpec outer Name field wrongly restored by 3 | NEEDS-DECISION | conflict on: api/v1beta1/types.go  |
| 36 | `62aa2ace` | F4? | test(scope): align stale upstream expectations with carried fork behav | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 37 | `810850a3` | F4? | test(loadbalancers): update mocks for the fork's re-inlined Reconcile | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 38 | `75389094` | F2? | test(controllers): expect extra Name() call from PR-125 VM-deletion ve | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 39 | `e6cf3caa` | F2? | test(api-defaults): expect IPAllocationMethod=Dynamic in defaulted API | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 40 | `65f81cb3` | M | resolve(22c3de30): spectro-release.yaml at S-tip — builder go 1.26.4 | PICK | applies cleanly (fork-only) |
| 41 | `01635c08` | M | chore: drop committed .DS_Store files + gitignore them (code-review M1 | PICK | applies cleanly (fork-only) |
| 42 | `d3fbc42c` | M | fix(cve): builder go 1.26.4 -> 1.26.5 — GO-2026-5856 (crypto/tls ECH | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: Makefile  |
| 43 | `96a70b07` | M | Update go version | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: .github/workflows/spectro-release.yaml Makefile  |
| 44 | `76b616ff` | M* | Fixing vulns | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 45 | `0379186e` | M* | Fixing vulns | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 46 | `bf678da9` | MIXED | [PCP-7633] Fix upstream ASO CRD migration in initContainer (#179) | NEEDS-DECISION | mixed generated+code — split: regen the generated part, pick the code part (human) |
| 47 | `6f22cc41` | F4? | Detach ASO agent pools during AKS cluster deletion (#185) | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 48 | `7e57ce09` | F4? | fix(scope): restore AzureUSSecretCloud in credential setup (PCP-7746,  | NEEDS-DECISION | conflict on: azure/defaults.go azure/scope/clients.go azure/scope/clients_test.go  |
| 49 | `4e66e9e9` | M* | fix(deps): bump OpenTelemetry to v1.45.0 for GO-2026-6505 | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 50 | `9329873c` | F4? | Fix docker-pull-prerequisites | PICK-VERIFY | clean apply but touches upstream-changed/F4-hotspot path — verify |
| 51 | `03552cf4` | M* | Fixing go version | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod hack/tools/go.mod  |
| 52 | `00aff302` | M* | Fixing vulns | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod go.sum  |
| 53 | `f6830271` | M* | chore(claude): CAPx upgrade memory — workflow scaffolding + v1.26.0  | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 54 | `94ee1caa` | MIXED | PCP-8097: ASO v2.22.0, stable AKS API v20260501 for managed machine po | NEEDS-DECISION | mixed generated+code — split: regen the generated part, pick the code part (human) |
| 55 | `1f7b5930` | M | PCP-8097: script to build the palette components file from the fork | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: config/spectro/README.md config/spectro/crd-patch.yaml  |
| 56 | `79af2057` | M* | PCP-8097 Fix vulns | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: go.mod  |
| 57 | `99b3851b` | M | PCP-8097 Update go version in Makefile | PICK-RESOLVE | conflict — human-approved resolve; resolver 3-way merge PENDING: Makefile  |
| 58 | `1c3fa3e1` | F4? | feat: PCP-8197 managed converter entry point and ASO agent pool pause  | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 59 | `87caa2b7` | M | docs: PCP-8197 learning on internal/webhooks -> azure/scope test impor | PICK | applies cleanly (fork-only) |
| 60 | `71fc3b2f` | F2? | PCP-8197: add unit tests for pause-on-cluster-delete failure and conve | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 61 | `5297ada1` | F4? | fix: PCP-8197 address review on #209 | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 62 | `96d27b96` | F2? | PCP-8197: add unit test for agent pool Get error during cluster-delete | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 63 | `30a84758` | F2? | fix: PCP-8197 caller chooses VNet/Subnet reconcile-policy in converter | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 64 | `83cd76a6` | F2? | PCP-8197: add unit test for rejecting an unknown VNetReconcilePolicy v | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 65 | `6b1db979` | F2? | docs: PCP-8197 state VNetReconcilePolicy preconditions for callers | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |
| 66 | `c5bed780` | F2? | PCP-8197: add unit tests for converter input immutability and nil Clus | PICK | applies cleanly (fork-only) [confidence=heuristic] |
| 67 | `e2cc045f` | F4? | fix: PCP-8197 pause ASO agent pools on cluster delete with a merge-pat | PICK-RESOLVE | force-pick (human-approved; applied cleanly) |

## Summary
- PICK=37 (PICK-VERIFY=13 · PICK-RESOLVE=21) · SKIP=2 · REGENERATE=1 · NEEDS-DECISION=13
- INCOMPLETE: unresolved=27 · regen/verify-pending=1 · regression-watch=40 · commit-failures=0
- Branch NOT mergeable while INCOMPLETE>0 or any High regression unconfirmed.
- Legend: PICK auto · PICK-VERIFY auto+verify · PICK-RESOLVE force+resolver · SKIP · NEEDS-DECISION human · REGEN make · MIXED split(human)
