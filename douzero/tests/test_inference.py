from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import random
import sys
import tempfile
from threading import Barrier, Event
import unittest
from unittest import mock
from types import SimpleNamespace

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from src.inference import get_legal_card_play_actions
from src.marvel_backend import build_infoset_string, EndgameDecision, MarvelBackend, POSITIONS


def opening():
    cards = [rank for rank in [*range(3, 15), 17] for _ in range(4)] + [20, 30]
    random.Random(42).shuffle(cards)
    return cards, {
        "position": "landlord",
        "hand": sorted(cards[:20]),
        "bottom_cards": cards[17:20],
        "card_play_action_seq": [],
        "num_cards_left": dict(zip(POSITIONS, [20, 17, 17])),
        "must_play": True,
    }


class ObservationTests(unittest.TestCase):
    def test_infoset_initial_hand_excludes_bottom_and_opponents(self):
        _, data = opening()
        text = build_infoset_string(data)
        private, public = text.split("|")
        self.assertEqual(len(private.split("+")[1]), 17)
        self.assertEqual(len(public.split("+")[1]), 3)

    def test_rejects_wrong_turn_and_missing_history(self):
        _, data = opening()
        data["position"] = "landlord_up"
        with self.assertRaises(ValueError):
            build_infoset_string(data)
        data["position"] = "landlord"
        data["hand"].pop()
        with self.assertRaises(ValueError):
            build_infoset_string(data)

    def test_pass_history_and_bombs_are_preserved(self):
        data = {
            "position": "landlord",
            "hand": [rank for rank in range(4, 8) for _ in range(4)],
            "bottom_cards": [7, 7, 7],
            "card_play_action_seq": [[3, 3, 3, 3], [], []],
        }
        text = build_infoset_string(data)
        self.assertTrue(text.endswith("|L-3333|P1-PASS|P2-PASS"))

    def test_farmers_share_policy(self):
        class Engine:
            def act_batch(self, **kwargs):
                return ["PASS"]

        model = MarvelBackend.__new__(MarvelBackend)
        model.engines = {"farmers": Engine()}
        model.search_engines = {}
        cards, data = opening()
        data.update(
            position="landlord_down",
            hand=cards[20:37],
            card_play_action_seq=[[cards[0]]],
        )
        self.assertEqual(model.act(data), [])
        data.update(
            position="landlord_up",
            hand=cards[37:],
            card_play_action_seq=[[cards[0]], []],
        )
        self.assertEqual(model.act(data), [])


class EndgameTests(unittest.TestCase):
    def test_single_action_skips_all_models_and_history(self):
        model = MarvelBackend.__new__(MarvelBackend)
        self.assertEqual(model.act({"position": "landlord", "hand": [3]}), [3])
        self.assertEqual(model.act({"position": "landlord", "hand": [3],
                                   "must_play": False, "last_move": [4]}), [])

    def test_search_threshold_and_missing_yomi_fallback(self):
        _, data = opening()
        model = MarvelBackend.__new__(MarvelBackend)
        engine = mock.Mock()
        engine.act_batch.return_value = ["3"]
        model.engines = {"landlord": engine}
        model.search_engines = {}
        self.assertEqual(model.act(data), [3])
        search = mock.Mock()
        search.act.return_value = "4"
        model.search_engines["landlord"] = search
        search.should_trigger.return_value = False
        self.assertEqual(model.act(data), [3])
        search.act.assert_not_called()
        search.should_trigger.return_value = True
        self.assertEqual(model.act(data), [4])
        search.act.assert_called_once_with(build_infoset_string(data))

    def test_search_limits_concurrency_and_releases_slots_on_error(self):
        _, data = opening()
        model = MarvelBackend.__new__(MarvelBackend)
        started = Barrier(3, timeout=5)
        finish = Event()

        def hold_search(infoset):
            started.wait()
            if not finish.wait(timeout=8):
                self.fail("search was not released")
            raise ValueError("search failed")

        search = mock.Mock()
        search.act.side_effect = hold_search
        model.search_engines = {"landlord": search}
        engine = mock.Mock()
        engine.act_batch.return_value = ["3"]
        model.engines = {"landlord": engine}
        with ThreadPoolExecutor(max_workers=2) as workers:
            pending = [workers.submit(model.act, data) for _ in range(2)]
            try:
                started.wait()
                search.should_trigger.return_value = False
                with self.assertRaisesRegex(TimeoutError, "^AI queue full$"):
                    model.act(data)
                engine.act_batch.assert_not_called()
            finally:
                finish.set()
            for future in pending:
                with self.assertRaisesRegex(ValueError, "search failed"):
                    future.result(timeout=5)
        self.assertEqual(model.act(data), [3])

    def test_pending_move_reuses_particles(self):
        decision = EndgameDecision.__new__(EndgameDecision)
        decision.belief = mock.Mock()
        decision.belief.sample_determinized_histories.return_value = [
            [SimpleNamespace(history_str=f"particle-{i}") for i in range(8)]]
        decision.query = mock.Mock()
        decision.solver = mock.Mock()

        def row(action, commit):
            probs = mock.Mock()
            probs.argmax.return_value.item.return_value = 0
            flag = mock.Mock()
            flag.item.return_value = commit
            return SimpleNamespace(policy_prob=SimpleNamespace(
                probs=probs, action_strs=[action], is_commit=[flag]))

        decision.solver.solve_with_particles.side_effect = [row("333+", False), row("3334", True)]
        self.assertEqual(decision.act("P1+333456"), "3334")
        decision.belief.sample_determinized_histories.assert_called_once()
        calls = decision.solver.solve_with_particles.call_args_list
        self.assertEqual([c.kwargs["pending_action"] for c in calls], ["", "333+"])
        self.assertIs(calls[0].kwargs["belief_histories"], calls[1].kwargs["belief_histories"])
        self.assertEqual(calls[1].kwargs["root_player_id"], 1)


