"""Offline, CPU/FP32 MARVEL references for a future C++/GGML implementation."""
import argparse
from importlib.metadata import version
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
from unittest.mock import patch

import numpy as np

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from src.marvel_backend import file_sha256  # noqa: E402
from tools.marvel_release import (  # noqa: E402
    MANIFEST_SHA256, UPSTREAM_REVISION, load_release_manifest, load_release_policy,
)

FORMAT_VERSION = "marvel-reference-v1"


def tensor_metadata(arrays):
    result = {}
    for name, array in arrays.items():
        if array.dtype.kind not in "biuf" or not np.isfinite(array).all():
            raise ValueError(f"Unsupported dtype or non-finite reference tensor: {name}")
        result[name] = {"dtype": array.dtype.str, "shape": list(array.shape)}
    return result


def write_reference(directory, metadata, arrays):
    """Write an immutable pair; a failed export must not replace an older baseline."""
    descriptors = tensor_metadata(arrays)
    metadata = dict(metadata, format_version=FORMAT_VERSION, tensors=descriptors)
    # Validate JSON before creating any output (NaN/Infinity are forbidden here too).
    json.dumps(metadata, allow_nan=False)
    directory = Path(directory)
    directory.mkdir(parents=True, exist_ok=False)
    np.savez_compressed(directory / "tensors.npz", **arrays)
    metadata["npz_sha256"] = file_sha256(directory / "tensors.npz")
    (directory / "metadata.json").write_text(
        json.dumps(metadata, ensure_ascii=False, indent=2, allow_nan=False) + "\n")


def read_reference(directory):
    """Read without pickle and reject format, archive, dtype or shape drift."""
    directory = Path(directory)
    metadata = json.loads((directory / "metadata.json").read_text())
    json.dumps(metadata, allow_nan=False)
    if metadata["format_version"] != FORMAT_VERSION:
        raise ValueError("Unsupported reference format_version")
    if file_sha256(directory / "tensors.npz") != metadata["npz_sha256"]:
        raise ValueError("Reference tensors.npz SHA-256 mismatch")
    with np.load(directory / "tensors.npz", allow_pickle=False) as archive:
        arrays = {name: archive[name] for name in archive.files}
    if tensor_metadata(arrays) != metadata["tensors"]:
        raise ValueError("Reference tensor metadata mismatch")
    return metadata, arrays


def cache_prefix_lengths(window):
    lengths = {16, 17, 32}
    if window:
        lengths.update((window - 1, window, window + 1))
    return sorted(lengths)


def collect_samples(game, seed, window):
    """Use the tier test's EnvBatch + seed+17 random-legal trajectory recipe.

    Keep semantic history via nanopokerlib's live tracker instead of inventing
    infosets from tensors. Stop once coverage is met, not after a full-game test.
    """
    lengths = cache_prefix_lengths(window)
    required = {"seat_0", "seat_1", "seat_2", "pass", "main", "wings"}
    required.update(f"prefix_{length}" for length in lengths)
    seen, samples = set(), []
    for offset in range(8):
        trajectory_seed = seed + offset
        rng = np.random.default_rng(trajectory_seed + 17)
        envs = game.EnvBatch(1)
        step = envs.reset(trajectory_seed)
        history, pending = "", ""
        for tick in range(160):
            history = envs.advance_history_strs([history])[0]
            # reset() marks the initial chance frame terminal as an episode
            # boundary. Only a subsequent terminal frame ends this trajectory.
            if tick > 0 and bool(step.is_terminal[0]):
                break
            weights = np.asarray(step.available_actions.weights)[0]
            valid = np.flatnonzero(weights > 0)
            if not valid.size:
                raise ValueError("Real trajectory has no legal action")
            if int(step.player_ids[0]) >= 0:
                infoset = game.infoset_str_from_history_str(history)
                decoded = game.parse_infoset_str(infoset, pending)
                indices = np.flatnonzero(np.asarray(decoded.last_available_actions.weights) > 0)
                actions = [decoded.last_available_action_strs[i] for i in indices]
                commits = np.asarray(decoded.last_available_actions.is_commit, dtype=bool)[indices]
                count = len(decoded.player_ids)
                flags = {f"seat_{int(step.player_ids[0])}"}
                flags.update(f"prefix_{length}" for length in lengths if length < count)
                if "PASS" in actions:
                    flags.add("pass")
                if not commits.all():
                    flags.add("main")
                if pending:
                    flags.add("wings")
                if (flags & required) - seen:
                    samples.append({"infoset": infoset, "pending_action": pending,
                                    "trajectory_seed": trajectory_seed, "trajectory_step": tick,
                                    "coverage": sorted(flags & required)})
                    seen.update(flags & required)
                if required <= seen:
                    return samples, sorted(seen)
                strings = envs.get_available_action_strs()[0]
            chosen = int(rng.choice(valid))
            if int(step.player_ids[0]) >= 0:
                pending = ("" if bool(step.available_actions.is_commit[0, chosen])
                           else str(strings[chosen]))
            tokens = np.asarray(step.available_actions.tokens)[0, chosen].copy()
            step = envs.step(game.actions_from_np(tokens[None]))
    raise ValueError(f"Reference coverage incomplete for seed {seed}: {sorted(required - seen)}")


