"""Release checks shared by golden export and tier acceptance; no production routing."""
import json
from pathlib import Path

from src.marvel_backend import file_sha256, validate_model_config

ROOT = Path(__file__).resolve().parents[1]
UPSTREAM_REVISION = "81218773c12d5de4fd27d14309831c766429c6d4"
MANIFEST_SHA256 = "4c77f7894f03e0ea7adac6978af4c0dee4a1d7b0692c6467709a1df9d8a45ba0"


def load_release_manifest():
    path = ROOT / "tests/tiers_manifest.json"
    if file_sha256(path) != MANIFEST_SHA256:
        raise ValueError("release tiers_manifest.json SHA-256 mismatch")
    return json.loads(path.read_text())


def load_release_policy(models, spec):
    import torch
    from marvel.config import deserialize_train_config
    from marvel.model import Agent

    path = Path(models) / spec["artifact"]["relative_path"]
    if not path.is_file():
        raise FileNotFoundError(f"Release weight missing: {path}")
    if file_sha256(path) != spec["artifact"]["sha256"]:
        raise ValueError(f"Release weight SHA-256 mismatch: {path}")
    checkpoint = torch.load(path, map_location="cpu", weights_only=True)
    cfg = deserialize_train_config(checkpoint["train_config"])
    if cfg is None or cfg.game_name != "doudizhu" or cfg.model.architecture != "v1.3":
        raise ValueError(f"Unsupported checkpoint configuration: {path}")
    agent = Agent(cfg)
    effective = validate_model_config(checkpoint, cfg, agent)
    for name, tensor in checkpoint["agent_state_dict"].items():
        if not bool(torch.isfinite(tensor).all()):
            raise ValueError(f"Non-finite release weight: {path}: {name}")
    agent.load_state_dict(checkpoint["agent_state_dict"], strict=True)
    actual = dict(effective, iteration=checkpoint["iteration"],
                  agent_params=sum(p.numel() for p in agent.parameters()))
    if actual != spec["model"]:
        raise ValueError(f"Release model configuration mismatch: {path}: {actual!r}")
    return checkpoint, cfg, agent.eval().requires_grad_(False), effective