@unittest.skipUnless(
    os.environ.get("MARVEL_INTEGRATION") == "1",
    "requires pinned source and role weights",
)
class RealCheckpointTests(unittest.TestCase):
    def test_missing_yomi_loads_only_policy(self):
        weights = Path(__file__).resolve().parents[1] / "models"
        with tempfile.TemporaryDirectory() as directory:
            for role in ("landlord", "farmers"):
                (Path(directory) / f"{role}.pt").symlink_to(weights / f"{role}.pt")
            model = MarvelBackend(directory)
            self.assertFalse(model.metadata["yomi"]["loaded"])
            self.assertEqual(model.search_engines, {})
            self.assertIs(model.engines["landlord"], model.engines["farmers"])
            _, data = opening()
            self.assertIn(model.act(data), get_legal_card_play_actions(data["hand"], []))

    def test_real_endgame_and_node_budget_fallback(self):
        model = MarvelBackend(Path(__file__).resolve().parents[1] / "models")
        cards, data = opening()
        hands = [sorted(cards[:20]), sorted(cards[20:37]), sorted(cards[37:])]
        history, last, last_seat = [], [], 0
        rng = random.Random(7)
        for turn in range(180):
            seat = turn % 3
            must_play = not last or last_seat == seat or history[-2:] == [[], []]
            legal = get_legal_card_play_actions(hands[seat], [] if must_play else last)
            if sum(map(len, hands)) <= 24 and len(legal) > 1:
                data.update(position=POSITIONS[seat], hand=hands[seat],
                            card_play_action_seq=history, last_move=last,
                            must_play=must_play,
                            num_cards_left={p: len(hands[i]) for i, p in enumerate(POSITIONS)})
                role = "landlord" if seat == 0 else "farmers"
                search = model.search_engines[role]
                self.assertTrue(search.should_trigger(build_infoset_string(data)))
                with mock.patch.object(search.solver, "solve_with_particles",
                                       wraps=search.solver.solve_with_particles) as solve:
                    self.assertIn(model.act(data), legal)
                    self.assertGreater(solve.call_count, 0)
                # Force the upstream solver's no-critic prior fallback.
                search.solver._max_nodes = 1
                results = []
                original_solve = search.solver.solve_with_particles

                def capture(original_solve=original_solve, results=results, **kwargs):
                    result = original_solve(**kwargs)
                    results.append(result)
                    return result

                with mock.patch.object(search.solver, "solve_with_particles", side_effect=capture):
                    self.assertIn(model.act(data), legal)
                self.assertTrue(any(result.used_fallback for result in results))
                return
            # Keep every player alive until a useful endgame fixture is reached.
            choices = [action for action in legal if len(action) < len(hands[seat])]
            action = rng.choice(choices or legal)
            for card in action:
                hands[seat].remove(card)
            history.append(action)
            if action:
                last, last_seat = action, seat
            if not hands[seat]:
                break
        self.fail("could not reach a nontrivial endgame")

    def test_complete_game_with_both_uploaded_policies(self):
        model = MarvelBackend(Path(__file__).resolve().parents[1] / "models")
        self.assertIs(model.engines["landlord"], model.engines["farmers"])
        self.assertTrue(model.metadata["yomi"]["loaded"])
        search = model.search_engines["landlord"]
        infoset = "L+3456789TJQKA23456|L+789"
        self.assertFalse(search.should_trigger(infoset))
        # Public history, rather than untrusted request counts, determines the boundary.
        self.assertFalse(search.should_trigger(infoset + "|L-3456789TJQKA2|P1-3456789TJQKA2|P2-345"))
        self.assertTrue(search.should_trigger(infoset + "|L-3456789TJQKA2|P1-3456789TJQKA2|P2-3456"))
        self.check_complete_game(model)

    def check_complete_game(self, model):
        cards, data = opening()
        hands = [sorted(cards[:20]), sorted(cards[20:37]), sorted(cards[37:])]
        history, played, last, last_seat = [], [[], [], []], [], 0
        used_roles = set()
        for turn in range(180):
            seat = turn % 3
            must_play = (
                not last
                or last_seat == seat
                or (len(history) >= 2 and history[-2:] == [[], []])
            )
            data.update(
                position=POSITIONS[seat],
                hand=hands[seat],
                card_play_action_seq=history,
                num_cards_left={p: len(hands[i]) for i, p in enumerate(POSITIONS)},
                last_move=last,
                last_move_position=POSITIONS[last_seat],
                must_play=must_play,
            )
            data.update(
                {f"played_cards_{p}": played[i] for i, p in enumerate(POSITIONS)}
            )
            action = model.act(data)
            self.assertIn(
                action,
                get_legal_card_play_actions(hands[seat], [] if must_play else last),
            )
            used_roles.add(POSITIONS[seat])
            for card in action:
                hands[seat].remove(card)
            played[seat].extend(action)
            history.append(action)
            if action:
                last, last_seat = action, seat
            if not hands[seat]:
                break
        else:
            self.fail("game did not finish")
        self.assertEqual(used_roles, set(POSITIONS))


if __name__ == "__main__":
    unittest.main()
