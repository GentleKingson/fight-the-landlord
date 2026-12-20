"""Adapter for GentleKingson/doudizhu MARVEL v1.3 policies and optional Yomi 2.0 endgame search.

Uses the original model, nanopokerlib encoder and direct-policy decoder. No
observation tensors are guessed from weight shapes. MARVEL_ROOT must point to
the pinned source installed by scripts/setup-marvel.sh or Dockerfile.marvel.
"""
from collections import Counter
from dataclasses import asdict
import hashlib
import os
from pathlib import Path
import sys
from threading import BoundedSemaphore
from zlib import crc32

from .inference import legal_actions_for_request

POSITIONS = ("landlord", "landlord_down", "landlord_up")
CODES = ("L", "P1", "P2")
RANKS = dict(zip([*range(3, 15), 17, 20, 30], "3456789TJQKA2BR"))


# Sequence start, main group and up to five individual wings in a 20-card hand.
MAX_MOVE_STEPS = 7
RANK_BY_SYMBOL = {symbol: rank for rank, symbol in RANKS.items()}


def action_to_cards(action):
    return [] if action == "PASS" else sorted(RANK_BY_SYMBOL[symbol] for symbol in action)


def cards_to_string(cards):
    return "".join(RANKS[c] for c in sorted(cards)) or "PASS"


class InvalidGameState(ValueError):
    """The public history cannot describe the submitted hand."""


def build_infoset_string(data):
    """Only own private cards and public history; never sample opponent hands."""
    position = POSITIONS.index(data["position"])
    history = data.get("card_play_action_seq") or []
    if len(history) % 3 != position:
        raise InvalidGameState("history does not end at the requested player's turn")
    bottom = data.get("bottom_cards") or []
    if len(bottom) != 3:
        raise InvalidGameState("MARVEL requires all three public landlord cards")
    initial = Counter(data["hand"])
    for move in history[position::3]:
        initial.update(move)
    if position == 0:
        initial.subtract(bottom)
    if any(n < 0 for n in initial.values()) or sum(initial.values()) != 17:
        raise InvalidGameState("inconsistent hand, bottom cards or action history")
    segments = [f"{CODES[position]}+{cards_to_string(list(initial.elements()))}",
                f"L+{cards_to_string(bottom)}"]
    segments.extend(f"{CODES[i % 3]}-{cards_to_string(move or [])}" for i, move in enumerate(history))
    return "|".join(segments)


def validate_model_config(checkpoint, cfg, agent):
    """Reject inference fields dropped by an incompatible upstream checkout.

    The two tier controls were absent in legacy checkpoints; upstream defaults
    (global attention, no discard mask) remain valid for those checkpoints.
    """
    raw = checkpoint["train_config"]["model"]
    effective = asdict(cfg.model)
    legacy_optional = {"attention_window", "discard_channel_mask_mode"}
    missing = effective.keys() - raw.keys() - legacy_optional
    if missing:
        raise ValueError(f"Missing required model configuration fields: {sorted(missing)}")
    for key, value in raw.items():
        if key not in effective or effective[key] != value:
            raise ValueError(f"model.{key} missing, ignored or inconsistent: {value!r}")
    for key, default in (("attention_window", 0), ("discard_channel_mask_mode", "none")):
        expected = raw.get(key, default)
        if effective.get(key) != expected or getattr(agent, key, None) != expected:
            raise ValueError(f"model.{key} not applied by upstream: expected {expected!r}")
    if asdict(agent.model_cfg) != effective:
        raise ValueError("Agent model configuration differs from deserialized configuration")
    return effective


