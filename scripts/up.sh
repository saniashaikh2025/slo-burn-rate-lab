#!/usr/bin/env bash
# Create the kind cluster if needed, build the app image and install both charts.
set -euo pipefail
cd "$(dirname "$0")/.."
cluster=slo-lab
image=slo-demo-app:0.1.0

if ! kind get clusters | grep -qx "$cluster"; then
  kind create cluster --name "$cluster" ${KIND_CONFIG:+--config "$KIND_CONFIG"} --wait 120s
fi
docker build --tag "$image" app
kind load docker-image "$image" --name "$cluster"

helm="helm --kube-context kind-$cluster"
# The app goes first: its namespace must exist for Prometheus' read-only Role.
$helm upgrade --install demo-app charts/demo-app --namespace demo --create-namespace --wait --timeout 3m
$helm upgrade --install monitoring charts/monitoring --namespace monitoring --create-namespace --wait --timeout 5m
