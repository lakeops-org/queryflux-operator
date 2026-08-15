# Architecture

## Helm vs operator (dual track)

| Path | When | Mechanism |
|------|------|-----------|
| **Helm** (QueryFlux repo `charts/queryflux`) | One-shot or GitOps install | `helm install` / `helm upgrade` |
| **Operator** (this repo) | Many instances via the API | `QueryFluxInstance` CRs |

The operator builds native objects from the CR. It does **not** call Helm.

Optional later: `charts/queryflux-operator` installs **this operator**, not QueryFlux instances.

## Owned resources

```
QueryFluxInstance
  ├── Secret (<name>-config)     — bootstrap config.yaml
  ├── Secret (<name>-admin)      — admin creds (or external ref)
  ├── ServiceAccount
  ├── Deployment                 — QueryFlux image; probes on admin
  ├── Service                    — named ports from spec.frontends
  ├── HorizontalPodAutoscaler    — when autoscaling.enabled
  ├── PodDisruptionBudget        — when enabled / replicas>=2
  ├── Ingress                    — when ingress.enabled + host
  └── ServiceMonitor             — when observability.serviceMonitor.enabled
```

Owner references enable GC on CR delete. Postgres is **not** created by the operator.

## Why an operator if pods already restart?

| Concern | Owner |
|---------|--------|
| Pod crashed / node drained | **Deployment** |
| Scale under load | **HPA** (operator installs it) |
| New instance / upgrade / suspend / status | **Operator** |

## Reconciliation

1. Finalizer add / delete cleanup  
2. Validate all referenced Secrets → `SecretsReady`  
3. Render bootstrap config (respect `BootstrapOnly`)  
4. CreateOrUpdate SA, Deployment, Service, HPA, PDB, Ingress, ServiceMonitor  
5. When `ReadyReplicas > 0`, HTTP GET admin `/readyz` → `Healthy` + `lastReadyzCheck`  
6. Update `status.phase`, endpoints, conditions  
7. Requeue while provisioning; re-probe every 60s while Ready  

Secret changes enqueue reconcile via a watch map.

## Conditions

| Condition | Meaning |
|-----------|---------|
| `Ready` | Desired replicas ready and `/readyz` OK |
| `Healthy` | Latest `/readyz` probe succeeded |
| `Degraded` | Missing secrets, ingress error, etc. |
| `SecretsReady` | All Secret refs valid |
| `PostgresReady` | Postgres credentials Secret OK |
| `DeploymentReady` | Deployment has ready replicas (and health when Ready) |
| `IngressReady` | Ingress applied (when enabled) |

## Config ownership

| Layer | Owner |
|-------|--------|
| Bootstrap YAML | Operator on create (`BootstrapOnly`) |
| Studio / Admin LiveConfig | QueryFlux + Postgres — not overwritten |
| Image / frontends / suspend / HPA / Ingress | Operator every reconcile |

## Migrations

By default QueryFlux runs Refinery migrations on process start (`autoMigrate` under `persistence` when `type: postgres`, default `true`).

For multi-replica upgrades, set `autoMigrate: false` in the instance config and run a one-shot Job **before** rolling the Deployment, using the same image:

```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: queryflux-migrate
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
        - name: migrate
          image: ghcr.io/lakeops-org/queryflux:<tag>
          command: ["queryflux", "migrate", "-c", "/config/config.yaml"]
          volumeMounts:
            - name: config
              mountPath: /config
              readOnly: true
      volumes:
        - name: config
          secret:
            secretName: <instance>-config
```

The operator does not create this Job yet; operators/GitOps can apply it alongside the CR.