def slice_rollout(rollout, start, end):
    from marvel.model.tensordict import TensorDict
    return TensorDict(
        {key: (value - start).clamp(min=0, max=end - start) if key == "num_steps"
         else value[:, start:end] for key, value in rollout.items()},
        batch_size=[1], device=rollout.device)


def allocate_cache(agent):
    import torch
    from marvel.model import KVCache
    config = agent.decoder.config
    return KVCache(agent.decoder_n_layers, agent.num_players,
                   max_ctx_len=agent.max_game_horizon,
                   num_heads=config.num_attention_heads,
                   head_dim=config.hidden_size // config.num_attention_heads,
                   dtype=torch.float32, device="cpu", sliding_window=False)


def save_cache(arrays, prefix, cache):
    # Export initialized entries only; seq_lens masks unused slots per player.
    length = int(cache.seq_lens.max())
    arrays[f"{prefix}.keys"] = cache.keys[:, :, :, :length].numpy().copy()
    arrays[f"{prefix}.values"] = cache.values[:, :, :, :length].numpy().copy()
    arrays[f"{prefix}.seq_lens"] = cache.seq_lens.numpy().copy()


def export_stage(agent, game, infoset, pending, arrays, prefix):
    import torch
    from marvel.runtime.rollout_conversion import history_batch_to_rollout

    batch = game.parse_infoset_strs([infoset], [pending])
    decoded = list(batch)[0]
    rollout, _, _, commits, _ = history_batch_to_rollout(
        history_batch=batch, device=torch.device("cpu"),
        pad_token_id=int(game.PAD_TOKEN), prefix_mode="ignore")
    length = int(rollout["num_steps"][0])
    valid = torch.nonzero(rollout["avail_weights"][0, length - 1] > 0).flatten()
    if not valid.numel():
        raise ValueError("Reference stage has no valid actions")
    for name, value in rollout.items():
        arrays[f"{prefix}.input.{name}"] = value.numpy().copy()

    # AgentOutput exposes probabilities only. Observe its 3D policy softmax
    # input, without reimplementing the vocab/fused logit path. Attention uses
    # 4D scores. This patch exists only during this offline, single-threaded call.
    softmax, captured = torch.softmax, []

    def observe_logits(tensor, *args, **kwargs):
        if tensor.ndim == 3:
            captured.append(tensor[0, length - 1, valid].clone())
        return softmax(tensor, *args, **kwargs)

    with patch.object(torch, "softmax", side_effect=observe_logits):
        full = agent(rollout=rollout, use_cache=False).avail_probs
    if len(captured) != 1:
        raise ValueError("Pinned Agent policy softmax contract changed")
    probabilities = full[0, length - 1, valid]
    logits = probabilities.float().clamp(min=1e-9).log()
    arrays[f"{prefix}.valid_indices"] = valid.numpy()
    arrays[f"{prefix}.is_commit"] = commits[0, valid.numpy()].astype(bool)
    arrays[f"{prefix}.pre_softmax_logits"] = captured[0].numpy()
    arrays[f"{prefix}.policy_logits"] = logits.numpy()
    arrays[f"{prefix}.probabilities"] = probabilities.numpy()
    from kagami.core.common import softmax_policy_probs
    decision_probs = softmax_policy_probs(logits, temperature=0.0)
    arrays[f"{prefix}.decision_probabilities"] = decision_probs.numpy()

    checkpoints = [p for p in cache_prefix_lengths(agent.attention_window) if p < length]
    step_cache = allocate_cache(agent)
    for t in range(length):
        step_out = agent(rollout=slice_rollout(rollout, t, t + 1),
                         use_cache=True, past_key_values=step_cache)
        if t + 1 in checkpoints:
            save_cache(arrays, f"{prefix}.checkpoint_{t + 1}.step_cache", step_cache)
    arrays[f"{prefix}.step_probabilities"] = step_out.avail_probs[0, 0, valid].numpy()
    save_cache(arrays, f"{prefix}.step_cache", step_cache)

    for prefill_length in checkpoints:
        checkpoint_prefix = f"{prefix}.checkpoint_{prefill_length}"
        prefill_cache = allocate_cache(agent)
        agent(rollout=slice_rollout(rollout, 0, prefill_length), use_cache=True,
              past_key_values=prefill_cache, cache_only=True)
        save_cache(arrays, f"{checkpoint_prefix}.prefill_cache", prefill_cache)
        for t in range(prefill_length, length):
            prefill_out = agent(rollout=slice_rollout(rollout, t, t + 1),
                                use_cache=True, past_key_values=prefill_cache)
        arrays[f"{checkpoint_prefix}.probabilities"] = prefill_out.avail_probs[0, 0, valid].numpy()
        save_cache(arrays, f"{checkpoint_prefix}.continued_cache", prefill_cache)
    for name in ["step_probabilities", *(f"checkpoint_{p}.probabilities" for p in checkpoints)]:
        difference = np.abs(arrays[f"{prefix}.{name}"] - probabilities.numpy())
        if not np.isfinite(difference).all() or float(difference.max()) >= 1e-5:
            raise ValueError(f"KVCache probability parity failed: {prefix}.{name}")

    actions = [str(decoded.last_available_action_strs[i]) for i in valid.tolist()]
    chosen = int(decision_probs.argmax())
    return {"tensor_prefix": prefix, "pending_action": pending,
            "player_id": int(rollout["player_ids"][0, length - 1]),
            "num_steps": length, "cache_prefix_lengths": checkpoints,
            "actions": actions, "chosen_index": chosen,
            "chosen_action": actions[chosen],
            "chosen_is_commit": bool(commits[0, int(valid[chosen])])}


