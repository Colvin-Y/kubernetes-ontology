package reconcile

import (
	"fmt"

	collectk8s "github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s"
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/graph"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
	"github.com/Colvin-Y/kubernetes-ontology/internal/resolve/explicit"
	"github.com/Colvin-Y/kubernetes-ontology/internal/resolve/infer"
	"github.com/Colvin-Y/kubernetes-ontology/internal/resolve/owner"
)

type WorkloadApplyResult struct {
	Applied       bool
	Deleted       bool
	UpsertedEdges int
	DeletedEdges  int
	DeletedNodes  int
}

type WorkloadReconciler struct {
	cluster string
	kernel  *graph.Kernel
}

func NewWorkloadReconciler(cluster string, kernel *graph.Kernel) *WorkloadReconciler {
	return &WorkloadReconciler{cluster: cluster, kernel: kernel}
}

func (r *WorkloadReconciler) Apply(snapshot collectk8s.Snapshot, namespace, name string, _ collectk8s.ChangeType) (WorkloadApplyResult, error) {
	if r.kernel == nil {
		return WorkloadApplyResult{}, fmt.Errorf("workload reconciler requires kernel")
	}
	if namespace == "" || name == "" {
		return WorkloadApplyResult{}, fmt.Errorf("workload reconcile requires namespace and name")
	}

	// A delete event may arrive after recreation, or refer to only one
	// of several workload kinds sharing a name. Trust the current snapshot.
	var workloads []resources.Workload
	targets := make(map[model.CanonicalID]resources.Workload)
	for _, w := range snapshot.AllWorkloads() {
		if w.Metadata.Namespace != namespace {
			continue
		}
		workloads = append(workloads, w)
		if w.Metadata.Name == name {
			id := model.WorkloadID(r.cluster, namespace, w.ControllerKind, name, w.Metadata.UID)
			targets[id] = w
		}
	}
	deletedEdges, deletedNodes := r.deleteWorkloadNodes(namespace, name, targets)
	for _, w := range workloads {
		id := model.WorkloadID(r.cluster, namespace, w.ControllerKind, w.Metadata.Name, w.Metadata.UID)
		if _, target := targets[id]; target {
			deletedEdges += r.deleteWorkloadScopedEdges(id)
		} else if _, exists := r.kernel.GetNode(id); exists {
			continue
		}
		if err := r.kernel.UpsertNode(workloadNode(r.cluster, w)); err != nil {
			return WorkloadApplyResult{}, err
		}
	}

	added, removed, err := r.syncControlEdges(namespace, workloads, snapshot.Pods)
	if err != nil {
		return WorkloadApplyResult{}, err
	}
	deletedEdges += removed
	if len(targets) > 0 {
		n, err := r.rebuildEventEdges(snapshot, targets)
		if err != nil {
			return WorkloadApplyResult{}, err
		}
		added += n
	}
	return WorkloadApplyResult{
		Applied:       len(targets) > 0 || deletedNodes > 0 || deletedEdges > 0 || added > 0,
		Deleted:       len(targets) == 0,
		UpsertedEdges: added,
		DeletedEdges:  deletedEdges,
		DeletedNodes:  deletedNodes,
	}, nil
}

// A change to an intermediate ReplicaSet can invalidate a Pod-to-Deployment
// edge with neither endpoint on the ReplicaSet. Diff the namespace's control
// edges so unrelated relations and unchanged evidence are left intact.
func (r *WorkloadReconciler) syncControlEdges(namespace string, workloads []resources.Workload, pods []resources.Pod) (int, int, error) {
	resolver := owner.NewChainResolver(r.cluster, workloads, nil)
	pending := make(map[string]model.Edge)
	for _, pod := range pods {
		if pod.Metadata.Namespace != namespace {
			continue
		}
		id := podID(r.cluster, pod)
		if _, exists := r.kernel.GetNode(id); !exists {
			continue
		}
		for _, edge := range resolver.PodEdges(id, pod) {
			pending[edge.Key()] = edge
		}
	}
	for _, w := range workloads {
		id := model.WorkloadID(r.cluster, namespace, w.ControllerKind, w.Metadata.Name, w.Metadata.UID)
		for _, target := range resolver.ResolveWorkloadOwners(w) {
			edge := owner.WorkloadControlledBy(id, target.ID)
			pending[edge.Key()] = edge
		}
	}

	removed, added := 0, 0
	for _, edge := range r.kernel.ListEdges() {
		switch edge.Kind {
		case model.EdgeKindManagedBy, model.EdgeKindOwnsPod, model.EdgeKindControlledBy, model.EdgeKindHasAncestorDeployment:
		default:
			continue
		}
		node, ok := r.kernel.GetNode(edge.From)
		if !ok || node.Namespace != namespace {
			continue
		}
		key := edge.Key()
		if _, ok := pending[key]; ok {
			delete(pending, key)
			continue
		}
		if err := r.kernel.DeleteEdge(key); err != nil {
			return added, removed, err
		}
		removed++
	}
	for _, edge := range pending {
		if err := r.kernel.UpsertEdge(edge); err != nil {
			return added, removed, err
		}
		added++
	}
	return added, removed, nil
}

