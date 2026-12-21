# Agent progress — AIBox

> A fresh session resumes from this file alone. Read `docs/agent/PLAYBOOK.md` for the
> procedure and `CLAUDE.md` for the rules.

## Current state

| Field | Value |
| --- | --- |
| Current feature | 001–010 merged into `main` (2026-12-06); next: 011-inference-routing |
| Spec Kit phase | 011 not started (branch from `main`) |
| Last commit | see `git log -1` on `main` |
| Run status | in progress |

## Open PRs

- `chore/untrack-specs` → `main`: stops tracking `specs/` (git-ignored, local working files
  from now on), amends the constitution to 1.1.0 and repoints references to the last commit
  that has the specs (`3d49b9e`). Needs the `constitution` label.
- `fix/dependabot-hold-kustomize` → `main`: Dependabot ignores `sigs.k8s.io/kustomize/*`
  `>= 0.21.3`. kustomize 0.21.3 pulls a `k8s.io/kube-openapi` built on
  `structured-merge-diff/v7`, which `k8s.io/apimachinery` 0.37.x (v6) cannot compile against.
  Remove the hold when `k8s.io/*` moves to v7.
- [#19](https://github.com/hermeto/aibox/pull/19) Dependabot Go group: fails to build because of
  the kustomize 0.21.3 bump above; Dependabot recreates it without kustomize once the hold
  lands on `main`.
- Dependabot Terraform PRs: Dependabot bumps `versions.tf` but not the OpenTofu lock files;
  regenerate them by hand on the PR branch (done for #13 and #18).
- Follow-up (not started): workflow that regenerates OpenTofu lock files on Dependabot PRs,
  pushing with a GitHub App token; needs the maintainer to create the App.

## Blockers / `needs-human`

- [#2](https://github.com/hermeto/aibox/issues/2) one-time repository setup: default branch is
  now `main`; topics, ruleset, labels and milestones still need `hack/github/setup-repo.sh`.

Tracking issue: [#3 v1.0 roadmap](https://github.com/hermeto/aibox/issues/3).

## Environment (prerequisites check, playbook §3)

The run executes on the maintainer's Mac. Docker must be running for `e2e-local`.

| Tool | Version | How installed |
| --- | --- | --- |
| Go | 1.27.3 | Homebrew |
| kustomize | 5.8.3 | `bin/kustomize` (`make tools`) |
| helm | 4.3.1 | Homebrew |
| kind / kubectl | 0.33.0 / 1.37.2 | Homebrew |
| promtool | 3.16.0 | Homebrew |
| golangci-lint, actionlint, kubeconform | Makefile pins | `make tools` |
| GitHub access | `hermeto` via `gh` | authenticated |

## Run decisions (taken by the agent on the maintainer's behalf)

1. **Feature 010 metrics path.** Prometheus scrapes metrics directly through
   ServiceMonitors/PodMonitors; the OpenTelemetry Collector handles traces and logs only
   (recorded in ADR-0011 and the 010 spec clarifications, kept in git history at `3d49b9e`).
2. **Dashboard lint.** The upstream `grafana/dashboard-linter` cannot be installed with
   `go install` (its module has `replace` directives), so the dashboard model is linted by a
   Go test in `internal/observability/dashboards_test.go`; CI runs it through
   `make lint-dashboards`. Same invariants: valid JSON, unique UID/panel ids, valid grid,
   every panel has a query.
3. **Local access.** Grafana 30300, Prometheus 30301 and Tempo 30302 are NodePorts on the
   local overlay only; cloud overlays stay ClusterIP and are reached by port-forward.
4. **Enabled AWS tracing sampling at 10%** through the EnvoyProxy overlay patch; local samples
   100%.
5. **Local Docker was not available in the implementation session**, so the e2e assertions
   are verified by CI rather than locally; unit tests, rule tests and manifest rendering were
   run locally.
6. **Loki storage.** Loki keeps 24 h of logs on an `emptyDir` at `/var/loki` instead of a PVC;
   logs are lost on pod restart, which is acceptable for the retention target.
7. **Serving overlay namespaces.** The serving overlays no longer set an overlay-wide
   `namespace:`; generated objects carry explicit namespaces and `test/gateway` guards that
   Gateway-targeting policies stay in `aibox-gateway`.
8. **Local Envoy Service traffic policy.** The local overlay sets `externalTrafficPolicy:
   Cluster`; cloud overlays keep Envoy Gateway's default (`Local`) to preserve client IPs.
