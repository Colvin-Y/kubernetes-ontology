package resources

import (
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type Metadata struct {
	UID         string
	Name        string
	Namespace   string
	Labels      map[string]string
	Annotations map[string]string
}

type OwnerReference struct {
	APIVersion string
	Kind       string
	Name       string
	UID        string
	Controller bool
}

type Workload struct {
	Metadata        Metadata
	APIVersion      string
	ControllerKind  string
	Replicas        int32
	Conditions      map[string]string
	OwnerReferences []OwnerReference
}

type ReplicaSet struct {
	Metadata        Metadata
	Replicas        int32
	Conditions      map[string]string
	OwnerReferences []OwnerReference
}

type Pod struct {
	Metadata        Metadata
	NodeName        string
	ServiceAccount  string
	OwnerReferences []OwnerReference
	ContainerImages []string
	ContainerStates []ContainerState
	ConfigMapRefs   []string
	SecretRefs      []string
	PVCRefs         []string
	Phase           string
	Reason          string
	Conditions      map[string]string
}

type ContainerState struct {
	Name              string
	Image             string
	Ready             bool
	RestartCount      int32
	State             string
	WaitingReason     string
	WaitingMessage    string
	TerminatedReason  string
	TerminatedMessage string
	ExitCode          int32
}

type Node struct {
	Metadata   Metadata
	Conditions map[string]string
}

type Service struct {
	Metadata Metadata
	Selector map[string]string
}

type ConfigMap struct{ Metadata Metadata }

type Secret struct{ Metadata Metadata }

type ServiceAccount struct{ Metadata Metadata }

type RoleBinding struct {
	Metadata          Metadata
	RoleRef           string
	SubjectKinds      []string
	SubjectNames      []string
	SubjectNamespaces []string
}

type ClusterRoleBinding struct {
	Metadata          Metadata
	RoleRef           string
	SubjectKinds      []string
	SubjectNames      []string
	SubjectNamespaces []string
}

type PVC struct {
	Metadata         Metadata
	VolumeName       string
	StorageClassName string
	Status           string
}

type ClaimReference struct {
	Namespace string
	Name      string
	UID       string
}

type PV struct {
	Metadata         Metadata
	ClaimRef         ClaimReference
	StorageClassName string
	Status           string
	CSI              map[string]string
}

// BoundTo requires a completed, reciprocal binding. A PVC can request
// an occupied volume by name, and a PV can reserve a claim before binding.
func (pv PV) BoundTo(pvc PVC) bool {
	ref := pv.ClaimRef
	return pvc.Status == string(corev1.ClaimBound) && pv.Status == string(corev1.VolumeBound) &&
		pvc.VolumeName != "" && pvc.VolumeName == pv.Metadata.Name &&
		ref.UID != "" && ref.UID == pvc.Metadata.UID &&
		ref.Namespace != "" && ref.Namespace == pvc.Metadata.Namespace &&
		ref.Name != "" && ref.Name == pvc.Metadata.Name
}

type StorageClass struct {
	Metadata          Metadata
	Provisioner       string
	ReclaimPolicy     string
	VolumeBindingMode string
}

type CSIDriver struct {
	Metadata Metadata
}

type Event struct {
	Metadata           Metadata
	InvolvedKind       string
	InvolvedName       string
	InvolvedUID        string
	Type               string
	Reason             string
	Message            string
	Count              int32
	FirstTimestamp     *metav1.Time
	LastTimestamp      *metav1.Time
	Source             string
	ReportingComponent string
}

type WebhookConfig struct {
	Metadata Metadata
	Kind     string
}

type Ingress struct {
	Metadata    Metadata
	ServiceRefs []string
}

type EndpointSlice struct {
	Metadata      Metadata
	ServiceName   string
	PodTargetRefs []string
}

type NetworkPolicy struct {
	Metadata Metadata
	Selector map[string]string
	Types    []string
}

type HPA struct {
	Metadata        Metadata
	ScaleTargetRef  string
	MinReplicas     int32
	MaxReplicas     int32
	CurrentReplicas int32
	DesiredReplicas int32
}

type PodDisruptionBudget struct {
	Metadata Metadata
	Selector map[string]string
}

type VolumeAttachment struct {
	Metadata   Metadata
	VolumeName string
	NodeName   string
}

func normalizeOwnerReferences(in []metav1.OwnerReference) []OwnerReference {
	out := make([]OwnerReference, 0, len(in))
	for _, item := range in {
		controller := item.Controller != nil && *item.Controller
		out = append(out, OwnerReference{APIVersion: item.APIVersion, Kind: item.Kind, Name: item.Name, UID: string(item.UID), Controller: controller})
	}
	return out
}

func NormalizeDeployment(in appsv1.Deployment) Workload {
	replicas := int32(1)
	if in.Spec.Replicas != nil {
		replicas = *in.Spec.Replicas
	}
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Workload{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, APIVersion: "apps/v1", ControllerKind: "Deployment", Replicas: replicas, Conditions: conditions, OwnerReferences: normalizeOwnerReferences(in.OwnerReferences)}
}

func NormalizeStatefulSet(in appsv1.StatefulSet) Workload {
	replicas := int32(1)
	if in.Spec.Replicas != nil {
		replicas = *in.Spec.Replicas
	}
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Workload{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, APIVersion: "apps/v1", ControllerKind: "StatefulSet", Replicas: replicas, Conditions: conditions, OwnerReferences: normalizeOwnerReferences(in.OwnerReferences)}
}

func NormalizeDaemonSet(in appsv1.DaemonSet) Workload {
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Workload{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, APIVersion: "apps/v1", ControllerKind: "DaemonSet", Replicas: in.Status.DesiredNumberScheduled, Conditions: conditions, OwnerReferences: normalizeOwnerReferences(in.OwnerReferences)}
}

func NormalizeJob(in batchv1.Job) Workload {
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Workload{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, APIVersion: "batch/v1", ControllerKind: "Job", Replicas: 1, Conditions: conditions, OwnerReferences: normalizeOwnerReferences(in.OwnerReferences)}
}

func NormalizeUnstructuredWorkload(in unstructured.Unstructured, kind string) Workload {
	if kind == "" {
		kind = in.GetKind()
	}
	replicas := int32(0)
	if value, ok, _ := unstructured.NestedInt64(in.Object, "status", "replicas"); ok {
		replicas = int32(value)
	} else if value, ok, _ := unstructured.NestedInt64(in.Object, "spec", "replicas"); ok {
		replicas = int32(value)
	}
	return Workload{
		Metadata:        Metadata{UID: string(in.GetUID()), Name: in.GetName(), Namespace: in.GetNamespace(), Labels: in.GetLabels(), Annotations: in.GetAnnotations()},
		APIVersion:      in.GetAPIVersion(),
		ControllerKind:  kind,
		Replicas:        replicas,
		Conditions:      unstructuredConditions(in),
		OwnerReferences: normalizeOwnerReferences(in.GetOwnerReferences()),
	}
}

func unstructuredConditions(in unstructured.Unstructured) map[string]string {
	conditions, ok, _ := unstructured.NestedSlice(in.Object, "status", "conditions")
	if !ok {
		return nil
	}
	out := make(map[string]string, len(conditions))
	for _, raw := range conditions {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		conditionType, _ := item["type"].(string)
		status, _ := item["status"].(string)
		if conditionType != "" {
			out[conditionType] = status
		}
	}
	return out
}

func NormalizeReplicaSet(in appsv1.ReplicaSet) ReplicaSet {
	replicas := int32(1)
	if in.Spec.Replicas != nil {
		replicas = *in.Spec.Replicas
	}
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return ReplicaSet{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, Replicas: replicas, Conditions: conditions, OwnerReferences: normalizeOwnerReferences(in.OwnerReferences)}
}

func NormalizePod(in corev1.Pod) Pod {
	containerImages := make([]string, 0, len(in.Spec.Containers))
	containerStates := make([]ContainerState, 0, len(in.Status.InitContainerStatuses)+len(in.Status.ContainerStatuses))
	configMapRefs := make([]string, 0)
	secretRefs := make([]string, 0)
	pvcRefs := make([]string, 0)
	for _, container := range in.Spec.Containers {
		containerImages = append(containerImages, container.Image)
		for _, env := range container.Env {
			if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
				configMapRefs = append(configMapRefs, env.ValueFrom.ConfigMapKeyRef.Name)
			}
			if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
				secretRefs = append(secretRefs, env.ValueFrom.SecretKeyRef.Name)
			}
		}
	}
	for _, status := range in.Status.InitContainerStatuses {
		containerStates = append(containerStates, normalizeContainerState(status))
	}
	for _, status := range in.Status.ContainerStatuses {
		containerStates = append(containerStates, normalizeContainerState(status))
	}
	for _, volume := range in.Spec.Volumes {
		if volume.ConfigMap != nil {
			configMapRefs = append(configMapRefs, volume.ConfigMap.Name)
		}
		if volume.Secret != nil {
			secretRefs = append(secretRefs, volume.Secret.SecretName)
		}
		if volume.PersistentVolumeClaim != nil {
			pvcRefs = append(pvcRefs, volume.PersistentVolumeClaim.ClaimName)
		}
	}
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Pod{
		Metadata:        Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations},
		NodeName:        in.Spec.NodeName,
		ServiceAccount:  in.Spec.ServiceAccountName,
		OwnerReferences: normalizeOwnerReferences(in.OwnerReferences),
		ContainerImages: containerImages,
		ContainerStates: containerStates,
		ConfigMapRefs:   configMapRefs,
		SecretRefs:      secretRefs,
		PVCRefs:         pvcRefs,
		Phase:           string(in.Status.Phase),
		Reason:          in.Status.Reason,
		Conditions:      conditions,
	}
}

