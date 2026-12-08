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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// Runtime selects the serving image when spec.image is empty
// +kubebuilder:validation:Enum=onnx;custom
type Runtime string

const (
	RuntimeONNX   Runtime = "onnx"
	RuntimeCustom Runtime = "custom"
)

// Phase is a human friendly summary. Conditions are the real contract.
// +kubebuilder:validation:Enum=Pending;Downloading;Ready;Failed
type Phase string

const (
	PhasePending     Phase = "Pending"
	PhaseDownloading Phase = "Downloading"
	PhaseReady       Phase = "Ready"
	PhaseFailed      Phase = "Failed"
)

// TypeReady is the condition type the controller maintains.
const TypeReady = "Ready"

// ModelServerSpec defines the desired state of ModelServer
type ModelServerSpec struct {
	// ModelURI is where the init container downloads the model from.
	// Scheme is checked in webhook for better error messages than regex failure.
	// +kubebuilder:validation:MinLength=1
	// +required
	ModelURI string `json:"modelURI"`

	// +kubebuilder:default=onnx
	// +optional
	Runtime Runtime `json:"runtime,omitempty"`

	// Image overrides the default runtime serving image. Required if runtime is custom.
	// +optional
	Image string `json:"image,omitempty"`

	// Pointer so that a 0 (scale to no replicas) is different from "not set".
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:default=1
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +kubebuilder:default=8080
	// +optional
	Port int32 `json:"port,omitempty"`

	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
}

// ModelServerStatus defines the observed state of ModelServer.
type ModelServerStatus struct {
	// +optional
	Phase Phase `json:"phase,omitempty"`
	// +optional
	Endpoint string `json:"endpoint,omitempty"`
	// +optional
	AvailableReplicas int32 `json:"availableReplicas,omitempty"`
	// ObservedGeneration is metadata.generation from which the status has been computed.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions represent the current state of the ModelServer resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// ModelServer is the Schema for the modelservers API
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=ms
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Available",type=integer,JSONPath=`.status.availableReplicas`
// +kubebuilder:printcolumn:name="Endpoint",type=string,JSONPath=`.status.endpoint`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type ModelServer struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ModelServer
	// +required
	Spec ModelServerSpec `json:"spec"`

	// status defines the observed state of ModelServer
	// +optional
	Status ModelServerStatus `json:"status,omitzero"`
}

// ModelServerList contains a list of ModelServer
// +kubebuilder:object:root=true
type ModelServerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ModelServer `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &ModelServer{}, &ModelServerList{})
		return nil
	})
}
