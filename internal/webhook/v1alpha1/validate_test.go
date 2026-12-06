package v1alpha1

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	mlv1alpha1 "github.com/witq/modelserver-operator.git/api/v1alpha1"
)

func TestValidateModelServer(t *testing.T) {
	base := func() *mlv1alpha1.ModelServer {
		return &mlv1alpha1.ModelServer{
			ObjectMeta: metav1.ObjectMeta{Name: "m"},
			Spec:       mlv1alpha1.ModelServerSpec{ModelURI: "https://example.com/m.onnx", Runtime: mlv1alpha1.RuntimeONNX},
		}
	}
	tests := []struct {
		name     string
		mutate   func(*mlv1alpha1.ModelServer)
		wantErr  bool
		wantWarn bool
	}{
		{"valid https", func(*mlv1alpha1.ModelServer) {}, false, false},
		{"valid s3", func(m *mlv1alpha1.ModelServer) { m.Spec.ModelURI = "s3://bucket/m.onnx" }, false, false},
		{"ftp rejected", func(m *mlv1alpha1.ModelServer) { m.Spec.ModelURI = "ftp://x/m.onnx" }, true, false},
		{"no host", func(m *mlv1alpha1.ModelServer) { m.Spec.ModelURI = "https:///m.onnx" }, true, false},
		{"http warns", func(m *mlv1alpha1.ModelServer) { m.Spec.ModelURI = "http://x/m.onnx" }, false, true},
		{"custom needs image", func(m *mlv1alpha1.ModelServer) { m.Spec.Runtime = mlv1alpha1.RuntimeCustom }, true, false},
		{"negative replicas", func(m *mlv1alpha1.ModelServer) { m.Spec.Replicas = ptr.To[int32](-1) }, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms := base()
			tt.mutate(ms)
			warn, err := validateModelServer(ms)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if (len(warn) > 0) != tt.wantWarn {
				t.Fatalf("warnings = %v, wantWarn %v", warn, tt.wantWarn)
			}
		})
	}
}
