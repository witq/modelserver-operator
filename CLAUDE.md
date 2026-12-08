# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

@AGENTS.md covers the Kubebuilder rules: generated files you must not edit, scaffold markers, and when to run `make manifests generate`. Everything below is specific to this project.

## What this is

A Kubebuilder operator for the `ModelServer` CRD (`ml.witek.org/v1alpha1`, short name `ms`). Each `ModelServer` gets a Deployment and a Service. The pod's init container (curl) downloads `spec.modelURI` into an `emptyDir` at `/models`. The serving container then serves it. `serving/` holds the default ONNX serving image: a FastAPI app with `POST /predict` and `GET /healthz`. `demo/` holds the Iris demo models and the `make_model.py` that generates them.

Tool versions are pinned in `mise.toml` (go, kubectl, kubebuilder, kind).

## Commands

```bash
make test        # manifests + generate + fmt + vet, then unit/envtest tests (excludes test/e2e)
make lint        # golangci-lint (custom build via .custom-gcl.yml)
make lint-fix
make test-e2e    # creates/uses the kind cluster "modelserver-operator-test-e2e"
make run         # run the manager against the current kubeconfig
```

Run a single test (envtest needs `KUBEBUILDER_ASSETS`, so run `make setup-envtest` first):

```bash
KUBEBUILDER_ASSETS="$(bin/setup-envtest use -p path --bin-dir bin)" \
  go test ./internal/controller/ -ginkgo.focus "modelURI changes"
go test ./internal/webhook/v1alpha1/ -run TestValidateModelServer   # pure-function table tests, no envtest needed
```

To deploy to kind, also build the serving image and load it. The controller hardcodes `modelserver-onnx:dev` as the default image (`internal/controller/resources.go`). See the Quick start in README.md.

## Architecture

- `internal/controller/modelserver_controller.go`: `Reconcile` applies the desired children with `controllerutil.CreateOrUpdate`, then derives status (`phase`, `endpoint`, `availableReplicas`, `observedGeneration`, `Ready` condition) from the owned Deployment's status. It uses `Owns()` watches and `GenerationChangedPredicate` instead of `RequeueAfter` polling. It has no finalizer: children are cleaned up by owner references.
- `internal/controller/resources.go`: builds the desired Deployment and Service. A hash of `modelURI` goes into the pod-template annotation `ml.witek.org/model-hash` to force a rollout when the model changes. Custom images get a TCP probe instead of `/healthz`.
- `internal/webhook/v1alpha1/validate.go`: validation is a pure function (URI scheme http/https/s3, host present, `image` required for `runtime: custom`, warning on plain http). `modelserver_webhook.go` is a thin adapter around it. Single-field rules live as CRD markers in `api/v1alpha1/modelserver_types.go`.
- Controller tests call `Reconcile` directly and simulate Deployment status, because envtest runs no Deployment controller. They use unique object names per test.

Known trade-off: `CreateOrUpdate` with whole-slice assignment drops server-defaulted fields, which causes no-op updates. Server-side apply is on the roadmap (README).
