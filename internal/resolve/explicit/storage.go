package explicit

import (
	"github.com/Colvin-Y/kubernetes-ontology/internal/collect/k8s/resources"
	"github.com/Colvin-Y/kubernetes-ontology/internal/model"
)

// PVCStorageEdges resolves claim bindings and storage classes from the same
// observations for both a full graph build and a storage update.
func PVCStorageEdges(claims []resources.PVC, volumes []resources.PV, claimIDs, volumeIDs, classIDs map[string]model.CanonicalID) []model.Edge {
	byName := make(map[string]resources.PV, len(volumes))
	for _, pv := range volumes {
		byName[pv.Metadata.Name] = pv
	}

	var edges []model.Edge
	for _, pvc := range claims {
		id := claimIDs[pvc.Metadata.Namespace+"/"+pvc.Metadata.Name]
		className := pvc.StorageClassName
		resolver := "pvc-storageclass/v1"
		if pv, ok := byName[pvc.VolumeName]; ok && pv.BoundTo(pvc) {
			edges = append(edges, PVCBoundToPV(id, volumeIDs[pvc.VolumeName]))
			if className == "" {
				className = pv.StorageClassName
				resolver = "pvc-bound-pv-storageclass/v1"
			}
		}
		if classID, ok := classIDs[className]; className != "" && ok {
			edges = append(edges, ResourceUsesStorageClass(id, classID, resolver))
		}
	}
	return edges
}