func normalizeContainerState(status corev1.ContainerStatus) ContainerState {
	out := ContainerState{
		Name:         status.Name,
		Image:        status.Image,
		Ready:        status.Ready,
		RestartCount: status.RestartCount,
	}
	switch {
	case status.State.Waiting != nil:
		out.State = "waiting"
		out.WaitingReason = status.State.Waiting.Reason
		out.WaitingMessage = status.State.Waiting.Message
	case status.State.Terminated != nil:
		out.State = "terminated"
		out.TerminatedReason = status.State.Terminated.Reason
		out.TerminatedMessage = status.State.Terminated.Message
		out.ExitCode = status.State.Terminated.ExitCode
	case status.State.Running != nil:
		out.State = "running"
	}
	return out
}

func NormalizeNode(in corev1.Node) Node {
	conditions := make(map[string]string, len(in.Status.Conditions))
	for _, condition := range in.Status.Conditions {
		conditions[string(condition.Type)] = string(condition.Status)
	}
	return Node{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}, Conditions: conditions}
}

func NormalizeService(in corev1.Service) Service {
	return Service{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, Selector: in.Spec.Selector}
}

func NormalizeConfigMap(in corev1.ConfigMap) ConfigMap {
	return ConfigMap{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}}
}

func NormalizeSecret(in corev1.Secret) Secret {
	return Secret{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}}
}