class MarvelBackend:
    # Both roles and all HTTP workers share the same CPU budget.
    _inference_slots = BoundedSemaphore(2)

    def __init__(self, model_dir):
        root = Path(os.environ.get("MARVEL_ROOT", Path(__file__).resolve().parents[1] / "vendor" / "doudizhu"))
        if not (root / "marvel" / "model").is_dir():
            raise RuntimeError("MARVEL source missing; run scripts/setup-marvel.sh or use Dockerfile.marvel")
        sys.path.insert(0, str(root))
        import torch
        from marvel.config import deserialize_train_config
        from marvel.model import Agent
        from kagami.connectors.marvel import MarvelModel
        from kagami.games import DoudizhuInferenceEngine, DoudizhuInferenceEngineConfig

        torch.set_num_threads(max(1, int(os.environ.get("TORCH_NUM_THREADS", "2"))))
        self.engines = {}
        self.search_engines = {}
        policies = {}
        role_models = {}
        self.metadata = {}
        for role in ("landlord", "farmers"):
            path = Path(model_dir) / f"{role}.pt"
            digest = file_sha256(path)
            if digest not in policies:
                checkpoint = torch.load(path, map_location="cpu", weights_only=True)
                cfg = deserialize_train_config(checkpoint["train_config"])
                if cfg is None or cfg.game_name != "doudizhu" or cfg.model.architecture != "v1.3":
                    raise ValueError(f"Unsupported checkpoint configuration: {path.name}")
                agent = Agent(cfg)
                effective = validate_model_config(checkpoint, cfg, agent)
                agent.load_state_dict(checkpoint["agent_state_dict"], strict=True)
                agent.eval().requires_grad_(False)
                model = MarvelModel(_agent=agent, _game=cfg.game, _device=torch.device("cpu"))
                engine = DoudizhuInferenceEngine(
                    policy_model=model, game=cfg.game,
                    cfg=DoudizhuInferenceEngineConfig(action_temp=0.0))
                policies[digest] = (engine, model, cfg.game, checkpoint.get("iteration"),
                                    effective, sum(p.numel() for p in agent.parameters()))
            engine, model, game, iteration, effective, parameters = policies[digest]
            self.engines[role] = engine
            role_models[role] = (model, game)
            self.metadata[role] = {"file": path.name, "sha256": digest,
                                   "architecture": "v1.3", "iteration": iteration,
                                   "model_config": effective, "game_name": "doudizhu",
                                   "action_temp": 0.0, "parameters": parameters}

        yomi_path = Path(model_dir) / "yomi.pt"
        self.metadata["yomi"] = {"file": yomi_path.name, "loaded": False}
        if yomi_path.is_file():
            from kagami.connectors.yomi import YomiBeliefModel
            belief = YomiBeliefModel.load_from_checkpoint(
                checkpoint=yomi_path, device="cpu", game=game, use_static_cache=False)
            self.metadata["yomi"].update(
                loaded=True, sha256=file_sha256(yomi_path), architecture=belief.train_config.model.architecture)
            searches = {}
            for role, engine in self.engines.items():
                key = id(engine)
                if key not in searches:
                    searches[key] = EndgameDecision(
                        game=role_models[role][1], policy_model=role_models[role][0], belief_model=belief)
                self.search_engines[role] = searches[key]

    def act(self, data, *, legal_actions=None):
        if legal_actions is None:
            legal_actions = legal_actions_for_request(data)
        if len(legal_actions) == 1:
            return legal_actions[0]
        if not self._inference_slots.acquire(timeout=3):
            raise TimeoutError("AI queue full")
        try:
            role = "landlord" if data["position"] == "landlord" else "farmers"
            infoset = build_infoset_string(data)
            search = self.search_engines.get(role)
            if search is not None and search.should_trigger(infoset):
                action = search.act(infoset)
            else:
                action = self.engines[role].act_batch(infoset_strs=[infoset])[0]
        finally:
            self._inference_slots.release()
        return action_to_cards(action)


def file_sha256(path):
    with path.open("rb") as weight_file:
        return hashlib.file_digest(weight_file, "sha256").hexdigest()


class EndgameDecision:
    """Resolve a committed move using one belief sample across pending stages."""

    def __init__(self, *, game, policy_model, belief_model):
        from kagami.search.endgame_solver import EndgameExactSearchEngine
        from kagami.search.pending_policy import PendingPolicyQueryService

        self.belief = belief_model
        self.query = PendingPolicyQueryService(game=game, policy_model=policy_model)
        self.solver = EndgameExactSearchEngine(
            game=game, policy_model=policy_model, belief_model=belief_model,
            policy_query_service=self.query, critic_model=None, device="cpu",
            aggregation="kl_anchored", search_beta=2.0, win_reward_weight=0.5,
            num_particles=8, max_nodes=150000, num_threads=4,
            endgame_total_cards=24, action_temp=0.0)

    def should_trigger(self, infoset):
        return self.solver.should_trigger(infoset)

    def act(self, infoset):
        seed = crc32(infoset.encode()) & 0x7FFFFFFF
        histories = [sample.history_str for sample in self.belief.sample_determinized_histories(
            infoset_strs=[infoset], num_samples=8, temperature=1.0, seed=seed)[0]]
        # The root player does not change while choosing the wings of a move.
        root_player = CODES.index(infoset.split("+", 1)[0])
        pending = ""
        for _ in range(MAX_MOVE_STEPS):
            result = self.solver.solve_with_particles(
                infoset_str=infoset, pending_action=pending,
                pending_eval=self.query.evaluate_pending_policy(
                    infoset_str=infoset, pending_action=pending),
                root_player_id=root_player, belief_histories=histories, seed=seed)
            row = result.policy_prob
            chosen = int(row.probs.argmax().item())
            pending = str(row.action_strs[chosen])
            if bool(row.is_commit[chosen].item()):
                return pending
        raise RuntimeError("Endgame search did not produce a committed move")
