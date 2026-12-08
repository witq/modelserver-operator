# modelserver-operator

This is a simple Kubernetes operator for serving ML models. It is based on a custom resource called `ModelServer` or `ms` and an operator that manages it. It creates Deployments and Services for the model, downloads the model into each pod and reports readiness. It also handles model updates by rolling out new versions on `spec.modelURI` changes.

![demo](docs/demo.gif)

Built with [Kubebuilder](https://book.kubebuilder.io/) and controller-runtime.

## What it does

```yaml
apiVersion: ml.witek.org/v1alpha1
kind: ModelServer
metadata:
  name: iris
spec:
  modelURI: "https://github.com/witq/modelserver-operator/raw/refs/heads/main/demo/model.onnx"
  runtime: "onnx"
  replicas: 2
```

```console
$ kubectl get ms
NAME   PHASE   AVAILABLE   ENDPOINT                       AGE
iris   Ready   2           http://iris.default.svc:8080   1m
```

For each `ModelServer` the operator manages:

- **A Deployment.** Each pod has an init container that downloads `modelURI` into a shared `emptyDir`. The serving container then loads the model from `/models` and exposes `POST /predict` and `GET /healthz`.
- **A Service** in front of the pods, listeningon `spec.port`.
- **Status:** `phase`, `endpoint`, `availableReplicas`, `observedGeneration` and a `Ready` condition. `phase` is one of `Pending`, `Downloading`, `Ready` or `Failed`; precedence is: progress deadline exceeded (`Failed`), scaled to zero, `Ready` (current pod template fully rolled out and all replicas available), then a failed download (`Failed`/`DownloadFailed`, with curl's error or the image-pull reason in the message, even while old pods still serve), `Downloading`, a Deployment `ReplicaFailure` such as a quota rejection (`Failed`/`ReplicaFailure`), and otherwise `Pending`/`RollingOut`.

Deleting the `ModelServer` deletes everything it created.

## Spec

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `modelURI` | string | required | Where to download the model from. `http`, `https` or `s3` (public buckets only for now). |
| `runtime` | `onnx` \| `custom` | `onnx` | `onnx` uses the bundled FastAPI + onnxruntime server. `custom` requires `image`. |
| `image` | string | | Serving image override. Required when `runtime: custom`. |
| `replicas` | int32 | `1` | Number of pods in the deployment. `0` scales to zero. |
| `port` | int32 | `8080` | Container and Service port, 1 to 65535. |
| `resources` | ResourceRequirements | | Passed to the serving container. |

The API server rejects invalid values (negative replicas, out-of-range ports, unknown runtimes) through CRD validation. A validating webhook adds the checks that need code: a parseable URI with an allowed scheme, and `image` being required for `runtime: custom`. It also warns on plain `http`.

## Quick start (kind)

Requirements: Go, Docker, kubectl, kind, Kubebuilder. Tested versions are listed below.

```bash
kind create cluster --name ml

# cert-manager provides the webhook's TLS certificate
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml

# Build the serving image and the operator, load both into kind
docker build -t modelserver-onnx:dev serving/
kind load docker-image modelserver-onnx:dev --name ml
make docker-build IMG=modelserver-operator:dev
kind load docker-image modelserver-operator:dev --name ml

make deploy IMG=modelserver-operator:dev
kubectl apply -f config/samples/ml_v1alpha1_modelserver.yaml
kubectl get ms -w
```

Call the model:

```bash
kubectl port-forward svc/iris 8080:8080 &
curl -s localhost:8080/predict -H 'content-type: application/json' \
  -d '{"inputs": [[5.1, 3.5, 1.4, 0.2], [6.7, 3.0, 5.2, 2.3]]}'
```

Roll out a new model version:

```bash
kubectl patch ms iris --type merge -p '{"spec":{"modelURI":"https://github.com/witq/modelserver-operator/raw/refs/heads/main/demo/model-v2.onnx"}}'
kubectl rollout status deploy/iris
```

Clean up with `kubectl delete ms iris`, then `make undeploy`.

## The demo model

The demo serves a logistic regression trained on the [Iris dataset](https://en.wikipedia.org/wiki/Iris_flower_data_set) and exported to ONNX (`demo/make_model.py`, about 1 KB). It was picked because the model doesn't matter here: the operator is the point.

- **Input:** one row per flower, four measurements in cm: `[sepal length, sepal width, petal length, petal width]`.
- **Output:** `outputs[0]` is the predicted class per row (0 = setosa, 1 = versicolor, 2 = virginica). `outputs[1]` holds the three class probabilities per row.

The serving image (`serving/`) is a short FastAPI app. It loads the model with onnxruntime at startup and only reports healthy once the model has loaded.

## Design notes

**Idempotent reconcile.** The reconciler computes the desired Deployment and Service the `ModelServer` should own and applies them with `controllerutil.CreateOrUpdate`. Repeated reconciles don't change the Deployment's `resourceVersion`.

**Owner references, no finalizer.** Every child gets a controller owner reference, so Kubernetes garbage collection deletes it along with its `ModelServer`. A finalizer is only needed to clean up state outside the cluster, and this operator creates none. The same owner references power `Owns()` watches: deleting or editing a child re-triggers the reconcile, which puts it back.

**Event-driven status, no polling.** Status is computed from the owned Deployment. When pods become available, the Deployment's status changes and that enqueues the `ModelServer`, so there's no `RequeueAfter`. `Ready` is only true once the Deployment controller has observed its latest spec and enough updated replicas are available. Because the readiness probe hits `/healthz`, "available" means the model actually loaded, not just that the process started.

**`observedGeneration`.** Status records the `metadata.generation` it was computed from, so clients can tell a fresh status from a stale one after a spec change. Status is written only through the status subresource, and the controller ignores its own status-only updates via `GenerationChangedPredicate`.

**Rollouts on model change.** A hash of `modelURI` goes into a pod-template annotation (`ml.witek.org/model-hash`), so a new model always means a rolling update. Although the URI is also in the pod env, which would trigger one anyway, the annotation makes the intent explicit.

**Validation.** Single-field rules live in CRD markers. The webhook handles URI parsing and cross-field rules. Simple cross-field rules could also be `x-kubernetes-validations`; I used a webhook to practise the pattern and because URL parsing reads better in Go.

**Least-privilege RBAC.** Generated from `+kubebuilder:rbac` markers: the `ModelServer` resource and its status, Deployments and Services, nothing else. The `finalizers` permission is still required, because owner references with `blockOwnerDeletion` need it.

**Known trade-off: CreateOrUpdate and defaults.** Assigning whole slices (containers, ports) drops fields the API server defaults, such as `imagePullPolicy` and `protocol`. `CreateOrUpdate` then sees a difference and sends an update that the API server turns into a no-op. Server-side apply would fix it and is on the roadmap.

## Testing

```bash
make test
```

- **Controller tests** run against [envtest](https://book.kubebuilder.io/reference/envtest), a real kube-apiserver and etcd with the CRDs installed. They call `Reconcile` directly and cover child creation and ownership, the `Downloading` and `DownloadFailed` states (init container states simulated on Pod objects), the `Ready` transition (with Deployment status simulated, since envtest has no Deployment controller), rollout on `modelURI` change, and idempotency.
- **Webhook rules** are a pure function with a table test: allowed and rejected schemes, missing host, the plain-http warning, `custom` without `image`, negative replicas.

The tests use unique names and simulate the status they need.

## Roadmap

- [ ] Server-side apply instead of `CreateOrUpdate`
- [x] `Downloading` phase and download errors surfaced from init container status
- [ ] Optional HPA from `spec.autoscaling`, without fighting it over `replicas`

## Tested with

| Tool | Version |
| --- | --- |
| kubebuilder | v4.16.0 |
| go | 1.26.10 |
| kind | v0.33.0 |
| controller-runtime | v0.25.0 |
| kubectl | v1.37 |
