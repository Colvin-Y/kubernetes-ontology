package resources

// WorkloadsWithReplicaSets exposes native ReplicaSets even without dynamic
// workload configuration. Prefer the typed observation if both collectors
// reported the same object name, including during a delete/recreate race.
func WorkloadsWithReplicaSets(workloads []Workload, replicaSets []ReplicaSet) []Workload {
	if len(replicaSets) == 0 {
		return workloads
	}
	native := make(map[string]bool, len(replicaSets))
	out := make([]Workload, 0, len(workloads)+len(replicaSets))
	for _, rs := range replicaSets {
		native[rs.Metadata.Namespace+"/"+rs.Metadata.Name] = true
		out = append(out, Workload{
			Metadata:        rs.Metadata,
			APIVersion:      "apps/v1",
			ControllerKind:  "ReplicaSet",
			Replicas:        rs.Replicas,
			Conditions:      rs.Conditions,
			OwnerReferences: rs.OwnerReferences,
		})
	}
	for _, w := range workloads {
		if w.ControllerKind == "ReplicaSet" && (w.APIVersion == "" || w.APIVersion == "apps/v1") && native[w.Metadata.Namespace+"/"+w.Metadata.Name] {
			continue
		}
		out = append(out, w)
	}
	return out
}
