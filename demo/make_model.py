from sklearn.datasets import load_iris
from sklearn.linear_model import LogisticRegression
from skl2onnx import to_onnx

X, y = load_iris(return_X_y=True)
clf = LogisticRegression(max_iter=500).fit(X, y)

onx = to_onnx(clf, X[:1].astype("float32"), options={id(clf): {"zipmap": False}})

with open("demo/model.onnx", "wb") as f:
    f.write(onx.SerializeToString())
