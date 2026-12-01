#!/usr/bin/env python3
"""Write one JSONL row per anonymous player from completed game recordings."""

import argparse
from collections import Counter
import json
from pathlib import Path
import re
import sys


def completed_game(path):
    with path.open(encoding="utf-8") as source:
        records = [json.loads(line) for line in source]
    if not records or records[-1].get("status") != "completed":
        return None

    deal, end = records[0], records[-1]
    if deal["type"] != "deal" or end["type"] != "end" or len(records) < 2:
        raise ValueError("missing deal/end record")
    game_id = deal["game_id"]
    if not isinstance(game_id, str) or not game_id or any(
        event["schema_version"] != 1 or event["seq"] != seq or event["game_id"] != game_id
        for seq, event in enumerate(records)
    ):
        raise ValueError("record version, sequence or game ID mismatch")

    players, rewards = deal["players"], end["rewards"]
    if len(players) != 3 or len(rewards) != 3 or any(
        type(reward) is not int or reward not in (-1, 1) for reward in rewards
    ):
        raise ValueError("invalid seats or team rewards")

    results = {}
    for seat, player in enumerate(players):
        if player["seat"] != seat or type(player["is_bot"]) is not bool:
            raise ValueError("invalid seat or bot flag")
        if "anonymous_player_id" not in player:
            continue
        player_id = player["anonymous_player_id"]
        if player["is_bot"] or not re.fullmatch(r"[0-9a-f]{64}", player_id) or player_id in results:
            raise ValueError("invalid anonymous player ID")
        results[player_id] = rewards[seat] == 1
    return game_id, results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="root of the raw game recordings")
    args = parser.parse_args()
    if not args.directory.is_dir():
        parser.error("input directory does not exist")

    games, wins = Counter(), Counter()
    seen = set()
    for path in sorted(args.directory.rglob("*.jsonl")):
        try:
            game = completed_game(path)
        except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
            print(f"Skipping invalid game {path.name}: {exc}", file=sys.stderr)
            continue
        if game is None:
            continue
        game_id, results = game
        if game_id in seen:
            continue
        seen.add(game_id)
        for player_id, won in results.items():
            games[player_id] += 1
            wins[player_id] += won

    for player_id in sorted(games):
        print(json.dumps({
            "anonymous_player_id": player_id,
            "completed_games": games[player_id],
            "wins": wins[player_id],
            "win_rate": wins[player_id] / games[player_id],
        }))


if __name__ == "__main__":
    main()
