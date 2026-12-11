#!/usr/bin/env bash
# Builds the components file palette's vendorcrd-sync consumes: an upstream-shaped
# `infrastructure-components.yaml` (what a release of kubernetes-sigs/cluster-api-provider-azure
# publishes) built from THIS fork, so it carries the fork's ASO version and CAPZ manifests.
#
# Why not just `kustomize build config/default`?
#   * The manager image must be the upstream release image name, because palette retags it with
#     its `images:` transformer (registry.k8s.io/cluster-api-azure/cluster-api-azure-controller).
#   * config/crd/bases already carry the fork's CRD fields, and palette layers
#     config/spectro/crd-patch.yaml onto the CRDs at sync time. Applying it again would append the
#     `role: all` enum value twice. So the 4 fork-modified CAPZ CRDs are swapped back for the
#     upstream ones from the upstream release of the same base version.
#
# Usage: config/spectro/build-components.sh [UPSTREAM_VERSION] [OUTPUT]
#   UPSTREAM_VERSION  upstream CAPZ release the fork is based on (default: v1.26.0)
#   OUTPUT            output file (default: out/infrastructure-components.yaml)
#
# Needs: kustomize, curl, python3, git. Run from anywhere; it works on a temporary worktree and
# leaves the working tree untouched.
set -euo pipefail

UPSTREAM_VERSION="${1:-v1.26.0}"
OUTPUT="${2:-out/infrastructure-components.yaml}"
REPO_ROOT="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
case "${OUTPUT}" in /*) ;; *) OUTPUT="${REPO_ROOT}/${OUTPUT}" ;; esac

TMP="$(mktemp -d)"
trap 'git -C "${REPO_ROOT}" worktree remove --force "${TMP}/wt" 2>/dev/null || true; rm -rf "${TMP}"' EXIT

# Same settings as `make release` (Makefile: set-manifest-image / set-manifest-pull-policy).
git -C "${REPO_ROOT}" worktree add -q --detach "${TMP}/wt" HEAD
sed -i.bak -e "s@image: .*@image: registry.k8s.io/cluster-api-azure/cluster-api-azure-controller:${UPSTREAM_VERSION}@" \
  "${TMP}/wt/config/capz/manager_image_patch.yaml"
sed -i.bak -e 's@imagePullPolicy: .*@imagePullPolicy: IfNotPresent@' "${TMP}/wt/config/capz/manager_pull_policy.yaml"
kustomize build "${TMP}/wt/config/default" > "${TMP}/fork.yaml"

curl -fsSL "https://github.com/kubernetes-sigs/cluster-api-provider-azure/releases/download/${UPSTREAM_VERSION}/infrastructure-components.yaml" \
  -o "${TMP}/upstream.yaml"

mkdir -p "$(dirname "${OUTPUT}")"
python3 - "${TMP}/fork.yaml" "${TMP}/upstream.yaml" "${OUTPUT}" <<'PY'
import re
import sys

fork_path, upstream_path, out_path = sys.argv[1:4]


def split(path):
    docs = []
    for doc in open(path).read().split("\n---\n"):
        doc = doc.strip("\n")
        if not doc.strip():
            continue
        kind = re.search(r"^kind: (\S+)", doc, re.M)
        name = re.search(r"^metadata:\n(?:  .*\n)*?  name: (\S+)", doc + "\n", re.M)
        docs.append((kind and kind.group(1), name and name.group(1), doc))
    return docs


upstream = {(k, n): d for k, n, d in split(upstream_path)}
out, swapped = [], 0
for kind, name, doc in split(fork_path):
    # The fork-modified CRDs are the CAPZ API CRDs; the ASO ones are not part of config/crd.
    if kind == "CustomResourceDefinition" and name.endswith(".infrastructure.cluster.x-k8s.io") and (kind, name) in upstream:
        if upstream[(kind, name)] != doc:
            swapped += 1
        doc = upstream[(kind, name)]
    out.append(doc)
open(out_path, "w").write("\n---\n".join(out) + "\n")
print(f"swapped {swapped} fork-modified CRDs for the upstream ones; wrote {out_path}", file=sys.stderr)
if swapped != 4:
    sys.exit(f"expected 4 fork-modified CRDs (see config/spectro/README.md), found {swapped}")
PY
