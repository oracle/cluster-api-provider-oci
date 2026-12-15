#!/usr/bin/env bash
# Copyright (c) 2026 Oracle and/or its affiliates.
set -euo pipefail

ginkgo=$1
artifacts=$2
shift 2
ginkgo_args=()
while [[ $1 != -- ]]; do
  ginkgo_args+=("$1")
  shift
done
shift

# Ginkgo determines whether the caller selected both shared and upgrade specs.
request=$(mktemp)
trap 'rm -f -- "$request"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
status=0
"$ginkgo" "${ginkgo_args[@]}" ./test/e2e -- "$@" -e2e.defer-provider-upgrade="$request" || status=$?

if [[ -s "$request" ]]; then
  # The shared suite has finished teardown. Keep both runs' reports and run the
  # upgrade even if an unrelated daily spec failed.
  echo "Running provider upgrade after shared suite cleanup"
  "$ginkgo" "${ginkgo_args[@]}" --output-dir="$artifacts/provider-upgrade" ./test/e2e -- "$@" -e2e.provider-upgrade-only || status=$?
fi
exit "$status"
