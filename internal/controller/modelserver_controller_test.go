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

	It("changes the pod template when modelURI changes", func() {
		key := createModelServer(ctx, "rollout")
		reconcileOnce(key)
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		before := dep.Spec.Template.Annotations["ml.witek.dev/model-hash"]

		ms := &mlv1alpha1.ModelServer{}
		Expect(k8sClient.Get(ctx, key, ms)).To(Succeed())
		ms.Spec.ModelURI = "https://example.com/model-v2.onnx"
		Expect(k8sClient.Update(ctx, ms)).To(Succeed())
		reconcileOnce(key)

		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(dep.Spec.Template.Annotations["ml.witek.dev/model-hash"]).NotTo(Equal(before))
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
			Namespace: "default",
		},
		Spec: mlv1alpha1.ModelServerSpec{
			ModelURI: "https://example.com/model.onnx",
			Runtime:  mlv1alpha1.RuntimeONNX,
			Replicas: ptr.To[int32](2),
			// Port omitted on purpose: the CRD default (8080) is applied by envtest's API server.
		},
	}

	Expect(k8sClient.Create(ctx, ms)).To(Succeed())

	return types.NamespacedName{Name: name, Namespace: "default"}
}
