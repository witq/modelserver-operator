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
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
)

// ModelServerReconciler reconciles a ModelServer object
type ModelServerReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=ml.witek.org,resources=modelservers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ml.witek.org,resources=modelservers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=ml.witek.org,resources=modelservers/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=services,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the ModelServer object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *ModelServerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var ms mlv1alpha1.ModelServer

	// 1. Fetch. If it's gone, owner references let the garbage collector delete the children.
	if err := r.Get(ctx, req.NamespacedName, &ms); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// 2. Deployment. CreateOrUpdate does Get > mutate > Create or Update only if something changed.
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: ms.Name, Namespace: ms.Namespace}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		mutateDeployment(&ms, dep)

		return controllerutil.SetControllerReference(&ms, dep, r.Scheme)
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile deployment: %w", err)
	}
	log.Info("deployment reconciled", "operation", op)

	// 3. Service, same pattern.
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: ms.Name, Namespace: ms.Namespace}}
	op, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		mutateService(&ms, svc)

		return controllerutil.SetControllerReference(&ms, svc, r.Scheme)
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile service: %w", err)
	}

	return ctrl.Result{}, r.updateStatus(ctx, &ms, dep)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ModelServerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		// Only trigger on true changes and ignore status updates we can trigger ourselves
		For(&mlv1alpha1.ModelServer{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		// A change to a Deployment or Service we own enqueues its ModelServer
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Named("modelserver").
		Complete(r)
}

func (r *ModelServerReconciler) updateStatus(ctx context.Context, ms *mlv1alpha1.ModelServer, dep *appsv1.Deployment) error {
	desired := int32(1)
	if ms.Spec.Replicas != nil {
		desired = *ms.Spec.Replicas
	}

	ms.Status.AvailableReplicas = dep.Status.AvailableReplicas
	ms.Status.ObservedGeneration = ms.Generation
	ms.Status.Endpoint = fmt.Sprintf("http://%s.%s.svc:%d", ms.Name, ms.Namespace, ms.Spec.Port)

	cond := metav1.Condition{Type: mlv1alpha1.TypeReady, ObservedGeneration: ms.Generation}
	rolledOut := dep.Status.ObservedGeneration >= dep.Generation && dep.Status.UpdatedReplicas >= desired

	switch {
	case deploymentFailed(dep):
		ms.Status.Phase = mlv1alpha1.PhaseFailed
		cond.Status = metav1.ConditionFalse
		cond.Reason = "ProgressDeadlineExceeded"
		cond.Message = "Deployment stopped progressing; check init container logs for download errors"
	case desired == 0:
		ms.Status.Phase = mlv1alpha1.PhasePending
		cond.Status = metav1.ConditionFalse
		cond.Reason = "ScaledToZero"
		cond.Message = "replicas is 0"
	case rolledOut && dep.Status.Replicas >= desired:
		ms.Status.Phase = mlv1alpha1.PhaseReady
		cond.Status = metav1.ConditionTrue
		cond.Reason = "ModelServing"
		cond.Message = fmt.Sprintf("%d/%d replicas available", dep.Status.AvailableReplicas, desired)
	default:
		ms.Status.Phase = mlv1alpha1.PhasePending
		cond.Status, cond.Reason = metav1.ConditionFalse, "RollingOut"
		cond.Message = fmt.Sprintf("%d/%d replicas available", dep.Status.AvailableReplicas, desired)
	}

	// SetStatusCondition is noop unless the status actually changes
	meta.SetStatusCondition(&ms.Status.Conditions, cond)

	// Status subresource only. A conflict returns an error and controller-runtime requeues with backoff.
	return r.Status().Update(ctx, ms)
}

func deploymentFailed(dep *appsv1.Deployment) bool {
	for _, c := range dep.Status.Conditions {
		if c.Type == appsv1.DeploymentProgressing &&
			c.Status == corev1.ConditionFalse &&
			c.Reason == "ProgressDeadlineExceeded" {
			return true
		}
	}

	return false
}
