# Upgrading kubernetes-ontology

This guide covers user-facing upgrades across the CLI, daemon, Helm chart,
viewer, and access skill.

## Compatibility Policy

Use the same released version for:

- `kubernetes-ontology` CLI
- `kubernetes-ontologyd` daemon
- `kubernetes-ontology-viewer`
- Helm chart
- container image tag

Patch releases may add fields to diagnostic JSON. AI-agent clients should ignore
unknown fields and rely on `schemaVersion` plus the stable fields documented in
`AI_CONTRACT.md`.

## Upgrade To v0.1.8

`v0.1.8` changes the Helm chart default:

```yaml
rbac:
  readSecrets: false
```

This keeps the default RBAC footprint smaller. Pod-to-Secret graph edges and
Secret nodes are collected only when you explicitly opt in:

```bash
helm upgrade --install kubernetes-ontology kubernetes-ontology-0.1.8.tgz \
  --namespace kubernetes-ontology \
  --reuse-values \
  --set rbac.readSecrets=true
```

If Secret reads remain disabled, diagnostics should treat Secret evidence as
unavailable rather than absent proof.

## Binary Upgrade

Download the matching release archive for your platform:

```bash
export KO_VERSION=v0.1.8
curl -LO "https://github.com/Colvin-Y/kubernetes-ontology/releases/download/${KO_VERSION}/kubernetes-ontology_${KO_VERSION}_linux_amd64.tar.gz"
tar -xzf "kubernetes-ontology_${KO_VERSION}_linux_amd64.tar.gz"
./kubernetes-ontology_${KO_VERSION}_linux_amd64/kubernetes-ontology --version
```

Replace any older local binaries with the new CLI, daemon, and viewer from the
same archive.

## Helm Upgrade

Download the packaged chart from the release assets:

```bash
export KO_VERSION=v0.1.8
curl -LO "https://github.com/Colvin-Y/kubernetes-ontology/releases/download/${KO_VERSION}/kubernetes-ontology-0.1.8.tgz"
helm upgrade --install kubernetes-ontology kubernetes-ontology-0.1.8.tgz \
  --namespace kubernetes-ontology \
  --create-namespace \
  --set image.repository=ghcr.io/colvin-y/kubernetes-ontology \
  --set image.tag="${KO_VERSION}" \
  --set cluster="your-logical-cluster" \
  --set contextNamespaces='{default,kube-system}'
```

Verify:

```bash
kubectl -n kubernetes-ontology rollout status deploy/kubernetes-ontology
kubectl -n kubernetes-ontology port-forward svc/kubernetes-ontology 18080:18080
kubernetes-ontology --server http://127.0.0.1:18080 --status
```

## Skill Upgrade

The Codex skill is distributed from the repository path. Reinstall it after a
runtime upgrade so setup commands and recipe guidance match the latest release:

```bash
npx skills add https://github.com/Colvin-Y/kubernetes-ontology/tree/main/skills/kubernetes-ontology-access -g --agent codex
```

Restart Codex after reinstalling the skill.

## Rollback

Use the previous matching binary archive, chart archive, and image tag:

```bash
helm upgrade --install kubernetes-ontology kubernetes-ontology-0.1.7.tgz \
  --namespace kubernetes-ontology \
  --reuse-values \
  --set image.tag=v0.1.7
```

The daemon stores graph state in memory only, so rollback rebuilds the current
graph from the Kubernetes API after the pod restarts.
