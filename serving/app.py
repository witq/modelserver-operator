import os
from contextlib import asynccontextmanager

import numpy as np
import onnxruntime as ort
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

MODEL_PATH = os.environ.get("MODEL_PATH", "/models/model.onnx")

session: ort.InferenceSession | None = None


@asynccontextmanager
async def lifespan(app: FastAPI):
    global session
    session = ort.InferenceSession(MODEL_PATH, providers=["CPUExecutionProvider"])
    yield


app = FastAPI(lifespan=lifespan)


class PredictRequest(BaseModel):
    inputs: list[list[float]]


@app.get("/healthz")
def healthz():
    if session is None:
        raise HTTPException(status_code=503, detail="model not loaded")

    return {"status": "ok"}


@app.post("/predict")
def predict(request: PredictRequest):
    name = session.get_inputs()[0].name
    outputs = session.run(None, {name: np.array(request.inputs, dtype=np.float32)})

    return {"outputs": [o.tolist() for o in outputs]}
