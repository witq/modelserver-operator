package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

const (
	models              = "models"
	modelDir            = "/models"
	modelFile           = "/models/model.onnx"
	onnxImage           = "modelserver-onnx:dev"
	curlImage           = "curlimages/curl:8.23.0"
	awsCLIImage         = "amazon/aws-cli:2.43.2"
	modelHashAnnotation = "ml.witek.org/model-hash"
	fetchContainerName  = "fetch-model"
)

// Managed-by label, used to select Pods in the cache and map them back to a ModelServer.
const (
	ManagedByKey   = "app.kubernetes.io/managed-by"
	ManagedByValue = "modelserver-operator"
)

func labelsFor(ms *mlv1alpha1.ModelServer) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":     "modelserver",
		"app.kubernetes.io/instance": ms.Name,
		ManagedByKey:                 ManagedByValue,
	}
}

func mutateDeployment(ms *mlv1alpha1.ModelServer, dep *appsv1.Deployment) {
	labels := labelsFor(ms)

	dep.Labels = labels
	// spec.selector is immutable, so ony set it on create.
	if dep.CreationTimestamp.IsZero() {
		dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
	}
	dep.Spec.Replicas = ms.Spec.Replicas

	t := &dep.Spec.Template
	t.Labels = labels
	t.Spec.Volumes = []corev1.Volume{
		{
			Name: models,
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
	}
	t.Spec.InitContainers = []corev1.Container{fetchContainer(ms)}
	t.Spec.Containers = []corev1.Container{serverContainer(ms)}
	t.Annotations = map[string]string{
		modelHashAnnotation: modelHash(ms.Spec.ModelURI),
	}
}

func fetchContainer(ms *mlv1alpha1.ModelServer) corev1.Container {
	c := corev1.Container{
		Name: fetchContainerName,
		Env: []corev1.EnvVar{
			{
				Name:  "MODEL_URI",
				Value: ms.Spec.ModelURI,
			},
		},
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      models,
				MountPath: modelDir,
			},
		},
	}

	// Surface curl's error text in Terminated.Message
	c.TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError

	if strings.HasPrefix(ms.Spec.ModelURI, "s3://") {
		c.Image = awsCLIImage
		c.Command = []string{"sh", "-c", `aws s3 cp "$MODEL_URI" ` + modelFile}
	} else {
		c.Image = curlImage
		c.Command = []string{"sh", "-c", "curl -fsSL --retry 3 -o " + modelFile + ` "$MODEL_URI"`}
	}

	return c
}

func serverContainer(ms *mlv1alpha1.ModelServer) corev1.Container {
	image := ms.Spec.Image
	if image == "" {
		image = onnxImage
	}

	// The onnx image exposes /healthz but we need a backup tcp probe for custom images
	probe := corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString("http")}}
	if ms.Spec.Runtime == mlv1alpha1.RuntimeONNX {
		probe = corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/healthz", Port: intstr.FromString("http")}}
	}

	return corev1.Container{
		Name:  "server",
		Image: image,
		Ports: []corev1.ContainerPort{
			{
				Name:          "http",
				ContainerPort: ms.Spec.Port,
			},
		},
		Env: []corev1.EnvVar{
			{
				Name:  "MODEL_PATH",
				Value: modelFile,
			},
			{
				Name:  "PORT",
				Value: strconv.Itoa(int(ms.Spec.Port)),
			},
		},
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      models,
				MountPath: modelDir,
				ReadOnly:  true,
			},
		},
		Resources: ms.Spec.Resources,
		ReadinessProbe: &corev1.Probe{
			ProbeHandler:  probe,
			PeriodSeconds: 5,
		},
	}
}

func mutateService(ms *mlv1alpha1.ModelServer, svc *corev1.Service) {
	labels := labelsFor(ms)

	svc.Labels = labels
	// Dont touch spec.clusterIP, it's immutable and set by the API server.
	svc.Spec.Selector = labels
	svc.Spec.Ports = []corev1.ServicePort{
		{
			Name:       "http",
			Port:       ms.Spec.Port,
			TargetPort: intstr.FromString("http"),
		},
	}
}

func modelHash(uri string) string {
	sum := sha256.Sum256([]byte(uri))

	return hex.EncodeToString(sum[:])[:12]
}
