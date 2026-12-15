package reconcile

import (
	"reflect"
	"sort"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	collectk8s "github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s"
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
)

func TestStorageReconcilerMatchesFullRebuildStorageEdges(t *testing.T) {
	initial := storageSnapshot("", "")
	next := storageSnapshot("pv-data", "Bound")
	kernel := kernelFromSnapshot(t, "cluster-a", initial)

	result, err := NewStorageReconciler("cluster-a", kernel).Apply(next)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Applied {
		t.Fatal("expected storage update to be applied")
	}
	if result.UpsertedPVCs != 1 || result.UpsertedPVs != 1 || result.UpsertedStorageClasses != 1 || result.UpsertedCSIDrivers != 1 {
		t.Fatalf("expected one storage resource upsert, got pvc=%d pv=%d sc=%d driver=%d", result.UpsertedPVCs, result.UpsertedPVs, result.UpsertedStorageClasses, result.UpsertedCSIDrivers)
	}
	if result.UpsertedEdges != 5 {
		t.Fatalf("expected full storage topology edges, got %d", result.UpsertedEdges)
	}

	full := kernelFromSnapshot(t, "cluster-a", next)
	got := storageEdgeKeys(kernel.ListEdges())
	want := storageEdgeKeys(full.ListEdges())
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("storage edges mismatch\ngot  %#v\nwant %#v", got, want)
	}
	gotNodes := storageNodeFingerprints(kernel.ListNodes())
	wantNodes := storageNodeFingerprints(full.ListNodes())
	if !reflect.DeepEqual(gotNodes, wantNodes) {
		t.Fatalf("storage nodes mismatch\ngot  %#v\nwant %#v", gotNodes, wantNodes)
	}
}

func TestPVCBindingRequiresReciprocalIdentity(t *testing.T) {
	const cluster = "cluster-a"
	kernel := kernelFromSnapshot(t, cluster, collectk8s.Snapshot{})
	reconciler := NewStorageReconciler(cluster, kernel)

	// Reuse the same graph so a stale binding surviving an update fails too.
	for _, tc := range []struct {
		name   string
		change func(*corev1.PersistentVolumeClaim, *corev1.PersistentVolume)
		bound  bool
	}{
		{"confirmed", nil, true},
		{"pending request for an occupied PV", func(c *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) {
			c.Status.Phase = corev1.ClaimPending
			v.Spec.ClaimRef.Name = "other"
			v.Spec.ClaimRef.UID = "other-uid"
		}, false},
		{"pending with matching reservation", func(c *corev1.PersistentVolumeClaim, _ *corev1.PersistentVolume) {
			c.Status.Phase = corev1.ClaimPending
		}, false},
		{"released PV", func(_ *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) {
			v.Status.Phase = corev1.VolumeReleased
		}, false},
		{"different volume", func(c *corev1.PersistentVolumeClaim, _ *corev1.PersistentVolume) {
			c.Spec.VolumeName = "another-volume"
		}, false},
		{"missing claimRef", func(_ *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) { v.Spec.ClaimRef = nil }, false},
		{"missing UID", func(_ *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) { v.Spec.ClaimRef.UID = "" }, false},
		{"different namespace", func(_ *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) { v.Spec.ClaimRef.Namespace = "other" }, false},
		{"different name", func(_ *corev1.PersistentVolumeClaim, v *corev1.PersistentVolume) { v.Spec.ClaimRef.Name = "other" }, false},
		{"restored", nil, true},
		{"recreated claim with same name", func(c *corev1.PersistentVolumeClaim, _ *corev1.PersistentVolume) { c.UID = "new-uid" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claim := corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "data", UID: "pvc-uid"},
				Spec:       corev1.PersistentVolumeClaimSpec{VolumeName: "pv-data"},
				Status:     corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimBound},
			}
			volume := corev1.PersistentVolume{
				ObjectMeta: metav1.ObjectMeta{Name: "pv-data", UID: "pv-uid"},
				Spec: corev1.PersistentVolumeSpec{
					ClaimRef:         &corev1.ObjectReference{Kind: "PersistentVolumeClaim", Namespace: "default", Name: "data", UID: "pvc-uid"},
					StorageClassName: "fast",
				},
				Status: corev1.PersistentVolumeStatus{Phase: corev1.VolumeBound},
			}
			if tc.change != nil {
				tc.change(&claim, &volume)
			}
			snapshot := collectk8s.Snapshot{
				PVCs:           []resources.PVC{resources.NormalizePVC(claim)},
				PVs:            []resources.PV{resources.NormalizePV(volume)},
				StorageClasses: []resources.StorageClass{{Metadata: resources.Metadata{Name: "fast", UID: "sc"}}},
			}
			if _, err := reconciler.Apply(snapshot); err != nil {
				t.Fatal(err)
			}
			full := kernelFromSnapshot(t, cluster, snapshot)
			claimID := model.NewCanonicalID(model.ResourceRef{
				Cluster: cluster, Group: "core", Kind: "PVC", Namespace: claim.Namespace, Name: claim.Name, UID: string(claim.UID),
			})
			for path, edges := range map[string][]model.Edge{"full": full.ListEdges(), "incremental": kernel.ListEdges()} {
				var bound, inherited bool
				for _, e := range edges {
					if e.Kind == model.EdgeKindBoundToPV {
						bound = true
					}
					if e.Kind == model.EdgeKindUsesStorageClass && e.From == claimID {
						inherited = true
					}
				}
				if bound != tc.bound || inherited != tc.bound {
					t.Errorf("%s: bound_to_pv=%t, storage class inherited from PV=%t, want both %t", path, bound, inherited, tc.bound)
				}
			}
		})
	}
}

