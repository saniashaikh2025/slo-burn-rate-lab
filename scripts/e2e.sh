#!/usr/bin/env bash
# Ship a bad release, wait for the page, roll back, and wait for it to clear.
# Takes about 10 minutes, because the alert uses its real time windows.
set -euo pipefail
cd "$(dirname "$0")/.."
context=kind-slo-lab
api=/api/v1/namespaces/monitoring/services

# Alerts that Alertmanager holds, as "name/slo" lines.
alerts() {
  kubectl --context "$context" get --raw "$api/alertmanager:9093/proxy/api/v2/alerts?active=true" |
    yq -p json '.[].labels | .alertname + "/" + (.slo // "none")'
}

wait_for() { # wait_for <present|absent> <alert> <timeout in seconds>
  local start=$SECONDS now
  while ((SECONDS - start < $3)); do
    now=$(alerts)
    if grep -qx "$2" <<<"$now"; then state=present; else state=absent; fi
    if [[ $state == "$1" ]]; then
      echo "$2 is $1 after $((SECONDS - start))s"
      return
    fi
    sleep 5
  done
  echo "Timed out: $2 is not $1 after $3s. Current alerts:" >&2
  alerts >&2
  return 1
}

page=ErrorBudgetFastBurn/availability

echo "== Healthy release: 60 seconds of traffic and no alerts"
sleep 60
if [[ -n $(alerts) ]]; then
  echo "Unexpected alerts:" >&2
  alerts >&2
  exit 1
fi

echo "== Bad release: 30% of requests fail"
helm --kube-context "$context" upgrade demo-app charts/demo-app --namespace demo --set fault.errorRate=0.3 --wait >/dev/null
wait_for present "$page" 600

echo "== Roll back"
helm --kube-context "$context" rollback demo-app --namespace demo --wait >/dev/null
wait_for absent "$page" 900
echo "PASS"