func NormalizeServiceAccount(in corev1.ServiceAccount) ServiceAccount {
	return ServiceAccount{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}}
}

func NormalizeRoleBinding(in rbacv1.RoleBinding) RoleBinding {
	subjectKinds := make([]string, 0, len(in.Subjects))
	subjectNames := make([]string, 0, len(in.Subjects))
	subjectNamespaces := make([]string, 0, len(in.Subjects))
	for _, subject := range in.Subjects {
		subjectKinds = append(subjectKinds, subject.Kind)
		subjectNames = append(subjectNames, subject.Name)
		subjectNamespaces = append(subjectNamespaces, subject.Namespace)
	}
	return RoleBinding{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, RoleRef: in.RoleRef.Name, SubjectKinds: subjectKinds, SubjectNames: subjectNames, SubjectNamespaces: subjectNamespaces}
}

func NormalizeClusterRoleBinding(in rbacv1.ClusterRoleBinding) ClusterRoleBinding {
	subjectKinds := make([]string, 0, len(in.Subjects))
	subjectNames := make([]string, 0, len(in.Subjects))
	subjectNamespaces := make([]string, 0, len(in.Subjects))
	for _, subject := range in.Subjects {
		subjectKinds = append(subjectKinds, subject.Kind)
		subjectNames = append(subjectNames, subject.Name)
		subjectNamespaces = append(subjectNamespaces, subject.Namespace)
	}
	return ClusterRoleBinding{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}, RoleRef: in.RoleRef.Name, SubjectKinds: subjectKinds, SubjectNames: subjectNames, SubjectNamespaces: subjectNamespaces}
}

