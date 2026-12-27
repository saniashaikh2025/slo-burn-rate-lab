# SLO burn-rate alerting on Kubernetes

A personal project that alerts on what users notice, not on CPU graphs. It runs a small service on a local
Kubernetes cluster, gives it two service level objectives (SLOs), and pages when a bad release spends the
error budget too fast. A script ships a bad release, waits for the page, rolls back, and checks that the page clears.

It runs entirely on a laptop. It needs no cloud account and has no passwords.

![Dashboard after a bad release and a rollback](docs/dashboard.png)

*After the rollback, the 5-minute burn rate drops first, so the fast-burn page clears. The one alert still firing is the
medium one, which uses a 30-minute window. The budget is far below zero because this cluster had only minutes of
history, not 30 days.*

## Architecture

```mermaid
flowchart LR
  subgraph demo namespace
    L[Load generator<br/>20 requests/s] --> A[Demo app<br/>2 pods, Go]
  end
  subgraph monitoring namespace
    P[Prometheus<br/>SLO and burn-rate rules] --> AM[Alertmanager]
    G[Grafana<br/>SLO dashboard] --> P
  end
  P -- scrapes metrics --> A
```

| SLO | Target over 30 days | Measured as |
| --- | --- | --- |
| Availability | 99.5% | Requests that do not return a 5xx |
| Latency | 99% | Successful requests faster than 300 ms |

A burn rate of 1 spends the 30-day error budget in exactly 30 days. The alerts use the windows and factors from the
[Google SRE Workbook](https://sre.google/workbook/alerting-on-slos/):

| Alert | Burn rate | Windows | Action |
| --- | --- | --- | --- |
| Fast | 14.4 | 1 h and 5 min | Page |
| Medium | 6 | 6 h and 30 min | Page |
| Slow | 3 | 1 day and 2 h | Ticket |
| Very slow | 1 | 3 days and 6 h | Ticket |

The long window shows that the problem matters. The short window makes the alert clear soon after a fix.

## Design choices

- **SLO targets live in one place.** The rules, alerts and dashboard all read `charts/monitoring/values.yaml`.
- **Alert rules are tested like code.** `promtool` runs unit tests against the rules exactly as Helm renders them.
- **Missing data pages too.** Burn-rate alerts stay silent without metrics, so a separate alert covers that.
- **Least privilege.** Containers run as non-root with a read-only filesystem. Prometheus can only read pods in the
  app's namespace, and a NetworkPolicy is included to limit
  who can reach the app.

## Setup

You need Docker, [kind](https://kind.sigs.k8s.io) 0.33, Helm 4, kubectl, and [yq](https://github.com/mikefarah/yq) 4.
`test.sh` also needs Go 1.27 and [kubeconform](https://github.com/yannh/kubeconform).

```bash
./scripts/up.sh     # create the cluster and install everything
./scripts/e2e.sh    # bad release, page, rollback; about 10 minutes
./scripts/down.sh   # delete the cluster
```

To look around while it runs:

```bash
kubectl port-forward --namespace monitoring service/grafana 3000       # http://localhost:3000
kubectl port-forward --namespace monitoring service/alertmanager 9093  # http://localhost:9093
```

To break the latency SLO instead of availability:

```bash
helm upgrade demo-app charts/demo-app --namespace demo --set fault.extraLatency=400ms
helm rollback demo-app --namespace demo
```

## Checks

| Script | What it does |
| --- | --- |
| `scripts/test.sh` | App unit tests, chart linting, Kubernetes schema validation, alert rule unit tests |
| `scripts/scan.sh` | Trivy scan of the manifests, the Dockerfile and the image |
| `scripts/e2e.sh` | Bad release, page and rollback on a real cluster |

GitHub Actions is set up to run all three on every pull request.

## Test status

Run on 27 December 2026, on Linux with kind 0.33 and Kubernetes 1.37.

**Tested**

- `scripts/test.sh` passes: 4 app tests and 6 alert rule scenarios.
- `scripts/e2e.sh` passes. In that run the page reached Alertmanager 157 seconds after the bad release was live, and
  cleared 253 seconds after the rollback.
- A slow release (`fault.extraLatency=400ms`) fires the latency page.
- Trivy finds no HIGH or CRITICAL issues in the manifests, the Dockerfile or the app image.

**Not tested**

- The GitHub Actions workflow has only been linted with `actionlint`. It has not run on GitHub yet.
- The NetworkPolicy was not enforced on the test machine, because its kernel lacks a feature that kind's network plugin
  needs. The policy passes schema validation, but blocking is unproven.
- `up.sh` ran with extra image build and kind settings that the test machine needed. `scan.sh` has not run as a
  script; its Trivy scans were run one by one.
- The setup steps have not been tried on macOS or Windows.
- The 1-day and 3-day alert windows were only checked with simulated data.

## Limits

- Metrics use temporary storage, so the 30-day budget only covers the time since Prometheus last started. A real
  setup needs persistent storage.
- Alerts reach the Alertmanager UI only. No Slack, email or on-call tool is connected.
- Ratios are noisy at very low traffic. A quiet service would need a minimum-traffic condition.
- Prometheus and Alertmanager run as single pods, so monitoring is not highly available.

## Layout

```text
app/                 demo service and load generator (Go)
charts/demo-app/     Helm chart for the service
charts/monitoring/   Helm chart for Prometheus, Alertmanager, Grafana and the SLO rules
tests/               alert rule unit tests
scripts/             up, down, test, scan and e2e
docs/runbook.md      what to do when an alert fires
```
