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

package v1alpha1

import (
	"context"

	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
)

// nolint:unused
// log is for logging in this package.
var modelserverlog = logf.Log.WithName("modelserver-resource")

// SetupModelServerWebhookWithManager registers the webhook for ModelServer in the manager.
func SetupModelServerWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, &mlv1alpha1.ModelServer{}).
		WithValidator(&ModelServerValidator{}).
		Complete()
}

// TODO(user): EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!

// TODO(user): change verbs to "verbs=create;update;delete" if you want to enable deletion validation.
// NOTE: If you want to customise the 'path', use the flags '--defaulting-path' or '--validation-path'.
// +kubebuilder:webhook:path=/validate-ml-witek-org-v1alpha1-modelserver,mutating=false,failurePolicy=fail,sideEffects=None,groups=ml.witek.org,resources=modelservers,verbs=create;update,versions=v1alpha1,name=vmodelserver-v1alpha1.kb.io,admissionReviewVersions=v1

// ModelServerValidator struct is responsible for validating the ModelServer resource
// when it is created, updated, or deleted.
//
// NOTE: The +kubebuilder:object:generate=false marker prevents controller-gen from generating DeepCopy methods,
// as this struct is used only for temporary operations and does not need to be deeply copied.
type ModelServerValidator struct {
	// TODO(user): Add more fields as needed for validation
}

// ValidateCreate implements admission.Validator so a webhook will be registered for the type ModelServer.
func (v *ModelServerValidator) ValidateCreate(_ context.Context, obj *mlv1alpha1.ModelServer) (admission.Warnings, error) {
	modelserverlog.Info("Validation for ModelServer upon creation", "name", obj.GetName())

	return validateModelServer(obj)
}

// ValidateUpdate implements admission.Validator so a webhook will be registered for the type ModelServer.
func (v *ModelServerValidator) ValidateUpdate(_ context.Context, oldObj, newObj *mlv1alpha1.ModelServer) (admission.Warnings, error) {
	modelserverlog.Info("Validation for ModelServer upon update", "name", newObj.GetName())

	return validateModelServer(newObj)
}

// ValidateDelete implements admission.Validator so a webhook will be registered for the type ModelServer.
func (v *ModelServerValidator) ValidateDelete(_ context.Context, obj *mlv1alpha1.ModelServer) (admission.Warnings, error) {
	modelserverlog.Info("Validation for ModelServer upon deletion", "name", obj.GetName())

	return nil, nil
}
