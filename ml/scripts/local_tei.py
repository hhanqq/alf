"""Замена TEI для разработки без Docker: тот же POST /embed и GET /health на sentence-transformers.

pip install sentence-transformers torch; python scripts/local_tei.py  # слушает :8081
"""
import torch
import uvicorn
from fastapi import FastAPI
from pydantic import BaseModel
from sentence_transformers import SentenceTransformer

model = SentenceTransformer("BAAI/bge-m3", device="cpu", model_kwargs={"torch_dtype": torch.bfloat16})
app = FastAPI()


class EmbedRequest(BaseModel):
    inputs: list[str] | str
    normalize: bool = True
    truncate: bool = True


@app.get("/health")
def health() -> str:
    return "ok"


@app.post("/embed")
def embed(req: EmbedRequest) -> list[list[float]]:
    texts = [req.inputs] if isinstance(req.inputs, str) else req.inputs
    return model.encode(texts, normalize_embeddings=req.normalize, batch_size=8).tolist()


if __name__ == "__main__":
    uvicorn.run(app, host="127.0.0.1", port=8081)