def export_tier(directory, models, spec, tier, seed):
    import torch
    from kagami.connectors.marvel import MarvelModel
    from kagami.search.horizon import resolve_max_game_horizon
    from kagami.search.pending_policy import PendingPolicyQueryService

    _, cfg, agent, effective = load_release_policy(models, spec)
    samples, coverage = collect_samples(cfg.game, seed, cfg.model.attention_window)
    model = MarvelModel(_agent=agent, _game=cfg.game, _device=torch.device("cpu"))
    query = PendingPolicyQueryService(game=cfg.game, policy_model=model)
    arrays = {}
    keep = agent._channel_keep_mask
    arrays["channel_keep_mask"] = (np.ones(agent.num_channels, dtype=np.float32) if keep is None
                                    else keep.numpy().copy())
    depth_limit = resolve_max_game_horizon(cfg.game)
    with torch.inference_mode():
        for index, sample in enumerate(samples):
            pending, stages = sample["pending_action"], []
            for stage_index in range(depth_limit + 1):
                stage = export_stage(agent, cfg.game, sample["infoset"], pending,
                                     arrays, f"sample_{index}.stage_{stage_index}")
                stages.append(stage)
                pending = stage["chosen_action"]
                if stage["chosen_is_commit"]:
                    break
            else:
                raise ValueError("Reference pending-action expansion exceeded MAX_GAME_HORIZON")
            committed = query.sample_committed_actions_batch(
                infoset_strs=[sample["infoset"]], initial_pending_actions=[sample["pending_action"]],
                action_temp=0.0, seed=seed)[0]
            if pending != committed:
                raise ValueError("Reference decision differs from upstream direct-policy decoder")
            sample.update(stages=stages, committed_action=committed)
    metadata = {
        "upstream_revision": UPSTREAM_REVISION, "manifest_sha256": MANIFEST_SHA256,
        "tier": tier, "model_sha256": spec["artifact"]["sha256"],
        "model_file": spec["artifact"]["relative_path"], "model": spec["model"],
        "effective_model_config": effective, "seed": seed, "coverage": coverage,
        "encoding": {"action_encoder_mode": cfg.action_encoder_mode,
                     "resolved_action_encoder_mode": agent._action_encoder_mode,
                     "use_sparse_encoding": cfg.use_sparse_encoding,
                     "pad_token": agent.pad_token_id, "num_tokens": agent.num_tokens,
                     "channels_bitpacked": False},
        "cache": {"max_ctx_len": agent.max_game_horizon, "sliding_window": False,
                  "num_players": agent.num_players, "prefix_mode": "ignore"},
        "runtime": {"python": platform.python_version(), "torch": torch.__version__,
                    "numpy": np.__version__, "nanopokerlib": version("nanopokerlib"),
                    "device": "cpu", "threads": 2, "dtype": "float32",
                    "matmul_precision": torch.get_float32_matmul_precision(), "amp": False},
        "action_temp": 0.0, "samples": samples,
    }
    write_reference(directory, metadata, arrays)
    read_reference(directory)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="new export directory; --verify reads an existing tier directory")
    parser.add_argument("--tiers", nargs="+", choices=("L1", "L2", "L3", "L4"), default=["L1", "L2", "L3", "L4"])
    parser.add_argument("--models", type=Path, default=Path(os.environ.get("MARVEL_BUNDLE", ROOT / "models")))
    parser.add_argument("--seed", type=int, default=20269999)
    parser.add_argument("--verify", action="store_true", help="validate JSON/NPZ only, without weights or upstream")
    args = parser.parse_args()
    if args.verify:
        metadata, arrays = read_reference(args.output)
        print(f"Verified {metadata['format_version']}: {len(arrays)} tensors")
        return
    if args.seed < 0 or args.seed > 2**31 - 25:
        parser.error("seed must be in [0, 2147483623]")
    if args.output.exists():
        parser.error(f"output already exists: {args.output}")
    upstream = Path(os.environ.get("MARVEL_ROOT", ROOT / "vendor/doudizhu")).resolve()
    revision = subprocess.check_output(["git", "-C", str(upstream), "rev-parse", "HEAD"], text=True).strip()
    dirty = subprocess.check_output(
        ["git", "-C", str(upstream), "status", "--porcelain", "--untracked-files=no"], text=True)
    if revision != UPSTREAM_REVISION or dirty:
        raise ValueError(f"MARVEL_ROOT must be a clean checkout of {UPSTREAM_REVISION}")
    if not version("nanopokerlib").endswith(f"+g{UPSTREAM_REVISION[:7]}"):
        raise ValueError("nanopokerlib build revision mismatch; run scripts/setup-marvel.sh")
    sys.path.insert(0, str(upstream))
    import torch
    torch.set_num_threads(2)
    torch.set_float32_matmul_precision("highest")
    torch.manual_seed(args.seed)
    manifest = load_release_manifest()
    for tier in dict.fromkeys(args.tiers):
        export_tier(args.output / tier, args.models, manifest["tiers"][tier], tier, args.seed)
        print(f"Exported {tier}: {args.output / tier}")


if __name__ == "__main__":
    main()
