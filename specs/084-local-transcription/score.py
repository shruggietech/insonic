#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Score authored dialogue against Cue JSON or generated-fixture comparisons.

Pass an array of {speaker, text, start, end} turns with seconds on the source
clock. An optional manifest defines anchors and boundaries by zero-based turn
and phrase variants, plus explicit silence intervals. Use --case to select a
recognition sensitivity receipt case. Only read JSON files.
"""

import argparse
from collections import Counter, defaultdict
from itertools import combinations
import json
import math
from pathlib import Path
import re
import unicodedata


def words(text):
    return tuple(re.findall(r"[^\W_]+", unicodedata.normalize("NFC", text.casefold())))


def microseconds(value):
    if type(value) not in (int, float) or value < 0 or not math.isfinite(value):
        raise ValueError("Expected a finite nonnegative source time in seconds")
    return round(value * 1_000_000)


def interval(start, end):
    if end < start:
        raise ValueError("Source interval ends before it starts")
    return start, end


def span(row):
    return interval(microseconds(row["start"]), microseconds(row["end"]))


def milliseconds(value):
    if type(value) is not int or value < 0:
        raise ValueError("Expected a nonnegative Cue JSON timestamp in milliseconds")
    return value * 1_000


def measure(numerator, denominator):
    return {"numerator": numerator, "denominator": denominator,
            "value": numerator / denominator if denominator else None}


def edit_distance(reference, observed):
    if len(observed) > len(reference):
        reference, observed = observed, reference
    previous = list(range(len(observed) + 1))
    for index, expected in enumerate(reference, start=1):
        current = [index]
        for j, actual in enumerate(observed, start=1):
            current.append(min(current[-1] + 1, previous[j] + 1,
                               previous[j - 1] + (expected != actual)))
        previous = current
    return previous[-1]


def overlap(left, right):
    return max(0, min(left[1], right[1]) - max(left[0], right[0]))


def time_covered(target, evidence):
    remaining_start, end = target
    total = 0
    for start, stop in sorted(evidence):
        covered = overlap((remaining_start, end), (start, stop))
        if covered:
            total += covered
            remaining_start = min(end, stop)
    return total


def read_case(receipt, case):
    if not case or case not in receipt["cases"]:
        raise ValueError("Select a known recognition comparison case with --case")
    windows = receipt["cases"][case]["windows"]
    if not windows or any("error" in window or "segments" not in window for window in windows):
        raise ValueError("Recognition comparison case has missing or rejected windows")
    cues = []
    next_origin = 0
    for window in windows:
        origin = milliseconds(window["start_ms"])
        duration = window["duration_us"]
        if origin != next_origin or type(duration) is not int or duration <= 0:
            raise ValueError("Recognition comparison windows do not cover the source in order")
        for row in window["segments"]:
            start, end = row["start_us"], row["end_us"]
            if type(start) is not int or type(end) is not int or not 0 <= start < end <= duration:
                raise ValueError("Recognition comparison segment falls outside its window")
            cues.append(((origin + start, origin + end), words(row["text"])))
        next_origin = origin + duration
    if next_origin != receipt["duration_us"]:
        raise ValueError("Recognition comparison case is incomplete")
    return cues, None


def read_candidate(document, case=None):
    if "cases" in document:
        return read_case(document, case)
    if case is not None:
        raise ValueError("--case requires a recognition comparison receipt")
    document = document.get("recording", {}).get("document", document)
    if "segments" in document:
        return [(span(row), words(row["text"])) for row in document["segments"]], None
    turns = defaultdict(list)
    cues = []
    for cue in document["cues"]:
        timing = cue["timing"]
        bounds = interval(milliseconds(timing["start_milliseconds"]),
                          milliseconds(timing["end_milliseconds"]))
        cues.append((bounds, words(cue["payload"]["plain_text"])))
        for assignment in cue.get("speaker_attributions", []):
            start = assignment.get("start_milliseconds")
            end = assignment.get("end_milliseconds")
            if start is None and end is None:
                continue
            timed = interval(milliseconds(start), milliseconds(end))
            if timed[0] < bounds[0] or timed[1] > bounds[1] or timed[0] == timed[1]:
                raise ValueError("Invalid timed speaker assignment")
            turns[assignment["speaker_id"]].append(timed)
    return cues, turns


def occurrences(tokens, variants):
    positions = set()
    for variant in variants:
        phrase = words(variant)
        if not phrase:
            raise ValueError("Phrase variant has no scoreable words")
        multiple = {index for index in range(len(tokens) - len(phrase) + 1)
                    if tokens[index:index + len(phrase)] == phrase}
        positions.update(multiple)
    return len(positions)


def phrase_scores(markers, reference, observed, slices):
    results = []
    for marker in markers:
        index, variants = marker["turn"], marker["variants"]
        if type(index) is not int or not 0 <= index < len(reference):
            raise ValueError("Phrase marker references an unknown turn")
        if not isinstance(variants, list) or not variants or not occurrences(reference[index], variants):
            raise ValueError("Phrase marker has no variant in its authored turn")
        results.append({"id": marker["id"], "turn": index,
                        "in_intersecting_cues": occurrences(slices[index], variants),
                        "in_document": occurrences(observed, variants)})
    return results


def pair_scores(pairs):
    counts = Counter()
    for (_, first, left), (_, next_speaker, right) in pairs:
        same = first == next_speaker
        counts["same_speaker" if same else "different_speaker"] += 1
        if left is None or right is None:
            counts["same_speaker_unscored" if same else "different_speaker_unscored"] += 1
        elif left == right:
            counts["same_speaker_linked" if same else "different_speaker_linked"] += 1
    return {
        "same_speaker_linkage": measure(counts["same_speaker_linked"], counts["same_speaker"]),
        "different_speaker_false_links": measure(counts["different_speaker_linked"], counts["different_speaker"]),
        "same_speaker_unscored": counts["same_speaker_unscored"],
        "different_speaker_unscored": counts["different_speaker_unscored"],
    }


def speaker_scores(gold, intervals, assignments, core):
    observations = []
    dominant = set()
    for row, bounds in zip(gold, intervals, strict=True):
        scores = [(time_covered(bounds, times), label) for label, times in assignments.items()]
        best = max((coverage for coverage, _ in scores), default=0)
        winners = [label for coverage, label in scores if coverage == best]
        label = winners[0] if best > 0 and best * 2 >= bounds[1] - bounds[0] and len(winners) == 1 else None
        if label is not None:
            dominant.add(label)
        observations.append((sum(bounds) // (2 * core), row["speaker"], label))
    across_cores = (pair for pair in combinations(observations, 2) if pair[0][0] != pair[1][0])
    return {
        "reference_speakers": len({row["speaker"] for row in gold}),
        "timed_labels": len(assignments),
        "dominant_labels": len(dominant),
        "turns_with_unique_majority_label": measure(sum(label is not None for _, _, label in observations), len(gold)),
        "all_turn_pairs": pair_scores(combinations(observations, 2)),
        "cross_core_pairs": pair_scores(across_cores),
    }


def score(gold, candidate, manifest=None, *, core_seconds=30, case=None):
    if not isinstance(gold, list) or not gold or core_seconds <= 0:
        raise ValueError("Expected nonempty authored turns and a positive core duration")
    manifest = manifest or {}
    core = microseconds(core_seconds)
    if core == 0:
        raise ValueError("Core duration rounds to zero")
    intervals = [span(row) for row in gold]
    reference = [words(row["text"]) for row in gold]
    if any(not row["speaker"] or not text or bounds[0] == bounds[1]
           for row, text, bounds in zip(gold, reference, intervals, strict=True)):
        raise ValueError("Each authored turn needs known text, a speaker and positive duration")
    cues, assignments = read_candidate(candidate, case)
    observed = tuple(word for _, text in cues for word in text)
    expected = tuple(word for text in reference for word in text)
    slices = [tuple(word for timing, text in cues if overlap(bounds, timing) for word in text)
              for bounds in intervals]
    timed_text = [timing for timing, text in cues if text]

    anchors = list(manifest.get("anchors", []))
    boundaries = list(manifest.get("boundaries", []))
    explicit_boundaries = {marker["turn"] for marker in boundaries}
    repeat_groups = defaultdict(list)
    for index, (row, (start, end)) in enumerate(zip(gold, intervals, strict=True)):
        for key in ("name", "number"):
            if key in row:
                variants = [str(row[key]), *row.get(f"{key}_variants", [])]
                anchors.append({"id": f"{key}-{index}", "turn": index, "variants": variants})
        if index not in explicit_boundaries and start // core != (end - 1) // core:
            boundaries.append({"id": f"boundary-{index}", "turn": index, "variants": [row["text"]]})
        if row.get("type") == "repeat":
            repeat_groups[reference[index]].append(index)

    repeats = []
    for text, indices in repeat_groups.items():
        variants = [" ".join(text)]
        repeats.append({"turns": indices, "authored_count": len(indices),
                        "in_document": occurrences(observed, variants),
                        "counts_in_intersecting_cues": [occurrences(slices[index], variants) for index in indices]})
    silence = []
    for row in manifest.get("silence", []):
        start, end = span(row)
        silence.append({"id": row["id"], "timed_cue_overlap_us": time_covered((start, end), timed_text),
                        "wholly_contained_text_cues": sum(start <= a < b <= end for a, b in timed_text)})
    coverage = [time_covered(bounds, timed_text) for bounds in intervals]
    boundary_results = phrase_scores(boundaries, reference, observed, slices)
    for result in boundary_results:
        bounds = intervals[result["turn"]]
        matches = [timing for timing in timed_text if overlap(bounds, timing)]
        result["authored_interval_us"] = bounds
        result["intersecting_text_cue_span_us"] = (
            [min(start for start, _ in matches), max(end for _, end in matches)] if matches else None
        )
    return {
        "words": {"literal_word_error_rate": measure(edit_distance(expected, observed), len(expected)),
                  "observed_word_count": len(observed)},
        "anchors": phrase_scores(anchors, reference, observed, slices),
        "boundaries": boundary_results,
        "authored_repeats": repeats,
        "authored_silence": silence,
        "timed_text": {"coverage_of_authored_turn_time": measure(sum(coverage), sum(b - a for a, b in intervals)),
                       "uncovered_turns": [index for index, value in enumerate(coverage) if value == 0]},
        "speakers": speaker_scores(gold, intervals, assignments, core) if assignments is not None else None,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("gold", type=Path)
    parser.add_argument("candidate", type=Path)
    parser.add_argument("--manifest", type=Path)
    parser.add_argument("--core-seconds", type=float, default=30)
    parser.add_argument("--case")
    args = parser.parse_args()
    try:
        gold = json.loads(args.gold.read_text(encoding="utf-8"))
        candidate = json.loads(args.candidate.read_text(encoding="utf-8"))
        manifest = json.loads(args.manifest.read_text(encoding="utf-8")) if args.manifest else None
        result = score(gold, candidate, manifest, core_seconds=args.core_seconds, case=args.case)
    except (OSError, ValueError, TypeError, KeyError, AttributeError) as error:
        parser.error(str(error))
    print(json.dumps(result, indent=2, allow_nan=False))


if __name__ == "__main__":
    main()
