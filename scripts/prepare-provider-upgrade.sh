#!/usr/bin/env bash
# Copyright (c) 2026 Oracle and/or its affiliates.
# Stage the bridge controller, CRDs, and workload templates for the provider upgrade E2E.
set -euo pipefail

output=${1:?expected output directory}
arch=${2:?expected image architecture}
revision=${3:?expected bridge revision}
root=$(git rev-parse --show-toplevel)
if ! git -C "$root" cat-file -e "${revision}^{commit}" 2>/dev/null; then
  # The Argo runner uses a depth-one checkout.
  git -C "$root" fetch --no-tags --depth=1 origin "$revision"
fi
worktree=$(mktemp -d)
git -C "$root" worktree add --quiet --detach "$worktree" "$revision"
trap 'git -C "$root" worktree remove --force "$worktree"' EXIT
kustomize=${CAPI_KUSTOMIZE_PATH:-"$root/hack/tools/bin/kustomize"}

# Use a registry name Docker retains locally so Kind and clusterctl see the same image.
make -C "$worktree" docker-build CONTROLLER_IMG=localhost/capoci-e2e-bridge ARCH="$arch" TAG="$revision" PULL_POLICY=IfNotPresent
"$kustomize" build "$worktree/config/default" > "$output/components.yaml"
"$kustomize" build "$worktree/test/e2e/data/infrastructure-oci/v1beta2/cluster-template" --load-restrictor LoadRestrictionsNone > "$output/cluster-template.yaml"
"$kustomize" build "$worktree/test/e2e/data/infrastructure-oci/v1beta2/cluster-template-machine-pool" --load-restrictor LoadRestrictionsNone > "$output/cluster-template-machine-pool.yaml"
# The regular Phase 1 managed template tests two pools. The upgrade case needs
# only the first pool, leaving the regular template reusable without changes.
managed_overlay="$worktree/test/e2e/data/infrastructure-oci/v1beta2/provider-upgrade-managed"
mkdir -p "$managed_overlay"
cat > "$managed_overlay/kustomization.yaml" <<'EOF'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../cluster-template-managed
patches:
  - patch: |-
      apiVersion: cluster.x-k8s.io/v1beta1
      kind: MachinePool
      metadata:
        name: ${CLUSTER_NAME}-mp-0
        namespace: ${NAMESPACE}
      spec:
        replicas: 1
  - patch: |-
      $patch: delete
      apiVersion: cluster.x-k8s.io/v1beta1
      kind: MachinePool
      metadata:
        name: ${CLUSTER_NAME}-mp-1
        namespace: ${NAMESPACE}
  - patch: |-
      $patch: delete
      apiVersion: infrastructure.cluster.x-k8s.io/v1beta2
      kind: OCIManagedMachinePool
      metadata:
        name: ${CLUSTER_NAME}-mp-1
        namespace: ${NAMESPACE}
EOF
"$kustomize" build "$managed_overlay" --load-restrictor LoadRestrictionsNone > "$output/cluster-template-managed.yaml"
cp "$worktree/test/e2e/data/infrastructure-oci/v1beta1/metadata.yaml" "$output/metadata.yaml"
