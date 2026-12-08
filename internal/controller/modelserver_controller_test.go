/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
)

var _ = Describe("ModelServer controller", func() {
	var (
		ctx = context.Background()
		r   *ModelServerReconciler
	)
	BeforeEach(func() {
		r = &ModelServerReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
	})
	reconcileOnce := func(key types.NamespacedName) {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
	}

	It("creates an owned Deployment and Service", func() {
		key := createModelServer(ctx, "children")
		reconcileOnce(key)

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(2)))
		Expect(dep.Spec.Template.Spec.InitContainers).To(HaveLen(1))
		Expect(dep.Spec.Template.Spec.InitContainers[0].TerminationMessagePolicy).To(Equal(corev1.TerminationMessageFallbackToLogsOnError))
		Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("modelserver-onnx:dev"))
		Expect(dep.OwnerReferences).To(HaveLen(1))
		Expect(dep.OwnerReferences[0].Kind).To(Equal("ModelServer"))

		svc := &corev1.Service{}
		Expect(k8sClient.Get(ctx, key, svc)).To(Succeed())
		Expect(svc.Spec.Ports[0].Port).To(Equal(int32(8080)))
	})

	It("reports Ready once the Deployment has available replicas", func() {
		key := createModelServer(ctx, "ready")
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhasePending))

		// Play the Deployment controller: pretend both pods came up.
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Status.ObservedGeneration = dep.Generation
		dep.Status.Replicas, dep.Status.UpdatedReplicas = 2, 2
		dep.Status.ReadyReplicas, dep.Status.AvailableReplicas = 2, 2
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())

		reconcileOnce(key)
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseReady))
		Expect(ms.Status.AvailableReplicas).To(Equal(int32(2)))
		Expect(ms.Status.ObservedGeneration).To(Equal(ms.Generation))
		Expect(ms.Status.Endpoint).To(Equal("http://ready.default.svc:8080"))
		Expect(meta.IsStatusConditionTrue(ms.Status.Conditions, mlv1alpha1.TypeReady)).To(BeTrue())
	})

	It("reports Downloading while the init container runs", func() {
		key := createModelServer(ctx, "downloading")
		reconcileOnce(key)
		createPod(ctx, key.Name, corev1.ContainerStatus{Name: fetchContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}})
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseDownloading))
		Expect(meta.FindStatusCondition(ms.Status.Conditions, mlv1alpha1.TypeReady).Reason).To(Equal("Downloading"))
	})

	It("reports Failed when the download fails", func() {
		key := createModelServer(ctx, "dlfail")
		reconcileOnce(key)
		createPod(ctx, key.Name, corev1.ContainerStatus{
			Name:  fetchContainerName,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 22, Message: "curl: (22) The requested URL returned error: 404",
			}},
		})
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseFailed))
		c := meta.FindStatusCondition(ms.Status.Conditions, mlv1alpha1.TypeReady)
		Expect(c.Reason).To(Equal("DownloadFailed"))
		Expect(c.Message).To(ContainSubstring("404"))
		Expect(c.Message).To(ContainSubstring("exited with code 22"))
	})

	It("reports Ready when the download finished", func() {
		key := createModelServer(ctx, "dldone")
		reconcileOnce(key)
		createPod(ctx, key.Name, corev1.ContainerStatus{Name: fetchContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}})

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Status.ObservedGeneration = dep.Generation
		dep.Status.Replicas, dep.Status.UpdatedReplicas = 2, 2
		dep.Status.ReadyReplicas, dep.Status.AvailableReplicas = 2, 2
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseReady))
	})

	It("reports Ready when fully available despite a leftover downloading pod", func() {
		key := createModelServer(ctx, "leftover")
		reconcileOnce(key)
		createPod(ctx, key.Name, corev1.ContainerStatus{Name: fetchContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}})

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Status.ObservedGeneration = dep.Generation
		dep.Status.Replicas, dep.Status.UpdatedReplicas = 2, 2
		dep.Status.ReadyReplicas, dep.Status.AvailableReplicas = 2, 2
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseReady))
	})

	It("reports Failed on a ReplicaFailure condition", func() {
		key := createModelServer(ctx, "replicafail")
		reconcileOnce(key)

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Status.Conditions = []appsv1.DeploymentCondition{{
			Type: appsv1.DeploymentReplicaFailure, Status: corev1.ConditionTrue, Reason: "FailedCreate", Message: "exceeded quota",
		}}
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())
		reconcileOnce(key)

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		Expect(ms.Status.Phase).To(Equal(mlv1alpha1.PhaseFailed))
		c := meta.FindStatusCondition(ms.Status.Conditions, mlv1alpha1.TypeReady)
		Expect(c.Reason).To(Equal("ReplicaFailure"))
		Expect(c.Message).To(Equal("exceeded quota"))
	})

	It("changes the pod template when modelURI changes", func() {
		key := createModelServer(ctx, "rollout")
		reconcileOnce(key)
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		before := dep.Spec.Template.Annotations[modelHashAnnotation]

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		ms.Spec.ModelURI = "https://example.com/model-v2.onnx"
		Expect(k8sClient.Update(ctx, ms)).To(Succeed())
		reconcileOnce(key)

		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(dep.Spec.Template.Annotations[modelHashAnnotation]).NotTo(Equal(before))
	})

	It("is idempotent", func() {
		key := createModelServer(ctx, "idempotent")
		reconcileOnce(key)
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		rv := dep.ResourceVersion

		reconcileOnce(key)
		reconcileOnce(key)
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(dep.ResourceVersion).To(Equal(rv))
	})
})