func (r *WorkloadReconciler) rebuildEventEdges(snapshot collectk8s.Snapshot, targets map[model.CanonicalID]resources.Workload) (int, error) {
	upserted := 0
	for _, event := range snapshot.Events {
		eventNodeID := eventID(r.cluster, event)
		if _, ok := r.kernel.GetNode(eventNodeID); !ok {
			continue
		}
		for id, target := range targets {
			if event.InvolvedKind == target.ControllerKind && event.InvolvedUID == target.Metadata.UID {
				if err := r.kernel.UpsertEdge(explicit.EventReportsOn(eventNodeID, id)); err != nil {
					return upserted, err
				}
				upserted++
			}
		}
	}

	webhooks := webhookIDs(r.cluster, snapshot)
	for _, event := range snapshot.Events {
		if event.Reason != "FailedCreate" && event.Reason != "FailedAdmission" {
			continue
		}
		for id, target := range targets {
			if event.Metadata.Namespace != target.Metadata.Namespace || event.InvolvedName != target.Metadata.Name {
				continue
			}
			for _, webhookID := range webhooks {
				if _, ok := r.kernel.GetNode(webhookID); !ok {
					continue
				}
				if err := r.kernel.UpsertEdge(infer.WorkloadAffectedByWebhook(id, webhookID)); err != nil {
					return upserted, err
				}
				upserted++
				break
			}
		}
	}

	return upserted, nil
}

func (r *WorkloadReconciler) deleteWorkloadNodes(namespace, name string, keep map[model.CanonicalID]resources.Workload) (int, int) {
	deletedEdges := 0
	deletedNodes := 0
	for _, node := range r.kernel.ListNodes() {
		if node.Kind != model.NodeKindWorkload || node.Namespace != namespace || node.Name != name {
			continue
		}
		if _, ok := keep[node.ID]; ok {
			continue
		}
		deletedEdges += incidentEdgeCount(r.kernel, node.ID)
		_ = r.kernel.DeleteNode(node.ID)
		deletedNodes++
	}
	return deletedEdges, deletedNodes
}

func (r *WorkloadReconciler) deleteWorkloadScopedEdges(workloadID model.CanonicalID) int {
	deleted := 0
	for _, edge := range r.kernel.ListEdges() {
		if !isWorkloadScopedEdge(edge, workloadID) {
			continue
		}
		_ = r.kernel.DeleteEdge(edge.Key())
		deleted++
	}
	return deleted
}

func isWorkloadScopedEdge(edge model.Edge, workloadID model.CanonicalID) bool {
	switch edge.Kind {
	case model.EdgeKindAffectedByWebhook:
		return edge.From == workloadID
	case model.EdgeKindReportedByEvent:
		return edge.To == workloadID
	default:
		return false
	}
}

func incidentEdgeCount(kernel *graph.Kernel, id model.CanonicalID) int {
	count := 0
	for _, edge := range kernel.ListEdges() {
		if edge.From == id || edge.To == id {
			count++
		}
	}
	return count
}

func workloadNode(cluster string, workload resources.Workload) model.Node {
	w := model.NewWorkload(cluster, workload.Metadata.Namespace, workload.ControllerKind, workload.Metadata.Name, workload.Metadata.UID, map[string]any{"apiVersion": workload.APIVersion, "replicas": workload.Replicas, "conditions": workload.Conditions})
	return model.Node{
		ID:         w.ID,
		Kind:       model.NodeKindWorkload,
		SourceKind: workload.ControllerKind,
		Name:       workload.Metadata.Name,
		Namespace:  workload.Metadata.Namespace,
		Attributes: w.Attributes,
	}
}
