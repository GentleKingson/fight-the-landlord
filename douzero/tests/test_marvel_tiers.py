"""Golden release acceptance. Run with MARVEL_INTEGRATION=1; never trains."""
import hashlib
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from src.marvel_backend import MarvelBackend, validate_model_config  # noqa: E402
import test_inference  # noqa: E402


@unittest.skipUnless(os.environ.get("MARVEL_INTEGRATION") == "1", "requires release bundle")
class TierTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        sys.path.insert(0, str(ROOT / "vendor/doudizhu"))
        import torch
        torch.set_num_threads(2)
        manifest = (ROOT / "tests/tiers_manifest.json").read_bytes()
        if hashlib.sha256(manifest).hexdigest() != "4c77f7894f03e0ea7adac6978af4c0dee4a1d7b0692c6467709a1df9d8a45ba0":
            raise ValueError("release tiers_manifest.json SHA-256 mismatch")
        cls.manifest = json.loads(manifest)
        cls.models = Path(os.environ.get("MARVEL_BUNDLE", ROOT / "models"))

    def test_release_weights_configs_and_games(self):
        import torch
        from marvel.config import deserialize_train_config
        from marvel.model import Agent
        for tier in ("L1", "L2", "L3", "L4"):
            spec = self.manifest["tiers"][tier]
            path = self.models / spec["artifact"]["relative_path"]
            with self.subTest(tier=tier):
                self.assertEqual(hashlib.sha256(path.read_bytes()).hexdigest(), spec["artifact"]["sha256"])
                checkpoint = torch.load(path, map_location="cpu", weights_only=True)
                cfg = deserialize_train_config(checkpoint["train_config"])
                agent = Agent(cfg)
                effective = validate_model_config(checkpoint, cfg, agent)
                agent.load_state_dict(checkpoint["agent_state_dict"], strict=True)
                actual = dict(effective, iteration=checkpoint["iteration"],
                              agent_params=sum(p.numel() for p in agent.parameters()))
                self.assertEqual(actual, spec["model"])
                # Exercise the production backend and existing full-game legality check
                # with each release policy, without changing role routing in production.
                with tempfile.TemporaryDirectory() as directory:
                    for role in ("landlord", "farmers"):
                        (Path(directory) / f"{role}.pt").symlink_to(path.resolve())
                    model = MarvelBackend(directory)
                for metadata in (model.metadata[role] for role in ("landlord", "farmers")):
                    self.assertEqual(metadata["model_config"], effective)
                    self.assertEqual(metadata["sha256"], spec["artifact"]["sha256"])
                    self.assertEqual(metadata["action_temp"], 0.0)
                test_inference.RealCheckpointTests().check_complete_game(model)
                from marvel.tests import test_difficulty_tiers_route_b_plus as upstream
                agent.eval().requires_grad_(False)
                with patch.object(upstream, "_make_small_cfg", return_value=cfg), patch.object(upstream, "Agent", return_value=agent):
                    upstream.test_sliding_window_full_vs_kvcache_and_prefill_parity(
                        cfg.model.attention_window, cfg.model.discard_channel_mask_mode)
                    if cfg.model.discard_channel_mask_mode != "none":
                        for packed in (False, True):
                            upstream.test_discard_channel_mask_invariance(
                                cfg.model.discard_channel_mask_mode, packed)
                if tier == "L4":
                    # Original policy omits tier controls. Explicit defaults must
                    # give bit-identical output with the same legacy weights.
                    from copy import deepcopy
                    explicit = deepcopy(checkpoint)
                    explicit["train_config"]["model"].update(
                        attention_window=0, discard_channel_mask_mode="none")
                    explicit_cfg = deserialize_train_config(explicit["train_config"])
                    explicit_agent = Agent(explicit_cfg).eval().requires_grad_(False)
                    explicit_agent.load_state_dict(checkpoint["agent_state_dict"], strict=True)
                    rollout = upstream._collect_real_rollout(batch_size=2, max_steps=28)
                    with torch.inference_mode():
                        self.assertTrue(torch.equal(
                            agent(rollout=rollout, use_cache=False).avail_probs,
                            explicit_agent(rollout=rollout, use_cache=False).avail_probs))
                from copy import deepcopy
                missing = deepcopy(checkpoint)
                del missing["train_config"]["model"]["history_dim"]
                with self.assertRaisesRegex(ValueError, "Missing required"):
                    validate_model_config(missing, cfg, agent)
                ignored = deepcopy(checkpoint)
                ignored["train_config"]["model"]["unknown_inference_control"] = 8
                with self.assertRaisesRegex(ValueError, "ignored"):
                    validate_model_config(ignored, cfg, agent)
                for key in ("attention_window", "discard_channel_mask_mode"):
                    with patch.object(agent, key, "ignored"):
                        with self.assertRaisesRegex(ValueError, key):
                            validate_model_config(checkpoint, cfg, agent)

    def test_yomi_strict_load(self):
        import torch
        from yomi.config import deserialize_train_config
        from yomi.model import BeliefDecoderConcat
        spec = self.manifest["tiers"]["L5"]["artifacts"]["belief"]
        path = self.models / spec["relative_path"]
        self.assertEqual(hashlib.sha256(path.read_bytes()).hexdigest(), spec["sha256"])
        checkpoint = torch.load(path, map_location="cpu", weights_only=True)
        cfg = deserialize_train_config(checkpoint["train_config"])
        model = BeliefDecoderConcat(game=cfg.game, model_cfg=cfg.model)
        model.load_state_dict(checkpoint["model_state_dict"], strict=True)
