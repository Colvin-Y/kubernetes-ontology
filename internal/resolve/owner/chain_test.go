package owner

import (
	"reflect"
	"testing"

	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
)

func TestChainResolverResolvesRecursiveControllerOwners(t *testing.T) {
	resolver := NewChainResolver("cluster-a",
		[]resources.Workload{{
			Metadata:       resources.Metadata{UID: "deploy-uid", Name: "frontend", Namespace: "default"},
			ControllerKind: "Deployment",
		}},
		[]resources.ReplicaSet{
			{
				Metadata:        resources.Metadata{UID: "rs-root-uid", Name: "frontend-root", Namespace: "default"},
				OwnerReferences: []resources.OwnerReference{{Kind: "Deployment", Name: "frontend", UID: "deploy-uid", Controller: true}},
			},
			{
				Metadata:        resources.Metadata{UID: "rs-leaf-uid", Name: "frontend-leaf", Namespace: "default"},
				OwnerReferences: []resources.OwnerReference{{Kind: "ReplicaSet", Name: "frontend-root", UID: "rs-root-uid", Controller: true}},
			},
		},
	)

	pod := resources.Pod{
		Metadata:        resources.Metadata{Name: "frontend-pod", Namespace: "default"},
		OwnerReferences: []resources.OwnerReference{{Kind: "ReplicaSet", Name: "frontend-leaf", UID: "rs-leaf-uid", Controller: true}},
	}
	if got := targetNames(resolver.ResolvePodWorkloads(pod)); !reflect.DeepEqual(got, []string{"ReplicaSet/frontend-leaf"}) {
		t.Fatalf("direct controller: %v", got)
	}
	if got := targetNames(resolver.ResolvePodChain(pod)); !reflect.DeepEqual(got, []string{"ReplicaSet/frontend-leaf", "ReplicaSet/frontend-root", "Deployment/frontend"}) {
		t.Fatalf("controller chain: %v", got)
	}
}

func TestChainResolverPrefersControllerOwnerReference(t *testing.T) {
	resolver := NewChainResolver("cluster-a",
		[]resources.Workload{
			{Metadata: resources.Metadata{UID: "controller-uid", Name: "controller", Namespace: "default"}, ControllerKind: "Deployment"},
			{Metadata: resources.Metadata{UID: "observer-uid", Name: "observer", Namespace: "default"}, ControllerKind: "Job"},
		},
		nil,
	)

	targets := resolver.ResolveOwnerReferences("default", []resources.OwnerReference{
		{Kind: "Job", Name: "observer", UID: "observer-uid"},
		{Kind: "Deployment", Name: "controller", UID: "controller-uid", Controller: true},
	})
	got := targetNames(targets)
	want := []string{"Deployment/controller"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected targets: got %#v want %#v", got, want)
	}
}

func TestChainResolverRequiresOneMatchingController(t *testing.T) {
	resolver := NewChainResolver("cluster-a", []resources.Workload{{
		Metadata: resources.Metadata{UID: "w1", Name: "web", Namespace: "default"}, ControllerKind: "Deployment",
	}}, nil)
	ref := resources.OwnerReference{Kind: "Deployment", Name: "web", UID: "w1", Controller: true}
	for _, tc := range []struct {
		name      string
		namespace string
		owner     resources.OwnerReference
	}{
		{"wrong namespace", "elsewhere", ref},
		{"stale UID", "default", resources.OwnerReference{Kind: "Deployment", Name: "web", UID: "old", Controller: true}},
		{"missing UID", "default", resources.OwnerReference{Kind: "Deployment", Name: "web", Controller: true}},
		{"ordinary owner", "default", resources.OwnerReference{Kind: "Deployment", Name: "web", UID: "w1"}},
		{"wrong name", "default", resources.OwnerReference{Kind: "Deployment", Name: "other", UID: "w1", Controller: true}},
		{"wrong kind", "default", resources.OwnerReference{Kind: "ReplicaSet", Name: "web", UID: "w1", Controller: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if targets := resolver.ResolveOwnerReferences(tc.namespace, []resources.OwnerReference{tc.owner}); len(targets) != 0 {
				t.Fatalf("unexpected controller: %+v", targets)
			}
		})
	}
	if got := resolver.ResolveOwnerReferences("default", []resources.OwnerReference{ref, ref}); len(got) != 0 {
		t.Fatalf("multiple controlling references: %v", got)
	}
}

func TestPodControllerChainStopsAtCycle(t *testing.T) {
	first := resources.OwnerReference{Kind: "ReplicaSet", Name: "first", UID: "r1", Controller: true}
	second := resources.OwnerReference{Kind: "ReplicaSet", Name: "second", UID: "r2", Controller: true}
	r := NewChainResolver("test", nil, []resources.ReplicaSet{
		{Metadata: resources.Metadata{Namespace: "default", Name: "first", UID: "r1"}, OwnerReferences: []resources.OwnerReference{second}},
		{Metadata: resources.Metadata{Namespace: "default", Name: "second", UID: "r2"}, OwnerReferences: []resources.OwnerReference{first}},
	})
	pod := resources.Pod{Metadata: resources.Metadata{Namespace: "default"}, OwnerReferences: []resources.OwnerReference{first}}
	if got := targetNames(r.ResolvePodChain(pod)); !reflect.DeepEqual(got, []string{"ReplicaSet/first", "ReplicaSet/second"}) {
		t.Fatalf("unexpected cyclic chain: %v", got)
	}
}

func targetNames(targets []WorkloadTarget) []string {
	out := make([]string, 0, len(targets))
	for _, target := range targets {
		out = append(out, target.Kind+"/"+target.Name)
	}
	return out
}
