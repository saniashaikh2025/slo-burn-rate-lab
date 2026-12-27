#!/usr/bin/env bash
# Checks that need no cluster: unit tests, chart validation and alert rule tests.
set -euo pipefail
cd "$(dirname "$0")/.."
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
prometheus=$(yq .images.prometheus charts/monitoring/values.yaml)

echo "== App unit tests"
(cd app && go vet ./... && go test -race ./...)

echo "== Helm charts"
helm lint --strict charts/demo-app charts/monitoring
helm template demo-app charts/demo-app --namespace demo >"$out/demo-app.yaml"
helm template monitoring charts/monitoring --namespace monitoring >"$out/monitoring.yaml"
kubeconform -strict -summary "$out/demo-app.yaml" "$out/monitoring.yaml"

echo "== Prometheus rules, as rendered by the chart"
config='select(.kind == "ConfigMap" and .metadata.name == "prometheus")'
yq "$config | .data[\"slo-rules.yaml\"]" "$out/monitoring.yaml" >"$out/slo-rules.yaml"
cp tests/slo-rules_test.yaml "$out/"
chmod -R a+rX "$out"
docker run --rm --volume "$out:/work:ro" --workdir /work --entrypoint promtool "$prometheus" check rules slo-rules.yaml
docker run --rm --volume "$out:/work:ro" --workdir /work --entrypoint promtool "$prometheus" test rules slo-rules_test.yaml