func NormalizePVC(in corev1.PersistentVolumeClaim) PVC {
	return PVC{
		Metadata:         Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations},
		VolumeName:       in.Spec.VolumeName,
		StorageClassName: storageClassName(in.Spec.StorageClassName, in.Annotations),
		Status:           string(in.Status.Phase),
	}
}

func NormalizePV(in corev1.PersistentVolume) PV {
	csi := map[string]string{}
	if in.Spec.CSI != nil {
		csi["driver"] = in.Spec.CSI.Driver
		csi["handle"] = in.Spec.CSI.VolumeHandle
		if in.Spec.NodeAffinity != nil && len(in.Spec.NodeAffinity.Required.NodeSelectorTerms) > 0 {
			for _, expr := range in.Spec.NodeAffinity.Required.NodeSelectorTerms[0].MatchExpressions {
				if expr.Key == "kubernetes.io/hostname" && len(expr.Values) > 0 {
					csi["nodeAffinity"] = expr.Values[0]
					break
				}
			}
		}
	}
	var claim ClaimReference
	if ref := in.Spec.ClaimRef; ref != nil {
		claim = ClaimReference{Namespace: ref.Namespace, Name: ref.Name, UID: string(ref.UID)}
	}
	return PV{
		ClaimRef:         claim,
		Metadata:         Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations},
		StorageClassName: in.Spec.StorageClassName,
		Status:           string(in.Status.Phase),
		CSI:              csi,
	}
}

func NormalizeStorageClass(in storagev1.StorageClass) StorageClass {
	reclaimPolicy := ""
	if in.ReclaimPolicy != nil {
		reclaimPolicy = string(*in.ReclaimPolicy)
	}
	volumeBindingMode := ""
	if in.VolumeBindingMode != nil {
		volumeBindingMode = string(*in.VolumeBindingMode)
	}
	return StorageClass{
		Metadata:          Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations},
		Provisioner:       in.Provisioner,
		ReclaimPolicy:     reclaimPolicy,
		VolumeBindingMode: volumeBindingMode,
	}
}

func NormalizeCSIDriver(in storagev1.CSIDriver) CSIDriver {
	return CSIDriver{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}}
}

func storageClassName(spec *string, annotations map[string]string) string {
	if spec != nil {
		return *spec
	}
	if annotations == nil {
		return ""
	}
	return annotations["volume.beta.kubernetes.io/storage-class"]
}

func NormalizeEvent(in corev1.Event) Event {
	return Event{
		Metadata:           Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations},
		InvolvedKind:       in.InvolvedObject.Kind,
		InvolvedName:       in.InvolvedObject.Name,
		InvolvedUID:        string(in.InvolvedObject.UID),
		Type:               in.Type,
		Reason:             in.Reason,
		Message:            in.Message,
		Count:              in.Count,
		FirstTimestamp:     timestampPtr(in.FirstTimestamp),
		LastTimestamp:      timestampPtr(in.LastTimestamp),
		Source:             in.Source.Component,
		ReportingComponent: in.Source.Component,
	}
}

