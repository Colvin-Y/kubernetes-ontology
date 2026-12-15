package owner

import (
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
)

// PodEdges keeps the inverse pair exclusive to the first hop. A Deployment
// further up the chain is an inferred ancestor, never a second controller.
func (r *ChainResolver) PodEdges(podID model.CanonicalID, pod resources.Pod) []model.Edge {
	chain := r.ResolvePodChain(pod)
	if len(chain) == 0 {
		return nil
	}
	direct := chain[0].ID
	edges := []model.Edge{PodManagedByWorkload(podID, direct), WorkloadOwnsPod(direct, podID)}
	for _, ancestor := range chain[1:] {
		if ancestor.Kind == "Deployment" {
			edges = append(edges, model.NewEdge(podID, ancestor.ID, model.EdgeKindHasAncestorDeployment))
			break
		}
	}
	return edges
}

func WorkloadOwnsPod(workloadID, podID model.CanonicalID) model.Edge {
	return model.NewEdge(workloadID, podID, model.EdgeKindOwnsPod)
}

func PodManagedByWorkload(podID, workloadID model.CanonicalID) model.Edge {
	return model.NewEdge(podID, workloadID, model.EdgeKindManagedBy)
}

func WorkloadControlledBy(childID, parentID model.CanonicalID) model.Edge {
	return model.NewEdge(childID, parentID, model.EdgeKindControlledBy)
}
