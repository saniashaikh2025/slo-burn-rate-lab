# Runbook: error budget alerts

| Alert | Severity | Budget used if it keeps going | Response |
| --- | --- | --- | --- |
| ErrorBudgetFastBurn | page | 2% in 1 hour | Act now |
| ErrorBudgetMediumBurn | page | 5% in 6 hours | Act now |
| ErrorBudgetSlowBurn | ticket | 10% in 1 day | Same working day |
| ErrorBudgetVerySlowBurn | ticket | 10% in 3 days | Plan a fix |
| SLOMetricsMissing | page | Unknown | Check the pods, then the scrape targets |

## When a burn alert fires

1. Read the `slo` label. `availability` means requests return 5xx, and `latency` means they are slow.
2. Check whether a release went out just before the burn began:

   ```bash
   helm history demo-app --namespace demo
   ```

3. If so, roll back first and investigate afterwards:

   ```bash
   helm rollback demo-app --namespace demo --wait
   ```

4. If not, look at the pods and their logs:

   ```bash
   kubectl get pods --namespace demo
   kubectl logs --namespace demo --selector app.kubernetes.io/name=demo-app --tail 50
   ```

5. Watch the 5-minute burn rate on the dashboard. A fast-burn page clears once it drops below 14.4,
   even though the 1-hour rate stays high for longer.

## When SLOMetricsMissing fires

Run `kubectl port-forward --namespace monitoring service/prometheus 9090` and open
<http://localhost:9090/targets>. No targets points to the pods, their labels or Prometheus' Role.
Targets that are down point to the app or its NetworkPolicy.