func TestStorageReconcilerDeletesMissingStorage(t *testing.T) {
	initial := storageSnapshot("pv-data", "Bound")
	next := storageSnapshot("", "")
	next.PVCs = nil
	next.PVs = nil
	next.StorageClasses = nil
	next.CSIDrivers = nil
	kernel := kernelFromSnapshot(t, "cluster-a", initial)

	result, err := NewStorageReconciler("cluster-a", kernel).Apply(next)
	if err != nil {
		t.Fatal(err)
	}
	if result.DeletedNodes != 4 {
		t.Fatalf("expected pvc, pv, storageclass, and csidriver nodes to be deleted, got %d", result.DeletedNodes)
	}
	if len(storageEdgeKeys(kernel.ListEdges())) != 0 {
		t.Fatal("expected storage edges to be removed")
	}
	if len(storageNodeFingerprints(kernel.ListNodes())) != 0 {
		t.Fatal("expected storage nodes to be removed")
	}
}

func TestStorageReconcilerSkipsNonCSIProvisionerDriver(t *testing.T) {
	snapshot := collectk8s.Snapshot{
		PVCs: []resources.PVC{{
			Metadata:         resources.Metadata{UID: "pvc-uid", Name: "data", Namespace: "default"},
			StorageClassName: "manual-local",
			Status:           "Bound",
		}},
		StorageClasses: []resources.StorageClass{{
			Metadata:    resources.Metadata{UID: "sc-uid", Name: "manual-local"},
			Provisioner: "kubernetes.io/no-provisioner",
		}},
	}
	kernel := kernelFromSnapshot(t, "cluster-a", collectk8s.Snapshot{})

	result, err := NewStorageReconciler("cluster-a", kernel).Apply(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if result.UpsertedCSIDrivers != 0 {
		t.Fatalf("expected no synthetic csidriver upserts, got %d", result.UpsertedCSIDrivers)
	}
	for _, node := range kernel.ListNodes() {
		if node.Kind == model.NodeKindCSIDriver {
			t.Fatalf("did not expect csidriver node for non-CSI provisioner: %#v", node)
		}
	}
	for _, edge := range kernel.ListEdges() {
		if edge.Kind == model.EdgeKindProvisionedByCSIDriver {
			t.Fatalf("did not expect provisioned_by_csi_driver edge for non-CSI provisioner: %#v", edge)
		}
	}
}

func storageSnapshot(volumeName, status string) collectk8s.Snapshot {
	if status == "" {
		status = "Pending"
	}
	return collectk8s.Snapshot{
		Pods: []resources.Pod{{
			Metadata: resources.Metadata{UID: "pod-uid", Name: "app-0", Namespace: "default"},
			PVCRefs:  []string{"data"},
		}, {
			Metadata: resources.Metadata{UID: "controller-uid", Name: "open-local-controller-0", Namespace: "kube-system"},
		}, {
			Metadata: resources.Metadata{UID: "agent-uid", Name: "open-local-agent-node-a", Namespace: "kube-system"},
			NodeName: "node-a",
		}},
		PVCs: []resources.PVC{{
			Metadata:         resources.Metadata{UID: "pvc-uid", Name: "data", Namespace: "default"},
			VolumeName:       volumeName,
			StorageClassName: "open-local",
			Status:           status,
		}},
		PVs: []resources.PV{{
			Metadata:         resources.Metadata{UID: "pv-uid", Name: "pv-data"},
			ClaimRef:         resources.ClaimReference{Namespace: "default", Name: "data", UID: "pvc-uid"},
			StorageClassName: "open-local",
			Status:           status,
			CSI:              map[string]string{"driver": "local.csi.aliyun.com", "handle": "vol-123", "nodeAffinity": "node-a"},
		}},
		StorageClasses: []resources.StorageClass{{
			Metadata:          resources.Metadata{UID: "sc-uid", Name: "open-local"},
			Provisioner:       "local.csi.aliyun.com",
			ReclaimPolicy:     "Delete",
			VolumeBindingMode: "WaitForFirstConsumer",
		}},
		CSIDrivers: []resources.CSIDriver{{
			Metadata: resources.Metadata{UID: "driver-uid", Name: "local.csi.aliyun.com"},
		}},
	}
}

func storageEdgeKeys(edges []model.Edge) []string {
	out := make([]string, 0)
	for _, edge := range edges {
		if isStorageEdge(edge.Kind) {
			out = append(out, edge.Key())
		}
	}
	sort.Strings(out)
	return out
}

func storageNodeFingerprints(nodes []model.Node) []string {
	out := make([]string, 0)
	for _, node := range nodes {
		if node.Kind != model.NodeKindPVC && node.Kind != model.NodeKindPV && node.Kind != model.NodeKindStorageClass && node.Kind != model.NodeKindCSIDriver {
			continue
		}
		status, _ := node.Attributes["status"].(string)
		provisioner, _ := node.Attributes["provisioner"].(string)
		out = append(out, node.ID.String()+"|"+string(node.Kind)+"|"+status+"|"+provisioner)
	}
	sort.Strings(out)
	return out
}
