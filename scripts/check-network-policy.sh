#!/usr/bin/env bash
# Check that a pod outside the allowed list cannot call the app.
# The load generator is the control: e2e.sh only passes if its requests get through.
set -euo pipefail
kubectl="kubectl --context kind-slo-lab --namespace default"
trap '$kubectl delete pod policy-check --ignore-not-found --now >/dev/null' EXIT

$kubectl run policy-check --image slo-demo-app:0.1.0 --image-pull-policy Never --restart Never \
  --env TARGET_URL=http://demo-app.demo/work --env RPS=1 -- loadgen
$kubectl wait --for=condition=Ready pod/policy-check --timeout 60s
sleep 15 # requests time out after 5 seconds

# A DNS error would also fail the request, so look for the timeout itself.
if $kubectl logs policy-check | grep -q "Client.Timeout exceeded"; then
  echo "PASS: the request was blocked"
else
  echo "FAIL: no blocked request was logged, so the NetworkPolicy is not enforced" >&2
  $kubectl logs policy-check >&2
  exit 1
fi
