package v1alpha1

import (
	"net/url"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
)

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	schemeS3    = "s3"
)

func validateModelServer(ms *mlv1alpha1.ModelServer) (admission.Warnings, error) {
	var errs field.ErrorList
	var warnings admission.Warnings
	spec := field.NewPath("spec")

	u, err := url.Parse(ms.Spec.ModelURI)

	switch {
	case err != nil:
		errs = append(errs, field.Invalid(spec.Child("modelURI"), ms.Spec.ModelURI, err.Error()))
	case u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS && u.Scheme != schemeS3:
		errs = append(errs, field.NotSupported(spec.Child("modelURI"), u.Scheme, []string{schemeHTTP, schemeHTTPS, schemeS3}))
	case u.Host == "":
		errs = append(errs, field.Invalid(spec.Child("modelURI"), ms.Spec.ModelURI, "must include a host or bucket"))
	case u.Scheme == schemeHTTP:
		warnings = append(warnings, "modelURI uses plain http; prefer https")
	}

	if ms.Spec.Runtime == mlv1alpha1.RuntimeCustom && ms.Spec.Image == "" {
		errs = append(errs, field.Required(spec.Child("image"), "required when runtime is custom"))
	}
	// This is defensive: the CRD's Minimum=0 already rejects this before the webhook is called.
	if ms.Spec.Replicas != nil && *ms.Spec.Replicas < 0 {
		errs = append(errs, field.Invalid(spec.Child("replicas"), *ms.Spec.Replicas, "must be >= 0"))
	}

	if len(errs) > 0 {
		return warnings, apierrors.NewInvalid(
			schema.GroupKind{Group: mlv1alpha1.GroupVersion.Group, Kind: "ModelServer"}, ms.Name, errs)
	}
	return warnings, nil
}
