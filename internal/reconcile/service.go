package reconcile

import (
	"fmt"
	"slices"

	collectk8s "github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s"
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/graph"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
	"github.com/Colvin-Y/kubernetes-ontology/internal/resolve/selector"
)

type ServiceApplyResult struct {
	Applied       bool
	Deleted       bool
	UpsertedEdges int
	DeletedEdges  int
}

type ServiceReconciler struct {
	cluster string
	kernel  *graph.Kernel
}

func NewServiceReconciler(cluster string, kernel *graph.Kernel) *ServiceReconciler {
	return &ServiceReconciler{cluster: cluster, kernel: kernel}
}

func (r *ServiceReconciler) Apply(snapshot collectk8s.Snapshot, namespace, name string, change collectk8s.ChangeType) (ServiceApplyResult, error) {
	if r.kernel == nil {
		return ServiceApplyResult{}, fmt.Errorf("service reconciler requires kernel")
	}
	if namespace == "" || name == "" {
		return ServiceApplyResult{}, fmt.Errorf("service reconcile requires namespace and name")
	}

	service, ok := findService(snapshot, namespace, name)
	var id model.CanonicalID
	if ok && change != collectk8s.ChangeTypeDelete {
		id = serviceID(r.cluster, service)
	}
	// A replacement may arrive without an intervening delete event.
	deletedEdges, deletedNode, err := r.deleteServiceNodes(namespace, name, id)
	if err != nil {
		return ServiceApplyResult{}, err
	}
	if id == "" {
		return ServiceApplyResult{Applied: deletedNode, Deleted: true, DeletedEdges: deletedEdges}, nil
	}

	node := model.Node{
		ID:         id,
		Kind:       model.NodeKindService,
		SourceKind: "Service",
		Name:       service.Metadata.Name,
		Namespace:  service.Metadata.Namespace,
		Attributes: map[string]any{"selector": service.Selector},
	}
	if err := r.kernel.UpsertNode(node); err != nil {
		return ServiceApplyResult{}, err
	}

	removed, err := r.deleteServiceEdges(id)
	if err != nil {
		return ServiceApplyResult{}, err
	}
	deletedEdges += removed
	upsertedEdges := 0
	for _, pod := range snapshot.Pods {
		if pod.Metadata.Namespace != service.Metadata.Namespace {
			continue
		}
		if !selector.LabelsMatch(service.Selector, pod.Metadata.Labels) {
			continue
		}
		if err := r.kernel.UpsertEdge(selector.ServiceSelectsPod(id, podID(r.cluster, pod))); err != nil {
			return ServiceApplyResult{}, err
		}
		upsertedEdges++
	}
	// An Ingress references its backend by name, so it need not change when
	// the Service appears or gets a new UID.
	for _, ingress := range snapshot.Ingresses {
		meta := ingress.Metadata
		if meta.Namespace != namespace || !slices.Contains(ingress.ServiceRefs, name) {
			continue
		}
		ingressID := model.NewCanonicalID(model.ResourceRef{
			Cluster: r.cluster, Group: "networking.k8s.io", Kind: "Ingress",
			Namespace: meta.Namespace, Name: meta.Name, UID: meta.UID,
		})
		if err := r.kernel.UpsertEdge(model.NewEdge(ingressID, id, model.EdgeKindRoutesToService)); err != nil {
			return ServiceApplyResult{}, err
		}
		upsertedEdges++
	}

	return ServiceApplyResult{Applied: true, UpsertedEdges: upsertedEdges, DeletedEdges: deletedEdges}, nil
}

func (r *ServiceReconciler) deleteServiceNodes(namespace, name string, keep model.CanonicalID) (int, bool, error) {
	deletedEdges := 0
	deletedNode := false
	for _, node := range r.kernel.ListNodes() {
		if node.Kind != model.NodeKindService || node.Namespace != namespace || node.Name != name || node.ID == keep {
			continue
		}
		deletedEdges += len(r.kernel.Neighbors(node.ID))
		if err := r.kernel.DeleteNode(node.ID); err != nil {
			return deletedEdges, deletedNode, err
		}
		deletedNode = true
	}
	return deletedEdges, deletedNode, nil
}

func (r *ServiceReconciler) deleteServiceEdges(serviceID model.CanonicalID) (int, error) {
	deleted := 0
	for _, edge := range r.kernel.Neighbors(serviceID) {
		selectsPod := edge.From == serviceID && edge.Kind == model.EdgeKindSelectsPod
		ingressRoute := edge.To == serviceID && edge.Kind == model.EdgeKindRoutesToService
		if !selectsPod && !ingressRoute {
			continue
		}
		if err := r.kernel.DeleteEdge(edge.Key()); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

func findService(snapshot collectk8s.Snapshot, namespace, name string) (resources.Service, bool) {
	for _, service := range snapshot.Services {
		if service.Metadata.Namespace == namespace && service.Metadata.Name == name {
			return service, true
		}
	}
	return resources.Service{}, false
}

func serviceID(cluster string, service resources.Service) model.CanonicalID {
	return model.NewCanonicalID(model.ResourceRef{
		Cluster:   cluster,
		Group:     "core",
		Kind:      "Service",
		Namespace: service.Metadata.Namespace,
		Name:      service.Metadata.Name,
		UID:       service.Metadata.UID,
	})
}
