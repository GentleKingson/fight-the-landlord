"""V3 inference with one mutable session per loaded difficulty."""

import json
from pathlib import Path
from threading import Lock
from time import monotonic

from .marvel_backend import (
    MAX_MOVE_STEPS, POSITIONS, action_to_cards, build_infoset_string, file_sha256,
)

TIERS = tuple(f"L{i}" for i in range(7))
SINGLE = ("novice", "beginner", "casual", "intermediate", "expert")
DUAL = {"model_landlord": "policy_landlord.gguf", "model_peasant": "policy_peasant.gguf"}


def load_tier(directory, tier):
    if tier not in TIERS:
        raise ValueError("AI_TIER must be L0 through L6")
    manifest = json.loads((directory / "tiers_manifest_gguf.json").read_text())
    if manifest["schema_version"] != "gguf-1.0":
        raise ValueError("Unsupported GGUF manifest schema")
    spec = manifest["tiers"][tier]
    if tier == "L6":
        mode = "kagami_hybrid"
        files = dict(DUAL, model_critic="critic.gguf", model_belief="yomi.gguf")
    elif tier == "L5":
        mode, files = "pure_policy_dual", DUAL
    else:
        mode, files = "pure_policy", {"model": SINGLE[int(tier[1])] + ".gguf"}
    if spec["mode"] != mode or any(spec[key] != name for key, name in files.items()):
        raise ValueError(f"Unexpected model mapping for {tier}")
    hashes = {}
    for name in files.values():
        digest = file_sha256(directory / name)
        if digest != manifest["files"][name]["sha256"]:
            raise ValueError(f"SHA-256 mismatch for {name}")
        hashes[name] = digest
    return spec, {"tier": tier, "mode": mode, "sha256": hashes, "quant_mode": manifest["quant_mode"]}


class GgmlBackend:
    def __init__(self, model_dir, tier):
        directory = Path(model_dir)
        spec, self.metadata = load_tier(directory, tier)
        import ddz_ggml
        import nanopokerlib

        self.game = nanopokerlib.doudizhu
        self.hybrid = tier == "L6"
        if self.hybrid:
            from ddz_ggml_l6 import GgmlL6HybridEngine
            # Match the upstream single-core arena and leave CPU time for the game.
            self.engine = GgmlL6HybridEngine(directory, n_threads=1, endgame_threads=1)
            self.metadata.update(searches=0, timeouts=0, steps=0)
        else:
            paths = [spec["model"]] if tier != "L5" else list(DUAL.values())
            self.engine = ddz_ggml.AgentSession(
                *(str(directory / name) for name in paths),
                controls_json=json.dumps(spec["policy_controls"]),
            )

    def act(self, data, *, deadline=None):
        infoset = build_infoset_string(data)
        player = POSITIONS.index(data["position"])
        self.engine.reset()
        pending = ""
        # Leave time for HTTP and Go's final rule check within the 5s client timeout.
        if deadline is None:
            deadline = monotonic() + 4
        for _ in range(MAX_MOVE_STEPS):
            decoded = self.game.parse_infoset_str(infoset, pending)
            actions = decoded.last_available_actions
            if actions.player_id != player:
                raise ValueError("AI seat mismatch")
            names = decoded.last_available_action_strs
            obs = decoded.observations
            tokens, channels = obs.tokens, obs.channels
            args = dict(avail_tokens=actions.tokens, avail_weights=actions.weights,
                        avail_is_commit=actions.is_commit)
            if not pending:
                # Replay public history once. A negative player updates KV without scoring.
                for row, features in zip(tokens[:-1], channels[:-1], strict=True):
                    if self.hybrid:
                        # Keep the upstream search seed in sync with the replayed step count.
                        self.engine.act_step(player_id=-1, obs_tokens=row, obs_channels=features,
                                             allow_search=False, **args)
                    else:
                        self.engine.step(-1, row, features, **args, apply_controls=False)
            if self.hybrid:
                self.engine.max_wall_ms = max(0.1, (deadline - monotonic()) * 1000)
                result = self.engine.act_step(
                    player_id=player, obs_tokens=tokens[-1], obs_channels=channels[-1],
                    infoset_str=infoset, pending_action=pending, avail_action_strs=names,
                    obs_prefix_acting=tokens[:, player, :], **args,
                )
                self.metadata["steps"] += 1
                self.metadata["searches"] += int(result["used_search"])
                self.metadata["timeouts"] += int(result["timed_out"])
            else:
                result = self.engine.step(player, tokens[-1], channels[-1], **args)
            index = result["chosen_idx"]
            if not 0 <= index < len(names) or actions.weights[index] <= 0:
                raise ValueError("GGML selected an unavailable action")
            pending = names[index]
            if actions.is_commit[index]:
                return action_to_cards(pending)
        raise RuntimeError("GGML did not commit a complete move")


class TierPool:
    """Serialize mutable KV state, keeping ordinary moves independent of L6 search."""

    def __init__(self, model_dir, default_tier, tiers):
        if default_tier not in tiers:
            raise ValueError("Default AI tier unavailable")
        self.default_tier = default_tier
        self.engines = {tier: GgmlBackend(model_dir, tier) for tier in tiers}
        self.policy_lock = Lock()
        self.search_lock = Lock()

    @property
    def metadata(self):
        return {
            **self.engines[self.default_tier].metadata,
            "tiers": {tier: engine.metadata for tier, engine in self.engines.items()},
        }

    def decide(self, tier, data):
        lock = self.search_lock if tier == "L6" else self.policy_lock
        deadline = monotonic() + 4
        if not lock.acquire(timeout=3):
            raise TimeoutError("AI queue full")
        try:
            return self.engines[tier].act(data, deadline=deadline)
        finally:
            lock.release()