func createModelServer(ctx context.Context, name string) types.NamespacedName {
	ms := &mlv1alpha1.ModelServer{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: testNamespace,
		},
		Spec: mlv1alpha1.ModelServerSpec{
			ModelURI: "https://example.com/model.onnx",
			Runtime:  mlv1alpha1.RuntimeONNX,
			Replicas: ptr.To[int32](2),
			// Port omitted on purpose: the CRD default (8080) is applied by envtest's API server.
		},
	}

	Expect(k8sClient.Create(ctx, ms)).To(Succeed())

	return types.NamespacedName{Name: name, Namespace: testNamespace}
}

// createPod creates a pod matching the ModelServer's labels with the given init container status.
func createPod(ctx context.Context, msName string, init corev1.ContainerStatus) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      msName + "-pod",
			Namespace: testNamespace,
			Labels:    labelsFor(&mlv1alpha1.ModelServer{ObjectMeta: metav1.ObjectMeta{Name: msName}}),
		},
		Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{Name: fetchContainerName, Image: "busybox"}},
			Containers:     []corev1.Container{{Name: "c", Image: "busybox"}},
		},
	}
	Expect(k8sClient.Create(ctx, pod)).To(Succeed())
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{init}
	Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
}

func TestDownloadState(t *testing.T) {
	pod := func(st corev1.ContainerStatus) corev1.Pod {
		st.Name = fetchContainerName

		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "p"},
			Status:     corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{st}},
		}
	}
	waiting := func(reason string) corev1.ContainerState {
		return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason, Message: "msg"}}
	}
	deleted := pod(corev1.ContainerStatus{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1}}})
	deleted.DeletionTimestamp = &metav1.Time{Time: time.Now()}

	tests := []struct {
		name        string
		pod         corev1.Pod
		downloading bool
		failSub     string
	}{
		{"running", pod(corev1.ContainerStatus{State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}), true, ""},
		{"PodInitializing", pod(corev1.ContainerStatus{State: waiting("PodInitializing")}), true, ""},
		{"CrashLoopBackOff with last termination", pod(corev1.ContainerStatus{
			State:                waiting("CrashLoopBackOff"),
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 22, Message: "404"}},
		}), false, "exited with code 22: 404"},
		{"CrashLoopBackOff without", pod(corev1.ContainerStatus{State: waiting("CrashLoopBackOff")}), false, "CrashLoopBackOff"},
		{"ImagePullBackOff", pod(corev1.ContainerStatus{State: waiting("ImagePullBackOff")}), false, "ImagePullBackOff): msg"},
		{"ErrImagePull", pod(corev1.ContainerStatus{State: waiting("ErrImagePull")}), false, "ErrImagePull): msg"},
		{"terminated 0", pod(corev1.ContainerStatus{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}), false, ""},
		{"terminated non-zero", pod(corev1.ContainerStatus{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 2, Message: "boom"}}}), false, "exited with code 2: boom"},
		{"deleting pod skipped", deleted, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			downloading, fail := downloadState([]corev1.Pod{tt.pod})
			if downloading != tt.downloading {
				t.Errorf("downloading = %v, want %v", downloading, tt.downloading)
			}
			if tt.failSub == "" && fail != "" || !strings.Contains(fail, tt.failSub) {
				t.Errorf("failMsg = %q, want substring %q", fail, tt.failSub)
			}
		})
	}
}

const testNamespace = "default"
