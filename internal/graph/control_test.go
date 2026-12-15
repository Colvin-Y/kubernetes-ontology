package graph

import (
	"testing"

	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s"
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
)

func TestDeploymentControlChain(t *testing.T) {
	const cluster, ns = "cluster-a", "application"
	rs := resources.ReplicaSet{
		Metadata:        resources.Metadata{Namespace: ns, Name: "web-rs", UID: "r"},
		Replicas:        2,
		OwnerReferences: []resources.OwnerReference{{Kind: "Deployment", Name: "web", UID: "d", Controller: true}},
	}
	podID := model.NewCanonicalID(model.ResourceRef{Cluster: cluster, Group: "core", Kind: "Pod", Namespace: ns, Name: "web-pod", UID: "p"})
	rsID := model.WorkloadID(cluster, ns, "ReplicaSet", "web-rs", "r")
	deploymentID := model.WorkloadID(cluster, ns, "Deployment", "web", "d")
	for _, tc := range []struct {
		name           string
		dynamic, stale bool
	}{
		{"native ReplicaSet", false, false},
		{"also configured as a dynamic workload", true, false},
		{"Deployment recreated under the same name", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := k8s.Snapshot{
				Workloads:   []resources.Workload{{ControllerKind: "Deployment", Metadata: resources.Metadata{Namespace: ns, Name: "web", UID: "d"}}},
				ReplicaSets: []resources.ReplicaSet{rs},
				Pods: []resources.Pod{{
					Metadata:        resources.Metadata{Namespace: ns, Name: "web-pod", UID: "p"},
					OwnerReferences: []resources.OwnerReference{{Kind: "ReplicaSet", Name: "web-rs", UID: "r", Controller: true}},
				}},
			}
			if tc.dynamic {
				snapshot.Workloads = append(snapshot.Workloads, resources.Workload{ControllerKind: "ReplicaSet", APIVersion: "apps/v1", Metadata: rs.Metadata})
			}
			if tc.stale {
				snapshot.Workloads[0].Metadata.UID = "new"
			}
			nodes, edges := NewBuilder(cluster).Build(snapshot)
			count := 0
			for _, node := range nodes {
				if node.ID == rsID {
					count++
					if node.Kind != model.NodeKindWorkload || node.SourceKind != "ReplicaSet" || node.Attributes["replicas"] != int32(2) {
						t.Errorf("incorrect ReplicaSet node: %+v", node)
					}
				}
			}
			if count != 1 {
				t.Errorf("got %d ReplicaSet nodes, want 1", count)
			}
			want := []model.Edge{
				model.NewEdge(podID, rsID, model.EdgeKindManagedBy),
				model.NewEdge(rsID, podID, model.EdgeKindOwnsPod),
			}
			if !tc.stale {
				want = append(want,
					model.NewEdge(rsID, deploymentID, model.EdgeKindControlledBy),
					model.NewEdge(podID, deploymentID, model.EdgeKindHasAncestorDeployment),
				)
			}
			expected := map[string]bool{}
			for _, e := range want {
				expected[e.Key()] = true
			}
			for _, e := range edges {
				switch e.Kind {
				case model.EdgeKindManagedBy, model.EdgeKindOwnsPod, model.EdgeKindControlledBy, model.EdgeKindHasAncestorDeployment:
					if !expected[e.Key()] {
						t.Errorf("unexpected control edge %s", e.Key())
					}
					delete(expected, e.Key())
					source, state := model.EdgeSourceTypeOwnerReference, model.EdgeStateAsserted
					if e.Kind == model.EdgeKindHasAncestorDeployment {
						source, state = model.EdgeSourceTypeInferenceRule, model.EdgeStateInferred
					}
					if e.Provenance.SourceType != source || e.Provenance.State != state {
						t.Errorf("wrong provenance on %s: %+v", e.Key(), e.Provenance)
					}
				}
			}
			if len(expected) > 0 {
				t.Errorf("missing control edges: %v", expected)
			}
		})
	}
}
