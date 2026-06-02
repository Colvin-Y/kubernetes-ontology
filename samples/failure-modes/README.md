# Failure Mode Fixtures

These offline diagnostic graphs cover common Kubernetes failure modes that are
useful for viewer QA, docs examples, and agent prompt tests without requiring a
live cluster.

Each fixture is a valid `diagnostic.kubernetes-ontology.io/v1alpha1` response
with a focused entry object, ranked evidence, budgets, and safe caveats.

## Fixtures

| Fixture | Recipe | What it demonstrates |
| --- | --- | --- |
| `crashloopbackoff/diagnostic-graph.json` | `pod-incident` | Container waiting state, restart count, and warning Event ranking. |
| `pending-scheduling/diagnostic-graph.json` | `node-context` | Pending Pod with `FailedScheduling` evidence and no Node placement. |
| `service-selector-mismatch/diagnostic-graph.json` | `service-routing` | Service selector does not currently match any Pod. |
| `missing-config-secret/diagnostic-graph.json` | `pod-incident` | Missing ConfigMap/Secret evidence from warning Events. |
| `rbac-forbidden/diagnostic-graph.json` | `identity` | ServiceAccount and RoleBinding context around a forbidden request. |
| `webhook-admission/diagnostic-graph.json` | `workload-incident` | Admission webhook failure connected to a Workload. |
| `pvc-pending-csi/diagnostic-graph.json` | `storage-csi` | PVC Pending, StorageClass, CSIDriver, and degraded CSI evidence. |

Open any fixture in the local viewer:

```text
http://127.0.0.1:8765/?file=samples/failure-modes/crashloopbackoff/diagnostic-graph.json
```