func NormalizeMutatingWebhookConfig(in admissionv1.MutatingWebhookConfiguration) WebhookConfig {
	return WebhookConfig{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}, Kind: "MutatingWebhookConfiguration"}
}

func NormalizeValidatingWebhookConfig(in admissionv1.ValidatingWebhookConfiguration) WebhookConfig {
	return WebhookConfig{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}, Kind: "ValidatingWebhookConfiguration"}
}

func NormalizeIngress(in networkingv1.Ingress) Ingress {
	refs := make([]string, 0)
	if in.Spec.DefaultBackend != nil && in.Spec.DefaultBackend.Service != nil {
		refs = append(refs, in.Spec.DefaultBackend.Service.Name)
	}
	for _, rule := range in.Spec.Rules {
		if rule.HTTP == nil {
			continue
		}
		for _, path := range rule.HTTP.Paths {
			if path.Backend.Service != nil {
				refs = append(refs, path.Backend.Service.Name)
			}
		}
	}
	return Ingress{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, ServiceRefs: uniqueStrings(refs)}
}

func NormalizeEndpointSlice(in discoveryv1.EndpointSlice) EndpointSlice {
	targets := make([]string, 0)
	for _, endpoint := range in.Endpoints {
		if endpoint.TargetRef != nil && endpoint.TargetRef.Kind == "Pod" {
			targets = append(targets, endpoint.TargetRef.Name)
		}
	}
	return EndpointSlice{
		Metadata:      Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations},
		ServiceName:   in.Labels[discoveryv1.LabelServiceName],
		PodTargetRefs: uniqueStrings(targets),
	}
}

func NormalizeNetworkPolicy(in networkingv1.NetworkPolicy) NetworkPolicy {
	types := make([]string, 0, len(in.Spec.PolicyTypes))
	for _, policyType := range in.Spec.PolicyTypes {
		types = append(types, string(policyType))
	}
	return NetworkPolicy{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, Selector: in.Spec.PodSelector.MatchLabels, Types: types}
}

func NormalizeHPA(in autoscalingv2.HorizontalPodAutoscaler) HPA {
	minReplicas := int32(1)
	if in.Spec.MinReplicas != nil {
		minReplicas = *in.Spec.MinReplicas
	}
	return HPA{
		Metadata:        Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations},
		ScaleTargetRef:  in.Spec.ScaleTargetRef.Kind + "/" + in.Spec.ScaleTargetRef.Name,
		MinReplicas:     minReplicas,
		MaxReplicas:     in.Spec.MaxReplicas,
		CurrentReplicas: in.Status.CurrentReplicas,
		DesiredReplicas: in.Status.DesiredReplicas,
	}
}

func NormalizePodDisruptionBudget(in policyv1.PodDisruptionBudget) PodDisruptionBudget {
	selector := map[string]string{}
	if in.Spec.Selector != nil {
		selector = in.Spec.Selector.MatchLabels
	}
	return PodDisruptionBudget{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Namespace: in.Namespace, Labels: in.Labels, Annotations: in.Annotations}, Selector: selector}
}

func NormalizeVolumeAttachment(in storagev1.VolumeAttachment) VolumeAttachment {
	volumeName := ""
	if in.Spec.Source.PersistentVolumeName != nil {
		volumeName = *in.Spec.Source.PersistentVolumeName
	}
	return VolumeAttachment{Metadata: Metadata{UID: string(in.UID), Name: in.Name, Labels: in.Labels, Annotations: in.Annotations}, VolumeName: volumeName, NodeName: in.Spec.NodeName}
}

func timestampPtr(value metav1.Time) *metav1.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
