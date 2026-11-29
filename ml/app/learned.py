"""Learned-ранкер релевантности (catboost): те же 34 признака, что в scripts/train_ltr.py.

Один источник правды для feature-вектора: train_ltr.collect и Ranker в проде
обязаны давать идентичный x — иначе модель в проде увидит сдвиг распределения.

Артефакт: ml/models/learned_ranker.cbm + meta.json (roles, SEM, порог, версия).
"""

import json
from datetime import datetime
from pathlib import Path

import numpy as np

from . import scoring as S
from .scoring import ScoreInput, SemanticRange
from .taxonomy import EVENT_TYPES

LINKS = ["direct", "conditional", "none"]

MODEL_DIR = Path(__file__).resolve().parents[1] / "models"


def extract(e: dict, cosine: float, trust: float, published_at: datetime,
            features: dict, role: str, now: datetime, sem: SemanticRange,
            roles: list[str]) -> tuple[list[float], dict, bool]:
    """Вектор признаков пары (новость×компания×роль) + breakdown формулы + admitted.
    Идентичен scripts/train_ltr.py::collect — менять только вместе."""
    inp = ScoreInput(e, cosine, trust, published_at)
    b, admitted = S.score(inp, features, role, now, sem)
    comp = b["components"]
    age_h = max(0.0, (now - published_at).total_seconds() / 3600)
    rec = S.recency_of(age_h)
    geo = e.get("geography") or {}
    x = [comp["factor"], comp["sector"], comp["geo"], comp["semantic"], comp["importance"],
         comp["trust"], comp["recency"], float(admitted), cosine, trust, rec,
         float(e.get("importance") or 0), len(e.get("factors") or []), len(e.get("markets") or []),
         len(e.get("countries") or []), len(e.get("key_facts") or []),
         float(e.get("effective_date") is not None),
         len(geo.get("region_codes") or []),
         float((geo.get("scope") or "") == "limited"),
         float((geo.get("scope") or "") == "federal")]
    x += [1.0 if b["link"] == l else 0.0 for l in LINKS]
    x += [1.0 if role == r else 0.0 for r in roles]
    # v4: n_currencies + event_type one-hot (сигнал на prod-holdout: AUC 0.907->0.921,
    # nDCG@5 0.765->0.817). Порядок должен совпадать с scripts/feat_aug_v4.py.
    x += [float(len(e.get("currencies") or []))]
    et = e.get("event_type") or ""
    x += [1.0 if et == t else 0.0 for t in EVENT_TYPES]
    return x, b, admitted


class LearnedRanker:
    """CatBoost Logloss поверх extract(): p(релевантно grade>=1) для пары."""

    def __init__(self, model_path: Path | str | None = None, meta_path: Path | str | None = None):
        meta_path = Path(meta_path) if meta_path else MODEL_DIR / "learned_ranker.meta.json"
        model_path = Path(model_path) if model_path else MODEL_DIR / "learned_ranker.cbm"
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        self.roles: list[str] = meta["roles"]
        self.sem = SemanticRange(*meta["sem"])
        self.min_p: float = float(meta.get("min_p", 0.3))
        self.version: str = meta.get("version", "?")
        from catboost import CatBoostClassifier
        self.model = CatBoostClassifier()
        self.model.load_model(str(model_path))

    @classmethod
    def available(cls) -> bool:
        return (MODEL_DIR / "learned_ranker.cbm").exists() and (MODEL_DIR / "learned_ranker.meta.json").exists()

    def predict(self, x: list[float]) -> float:
        return float(self.model.predict_proba(np.asarray([x], dtype=float))[0, 1])

    def predict_many(self, xs: list[list[float]]) -> list[float]:
        if not xs:
            return []
        return self.model.predict_proba(np.asarray(xs, dtype=float))[:, 1].tolist()

    def score_pair(self, e: dict, cosine: float, trust: float, published_at: datetime,
                   features: dict, role: str, now: datetime) -> tuple[float, dict, bool]:
        """p(релевантно), breakdown формулы (для explainability), admitted формулы."""
        x, b, admitted = extract(e, cosine, trust, published_at, features, role, now, self.sem, self.roles)
        return self.predict(x), b, admitted
