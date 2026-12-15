package owner

import (
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
)

type WorkloadTarget struct {
	ID         model.CanonicalID
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
	UID        string
}

type ChainResolver struct {
	byUID map[string]ownerObject
}

type ownerObject struct {
	target          WorkloadTarget
	ownerReferences []resources.OwnerReference
}

func NewChainResolver(cluster string, workloads []resources.Workload, replicaSets []resources.ReplicaSet) *ChainResolver {
	resolver := &ChainResolver{byUID: make(map[string]ownerObject, len(workloads)+len(replicaSets))}
	for _, w := range resources.WorkloadsWithReplicaSets(workloads, replicaSets) {
		m := w.Metadata
		if m.UID == "" {
			continue
		}
		resolver.byUID[m.UID] = ownerObject{
			target: WorkloadTarget{
				ID:         model.WorkloadID(cluster, m.Namespace, w.ControllerKind, m.Name, m.UID),
				APIVersion: w.APIVersion,
				Kind:       w.ControllerKind,
				Namespace:  m.Namespace,
				Name:       m.Name,
				UID:        m.UID,
			},
			ownerReferences: w.OwnerReferences,
		}
	}
	return resolver
}

// Only a single controlling reference identifies a direct controller. Names
// can be reused after deletion, so a name match cannot substitute for a UID.
func (r *ChainResolver) controller(namespace string, refs []resources.OwnerReference) (ownerObject, bool) {
	if r == nil {
		return ownerObject{}, false
	}
	var controller *resources.OwnerReference
	for i := range refs {
		if !refs[i].Controller {
			continue
		}
		if controller != nil {
			return ownerObject{}, false
		}
		controller = &refs[i]
	}
	if controller == nil {
		return ownerObject{}, false
	}
	obj, ok := r.byUID[controller.UID]
	t := obj.target
	return obj, ok && t.Namespace == namespace && t.Kind == controller.Kind && t.Name == controller.Name
}

func (r *ChainResolver) ResolvePodWorkloads(pod resources.Pod) []WorkloadTarget {
	return r.ResolveOwnerReferences(pod.Metadata.Namespace, pod.OwnerReferences)
}

func (r *ChainResolver) ResolveOwnerReferences(namespace string, refs []resources.OwnerReference) []WorkloadTarget {
	obj, ok := r.controller(namespace, refs)
	if !ok {
		return nil
	}
	return []WorkloadTarget{obj.target}
}

func (r *ChainResolver) ResolveWorkloadOwners(workload resources.Workload) []WorkloadTarget {
	obj, ok := r.controller(workload.Metadata.Namespace, workload.OwnerReferences)
	if !ok || obj.target.UID == workload.Metadata.UID {
		return nil
	}
	return []WorkloadTarget{obj.target}
}

// ResolvePodChain walks from the immediate controller towards the root,
// stopping at an unresolved reference or a cycle.
func (r *ChainResolver) ResolvePodChain(pod resources.Pod) []WorkloadTarget {
	var chain []WorkloadTarget
	seen := make(map[string]bool)
	refs := pod.OwnerReferences
	for {
		obj, ok := r.controller(pod.Metadata.Namespace, refs)
		if !ok || seen[obj.target.UID] {
			return chain
		}
		seen[obj.target.UID] = true
		chain = append(chain, obj.target)
		refs = obj.ownerReferences
	}
}

func ResolvePodWorkloads(cluster string, workloads []resources.Workload, replicaSets []resources.ReplicaSet, pod resources.Pod) []model.CanonicalID {
	targets := NewChainResolver(cluster, workloads, replicaSets).ResolvePodWorkloads(pod)
	out := make([]model.CanonicalID, 0, len(targets))
	for _, target := range targets {
		out = append(out, target.ID)
	}
	return out
}
