#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Run controlled, offline Whisper comparisons on a generated 16 kHz WAV."""

import argparse
from fractions import Fraction
import hashlib
import importlib.util
import json
import math
import os
from pathlib import Path
import time

ROOT = Path(__file__).resolve().parents[2]
RATE = 16_000
VAD = {"threshold": 0.5, "min_silence_duration_ms": 750, "speech_pad_ms": 250}


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def verify_model(model, manifest):
    value = json.loads(manifest.read_text(encoding="utf-8"))
    for item in value["files"]:
        path = model / item["role"]
        if path.stat().st_size != item["size"] or sha256(path) != item["sha256"]:
            raise ValueError("Model bytes do not match the elected manifest")
    return value["upstream_revision"]


def calibration(audio, np):
    rms = float(np.sqrt(np.mean(np.square(audio, dtype=np.float64))))
    peak = float(np.max(np.abs(audio)))
    if rms == 0 or peak == 0:
        return 0.0
    return round(min(max(-20 - 20 * math.log10(rms), 0),
                     max(-1 - 20 * math.log10(peak), 0), 12), 3)


def engine_segments(segments):
    for segment in segments:
        yield {"start": segment.start, "end": segment.end, "text": segment.text,
               "words": [{"start": word.start, "end": word.end, "word": word.word}
                         for word in segment.words or ()]}


def compare(worker, load_model, audio, window_size, settings, batched):
    resident = None
    loads = []
    inference_seconds = 0.0
    windows = []
    for start in range(0, audio.size, window_size):
        if resident is None:
            begin = time.perf_counter()
            resident = load_model()
            loads.append(time.perf_counter() - begin)
        clip = audio[start : start + window_size]
        duration_us = clip.size * 1_000_000 // RATE
        begin = time.perf_counter()
        decoder = batched(resident) if "batch_size" in settings["options"] else resident
        segments, _ = decoder.transcribe(clip, **settings["options"])
        raw = list(engine_segments(segments))
        inference_seconds += time.perf_counter() - begin
        row = {"start_ms": start * 1_000 // RATE, "duration_us": duration_us,
               "raw_end_overrun_us": max((round(s["end"] * 1_000_000) - duration_us
                                          for s in raw), default=0)}
        row["raw_end_overrun_us"] = max(0, row["raw_end_overrun_us"])
        try:
            result = worker.recognition_result(raw, duration_us, Fraction(start, RATE), pinned_whisper=True)
        except worker.WorkerError as error:
            row["error"] = str(error)
        else:
            row.update(segments=result["segments"], diagnostics=result["diagnostics"])
        windows.append(row)
        del decoder
        if not settings["reuse"]:
            resident = None
    return {"settings": settings, "model_load_seconds": loads,
            "inference_seconds": inference_seconds, "windows": windows}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-real-engines", action="store_true", required=True)
    parser.add_argument("--audio", type=Path, required=True)
    parser.add_argument("--model", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--case", action="append", help="Run only these named experiments")
    args = parser.parse_args()

    worker = load("processing_worker", "scripts/processing-worker.py")
    worker.forbid_ci()
    if args.output.exists():
        raise ValueError("Choose a fresh comparison output")
    os.environ.update(HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1",
                      HF_HUB_DISABLE_TELEMETRY="1", TOKENIZERS_PARALLELISM="false",
                      OMP_NUM_THREADS="2")
    revision = verify_model(args.model, args.manifest)
    native = load("insonic_native", "internal/workers/native.py")

    import ctranslate2
    import numpy as np
    from faster_whisper import BatchedInferencePipeline, WhisperModel

    versions = worker._versions(("faster-whisper", "ctranslate2", "av"))
    if versions["faster-whisper"] != "1.2.1" or versions["ctranslate2"] != "4.8.2":
        raise ValueError("Comparison requires the current recognition worker pins")
    pcm, count, _ = worker.read_audio(args.audio, 300_000_000)
    audio = np.frombuffer(pcm, dtype="<i2").astype(np.float32) / 32768.0
    gain_db = calibration(audio, np)
    gained = audio * np.float32(10 ** (gain_db / 20))
    base = worker.recognition_arguments({"language": "en"})
    vad = {**base, "vad_filter": True, "vad_parameters": VAD}
    bounds = {"vad_parameters": VAD, "language": "en", "beam_size": 5,
              "word_timestamps": True, "vad_filter": True, "temperature": 0.0}

    def model():
        return WhisperModel(str(args.model.resolve()), device="cuda", compute_type="float16",
                            cpu_threads=2, num_workers=1, local_files_only=True)

    cases = (
        ("30s-reload", audio, 30 * RATE, base, False, 0),
        ("30s-resident", audio, 30 * RATE, base, True, 0),
        ("whole-sequential", audio, count, base, True, 0),
        ("whole-vad", audio, count, vad, True, 0),
        ("whole-gain", gained, count, base, True, gain_db),
        ("whole-vad-gain", gained, count, vad, True, gain_db),
        ("whole-vad-gain-silence", gained, count, {**vad, "hallucination_silence_threshold": 2.0}, True, gain_db),
        ("whole-batched-8", gained, count, {**bounds, "batch_size": 8}, True, gain_db),
        ("whole-batched-64", gained, count, {**bounds, "batch_size": 64}, True, gain_db),
    )
    if args.case:
        selected = set(args.case)
        if selected - {name for name, *_ in cases}:
            parser.error("unknown recognition comparison case")
        cases = tuple(case for case in cases if case[0] in selected)
    receipt = {"source_sha256": sha256(args.audio), "model_revision": revision,
               "duration_us": count * 1_000_000 // RATE, "device": "cuda",
               "compute_type": "float16", "packages": versions, "cases": {}}
    with native.NativeLibraries() as runtime:
        runtime.recognition(ctranslate2)
        for name, samples, window_size, options, reuse, applied_gain in cases:
            begin = time.perf_counter()
            settings = {"options": options, "reuse": reuse, "gain_db": applied_gain,
                        "window_samples": window_size}
            result = compare(worker, model, samples, window_size, settings, BatchedInferencePipeline)
            result["wall_seconds"] = time.perf_counter() - begin
            receipt["cases"][name] = result
            print(f"{name} {result['wall_seconds']:.3f} seconds", flush=True)
    with args.output.open("x", encoding="utf-8", newline="\n") as stream:
        json.dump(receipt, stream, indent=2, allow_nan=False)
        stream.write("\n")


if __name__ == "__main__":
    main()
