#!/usr/bin/env bash
# Scan the rendered manifests, the Dockerfile and the app image with Trivy.
# Fails on fixable HIGH or CRITICAL findings.
set -euo pipefail
cd "$(dirname "$0")/.."
trivy_image=aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

mkdir "$out/scan"
helm template demo-app charts/demo-app --namespace demo >"$out/scan/demo-app.yaml"
helm template monitoring charts/monitoring --namespace monitoring >"$out/scan/monitoring.yaml"
cp app/Dockerfile "$out/scan/"
docker build --quiet --tag slo-demo-app:0.1.0 app
docker save slo-demo-app:0.1.0 --output "$out/image.tar"
chmod -R a+rX "$out"

trivy() { docker run --rm --volume "$out:/in:ro" "$trivy_image" "$@"; }
trivy config --severity HIGH,CRITICAL --exit-code 1 /in/scan
trivy image --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 --input /in/image.tar
