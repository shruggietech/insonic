#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Explicit offline local inference worker. Importing this file loads no engine."""
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP
from fractions import Fraction
from contextlib import contextmanager, nullcontext, redirect_stdout
import hashlib
import importlib.metadata
import json
import math
import os
from pathlib import Path
import re
import struct
import sys
import time
import unicodedata
import wave

MAX_REQUEST = 65536
MAX_RESULTS = 20000
CI_VARIABLES = ("CI", "GITHUB_ACTIONS", "TF_BUILD", "BUILD_BUILDID", "JENKINS_URL")
LANGUAGES = frozenset("en zh de es ru ko fr ja pt tr pl ca nl ar sv it id hi fi vi he uk el ms cs ro da hu ta no th ur hr bg lt la mi ml cy sk te fa lv bn sr az sl kn et mk br eu is hy ne mn bs kk sq sw gl mr pa si km sn yo so af oc ka be tg sd gu am yi lo uz fo ht ps tk nn mt sa lb my bo tl mg as tt haw ln ha ba jw su yue".split())


class WorkerError(ValueError):
    pass


def validate_language(language):
    if not isinstance(language, str) or language not in LANGUAGES | {"auto"}:
        raise WorkerError("unsupported_language")


def forbid_ci():
    if any(os.environ.get(name) for name in CI_VARIABLES):
        raise WorkerError("engine_ci_forbidden")


def _pairs(items):
    result = {}
    for key, value in items:
        if key in result:
            raise WorkerError("invalid_request")
        result[key] = value
    return result


def read_request(stream):
    raw = stream.read(MAX_REQUEST + 1)
    if len(raw) > MAX_REQUEST:
        raise WorkerError("input_limit")
    try:
        return json.loads(raw, object_pairs_hook=_pairs,
                          parse_constant=lambda value: (_ for _ in ()).throw(WorkerError("invalid_request")))
    except (json.JSONDecodeError, UnicodeError) as error:
        raise WorkerError("invalid_request") from error


def validate_request(request):
    allowed = {"operation", "audio_path", "model_path", "device", "language",
               "min_speakers", "max_speakers", "threads", "max_duration_us",
               "source_start_numerator", "source_start_denominator", "hints", "context_digest", "audio_paths", "batch_size"}
    if not isinstance(request, dict) or set(request) - allowed:
        raise WorkerError("invalid_request")
    if request.get("operation") not in {"transcribe", "diarize", "embed", "embed-batch"}:
        raise WorkerError("invalid_request")
    for key in ("audio_path", "model_path"):
        value = request.get(key)
        if not isinstance(value, str) or not Path(value).is_absolute():
            raise WorkerError("invalid_request")
        if key == "audio_path" and not Path(value).is_file():
            raise WorkerError("audio_unavailable")
        if key == "model_path" and not Path(value).is_dir():
            raise WorkerError("model_unavailable")
    if request.get("device", "cpu") not in {"cpu", "cuda"}:
        raise WorkerError("unsupported_device")
    language = request.get("language", "en")
    validate_language(language)
    for key, lower, upper, default in (("threads", 1, 64, 2),
                                        ("max_duration_us", 1, 604800000000, 3600000000),
                                        ("min_speakers", 0, 64, 0), ("max_speakers", 0, 64, 0), ("batch_size", 1, 64, 1)):
        value = request.get(key, default)
        if type(value) is not int or not lower <= value <= upper:
            raise WorkerError("invalid_request")
    if request.get("max_speakers", 0) and request.get("min_speakers", 0) > request["max_speakers"]:
        raise WorkerError("invalid_request")
    for key, default in (("source_start_numerator", "0"), ("source_start_denominator", "1")):
        value = request.get(key, default)
        if not isinstance(value, str) or len(value) > 128 or not re.fullmatch(r"-?[0-9]+", value):
            raise WorkerError("invalid_request")
    if int(request.get("source_start_denominator", "1")) <= 0:
        raise WorkerError("invalid_request")
    validate_hints(request)
    if "batch_size" in request and request["operation"] != "diarize":
        raise WorkerError("invalid_request")
    if request["operation"] == "embed-batch":
        paths = request.get("audio_paths")
        if not isinstance(paths, list) or not 1 <= len(paths) <= 64:
            raise WorkerError("input_limit")
        for path in paths:
            if not isinstance(path, str) or not Path(path).is_absolute() or not Path(path).is_file():
                raise WorkerError("audio_unavailable")
        if paths[0] != request["audio_path"]:
            raise WorkerError("invalid_request")
    elif "audio_paths" in request:
        raise WorkerError("invalid_request")
    if request["operation"] in {"diarize", "embed", "embed-batch"} and request.get("hints"):
        raise WorkerError("unsupported_capability")
    return request


def hints_digest(hints):
    # Match the frozen Go JSON sequence, including its HTML-safe escapes.
    encoded = json.dumps(hints, ensure_ascii=False, separators=(",", ":"))
    for text, escape in (("&", "\\u0026"), ("<", "\\u003c"), (">", "\\u003e"),
                         ("\u2028", "\\u2028"), ("\u2029", "\\u2029")):
        encoded = encoded.replace(text, escape)
    return hashlib.sha256(encoded.encode("utf-8")).hexdigest()


def validate_hints(request):
    hints = request.get("hints", [])
    if not isinstance(hints, list) or len(hints) > 1024:
        raise WorkerError("invalid_request")
    seen = set()
    for hint in hints:
        if not isinstance(hint, str) or not hint or hint != hint.strip() or hint in seen or any(unicodedata.category(c) == "Cc" for c in hint):
            raise WorkerError("invalid_request")
        seen.add(hint)
    try:
        if len(", ".join(hints).encode("utf-8")) > 200:
            raise WorkerError("input_limit")
    except UnicodeError as error:
        raise WorkerError("invalid_request") from error
    digest = hints_digest(hints)
    if request.get("context_digest", digest) != digest:
        raise WorkerError("invalid_request")
    return hints, digest


def recognition_arguments(request):
    hints, _digest = validate_hints(request)
    return {"language": None if request.get("language", "en") == "auto" else request.get("language", "en"),
            "beam_size": 5, "word_timestamps": True, "vad_filter": False, "condition_on_previous_text": False,
            "hotwords": ", ".join(hints) if hints else None}


def read_audio(path, max_duration_us):
    try:
        with wave.open(str(path), "rb") as audio:
            if audio.getnchannels() != 1 or audio.getsampwidth() != 2 or audio.getframerate() != 16000 or audio.getcomptype() != "NONE":
                raise WorkerError("unsupported_audio")
            count, rate = audio.getnframes(), audio.getframerate()
            if count * 1000000 > max_duration_us * rate:
                raise WorkerError("audio_limit")
            pcm = audio.readframes(count + 1)
            if len(pcm) != count * 2:
                raise WorkerError("invalid_audio")
            return pcm, count, rate
    except (wave.Error, OSError, EOFError) as error:
        raise WorkerError("invalid_audio") from error


def _us(value):
    if isinstance(value, bool):
        raise WorkerError("invalid_timing")
    try:
        seconds = Decimal(str(value))
        if not seconds.is_finite() or seconds < 0:
            raise WorkerError("invalid_timing")
        return int((seconds * 1000000).quantize(Decimal(1), rounding=ROUND_HALF_UP))
    except (InvalidOperation, ValueError, OverflowError) as error:
        raise WorkerError("invalid_timing") from error


def _interval(start, end, duration_us):
    start, end = _us(start), _us(end)
    if start >= end or end > duration_us:
        raise WorkerError("invalid_timing")
    return start, end


def _stamp(milliseconds):
    seconds, ms = divmod(milliseconds, 1000)
    minutes, seconds = divmod(seconds, 60)
    hours, minutes = divmod(minutes, 60)
    return f"{hours:02d}:{minutes:02d}:{seconds:02d},{ms:03d}"


def recognition_result(segments, duration_us, source_start=Fraction(0), *, pinned_whisper=False):
    output, diagnostics, count, evidence, word_count = [], [], 0, [], 0
    for segment in segments:
        count += 1
        if count > MAX_RESULTS:
            raise WorkerError("output_limit")
        start, end = _us(segment["start"]), _us(segment["end"])
        native_end = end
        # The pinned Whisper decoder can place its final timestamp just beyond
        # decoded media (observed 80 ms). Bound this elected adapter policy to
        # 250 ms and diagnose the exact intersection; generic results stay strict.
        if pinned_whisper and start < duration_us < end <= duration_us + 250000:
            diagnostics.append({"code": "whisper_end_intersected_decoded_media", "count": 1,
                                "value": (end - duration_us) / 1000000})
            end = duration_us
        if start >= end or end > duration_us:
            raise WorkerError("invalid_timing")
        text = segment["text"]
        if not isinstance(text, str) or len(text) > 65536 or any(ord(c) < 32 and c not in "\n\t\r" for c in text):
            raise WorkerError("invalid_text")
        text = text.replace("\r\n", "\n").replace("\r", "\n").strip()
        if "\n\n" in text:
            raise WorkerError("invalid_text")
        if not text:
            continue
        words, previous = [], -1
        unusable_word_timing = False
        raw_words = segment.get("words") or []
        if not isinstance(raw_words, list):
            raise WorkerError("invalid_engine_output")
        for word in raw_words:
            word_count += 1
            first, last = _us(word["start"]), _us(word["end"])
            token = word["word"]
            if end < native_end and first <= last <= native_end and last > end:
                diagnostics.append({"code": "whisper_word_end_intersected_decoded_media", "count": 1})
                first, last = min(first, end), end
            if (word_count > 100000 or not isinstance(token, str) or not token or len(token) > 65536
                    or any(ord(c) < 32 and c not in "\n\t\r" for c in token)):
                raise WorkerError("invalid_engine_output")
            if first < start or last < first or last > end or first < previous:
                if not pinned_whisper:
                    raise WorkerError("invalid_engine_output")
                # Segment text and timing were validated independently. A
                # partial word list would imply a complete reconciliation
                # basis, so withhold all optional word timing for this segment.
                unusable_word_timing = True
            words.append({"start_us": first, "end_us": last, "text": token})
            previous = first
        item = {"start_us": start, "end_us": end, "text": text}
        if unusable_word_timing:
            diagnostics.append({"code": "whisper_word_timing_unavailable", "count": 1})
        elif words:
            item["words"] = words
        evidence.append(item)
        source_start_ms = (source_start + Fraction(start, 1000000)) * 1000
        source_end_ms = (source_start + Fraction(end, 1000000)) * 1000
        start_ms, end_ms = -(-source_start_ms.numerator // source_start_ms.denominator), source_end_ms.numerator // source_end_ms.denominator
        if start_ms < 0 or end_ms < 0:
            diagnostics.append({"code": "negative_source_interval_unrepresentable", "count": 1})
            continue
        if start_ms >= end_ms:
            diagnostics.append({"code": "submillisecond_segment_unrepresentable", "count": 1})
            continue
        output.append(f"{len(output)+1}\n{_stamp(start_ms)} --> {_stamp(end_ms)}\n{text}\n\n")
    return {"srt": "".join(output), "segments": evidence, "no_speech": count == 0,
            "diagnostics": diagnostics, "provenance": {"segment_count": count,
            "native_timing_projection": "nearest-microsecond;exact-source-origin;ceil-start/floor-end-millisecond"}}


def silence_result(pcm, duration_us):
    # This is an exact decoded-signal fact, not an RMS threshold or a model's
    # speech-confidence guess. Even one nonzero sample bypasses this rule.
    if any(pcm):
        return None
    result = recognition_result([], duration_us)
    result["diagnostics"].append({"code": "digital_silence", "count": 1})
    return result


def diarization_result(segments, duration_us):
    turns = []
    for start, end, label in segments:
        if len(turns) >= MAX_RESULTS or not isinstance(label, str) or not label or len(label) > 256 or any(ord(c) < 32 for c in label):
            raise WorkerError("invalid_diarization")
        start, end = _interval(start, end, duration_us)
        turns.append({"label": label, "start_us": start, "end_us": end})
    turns.sort(key=lambda turn: (turn["start_us"], turn["end_us"], turn["label"]))
    diagnostics = []
    events = []
    for turn in turns:
        events.extend(((turn["start_us"], 1), (turn["end_us"], -1)))
    active, last, speech, overlap = 0, 0, 0, 0
    for timestamp, change in sorted(events):
        if active:
            speech += timestamp - last
        if active > 1:
            overlap += timestamp - last
        active += change
        last = timestamp
    if duration_us:
        diagnostics.extend(({"code": "speech_coverage_fraction", "value": speech / duration_us},
                            {"code": "overlap_fraction", "value": overlap / duration_us}))
    short = sum(turn["end_us"] - turn["start_us"] < 250000 for turn in turns)
    if short:
        diagnostics.append({"code": "short_turns", "count": short})
    if not turns:
        diagnostics.append({"code": "no_speech", "count": 1})
    return {"turns": turns, "no_speech": not turns, "diagnostics": diagnostics,
            "provenance": {"speaker_count": len({turn["label"] for turn in turns}),
                           "turn_count": len(turns), "quality_diagnostics_enabled": True}}


def _versions(names):
    try:
        return {name: importlib.metadata.version(name) for name in names}
    except importlib.metadata.PackageNotFoundError as error:
        raise WorkerError("engine_unavailable") from error


def intersect_pyannote_media(segments, duration_us):
    """Intersect pinned segmentation-frame padding with actual decoded media.

    Community-1 receptive frames can extend beyond the waveform. These are
    model windows, not audio outside the source. Diagnose each intersection;
    Empty intersections are padding-only predictions and are discarded with
    diagnostics. Overlapping excursions larger than 250 ms remain invalid,
    as do generic adapter turns outside their decoded media.
    """
    result, diagnostics = [], []
    for count, (start, end, label) in enumerate(segments, 1):
        if count > MAX_RESULTS:
            raise WorkerError("output_limit")
        values = []
        for value in (start, end):
            try:
                number = Decimal(str(value))
                if not number.is_finite():
                    raise WorkerError("invalid_timing")
                values.append(int((number * 1000000).quantize(Decimal(1), rounding=ROUND_HALF_UP)))
            except InvalidOperation as error:
                raise WorkerError("invalid_timing") from error
        first, last = values
        if first >= last or first < -250000:
            raise WorkerError("invalid_timing")
        bounded_first, bounded_last = max(first, 0), min(last, duration_us)
        if bounded_first >= bounded_last:
            diagnostics.append({"code": "model_frame_outside_decoded_media", "count": 1,
                                "value": (max(0, -first) + max(0, last-duration_us)) / 1000000})
            continue
        if last > duration_us + 250000:
            raise WorkerError("invalid_timing")
        if bounded_first != first or bounded_last != last:
            diagnostics.append({"code": "model_frame_intersected_decoded_media", "count": 1,
                                "value": (max(0, -first) + max(0, last-duration_us)) / 1000000})
        result.append((Decimal(bounded_first) / 1000000, Decimal(bounded_last) / 1000000, label))
    return result, diagnostics


def minimum_embedding_samples(probe, sample_rate):
    lower, upper = 2, sample_rate // 2
    if upper <= lower or not probe(upper):
        raise WorkerError("invalid_embedding")
    while lower + 1 < upper:
        middle = (lower + upper) // 2
        if probe(middle):
            upper = middle
        else:
            lower = middle
    return upper


def guard_pyannote_embeddings(pipeline, torch, np):
    embedding = pipeline._embedding
    model = getattr(embedding, "model_", None)
    if model is None:
        raise WorkerError("incompatible_version")
    pools = [module for module in model.modules() if type(module).__name__ == "StatsPool"]
    if not pools:
        raise WorkerError("incompatible_version")

    def enough_frames(_module, args, kwargs):
        sequences = args[0] if args else kwargs["sequences"]
        if sequences.shape[-1] < 2:
            raise WorkerError("invalid_embedding")

    for pool in pools:
        pool.register_forward_pre_hook(enough_frames, with_kwargs=True)
    generator = torch.Generator(device="cpu").manual_seed(0)

    def probe(samples):
        waveform = torch.randn(1, 1, samples, generator=generator).to(embedding.device)
        try:
            with torch.inference_mode():
                values = model(waveform)
            return bool(torch.isfinite(values).all())
        except RuntimeError as error:
            # Minimum-length discovery may reject a short input, but native
            # device failures must reach the host's bounded fallback policy.
            native = sys.modules.get("insonic_native")
            if native is not None and native.cuda_failure(error):
                raise
            return False
        except (WorkerError, ValueError, AssertionError):
            return False

    minimum = minimum_embedding_samples(probe, embedding.sample_rate)
    embedding.__dict__["min_num_samples"] = minimum
    original = pipeline.get_embeddings

    def checked(file, binary_segmentations, **options):
        values = original(file, binary_segmentations, **options)
        activity = np.asarray(binary_segmentations.data)
        if values.ndim != 3 or activity.ndim != 3 or values.shape[:2] != (activity.shape[0], activity.shape[2]) or np.isinf(activity).any():
            raise WorkerError("invalid_embedding")
        active = np.nan_to_num(activity, nan=0.0).sum(axis=1) != 0
        finite = np.isfinite(values).all(axis=2)
        missing = np.isnan(values).all(axis=2)
        if not (finite | (~active & missing)).all():
            raise WorkerError("invalid_embedding")
        norms = np.linalg.norm(values[active & finite], axis=1)
        if not np.isfinite(norms).all() or (norms < 1e-12).any():
            raise WorkerError("invalid_embedding")
        return values

    pipeline.get_embeddings = checked
    return minimum


@contextmanager
def observe_vbx_training(clustering, vbx_type):
    shapes = []
    if type(clustering) is not vbx_type:
        yield shapes
        return
    original = clustering.filter_embeddings

    def observed(*args, **kwargs):
        filtered = original(*args, **kwargs)
        shapes.append(filtered[0].shape)
        return filtered

    clustering.filter_embeddings = observed
    try:
        yield shapes
    finally:
        clustering.filter_embeddings = original


def pyannote_diarization_result(output, duration_us, training_shapes, dimension, np):
    embeddings = getattr(output, "speaker_embeddings", None)
    if embeddings is not None:
        if embeddings.ndim != 2 or embeddings.shape[1] != dimension or dimension < 1:
            raise WorkerError("invalid_embedding")
        if not np.isfinite(embeddings).all():
            # Pinned VBx assigns every chunk to cluster zero when its filter
            # returns no training vectors. The empty centroid is not evidence
            # for those speaker assignments or for silence.
            if training_shapes == [(0, dimension)] and embeddings.shape == (1, dimension) and np.isnan(embeddings).all():
                return {"turns": [], "no_speech": False,
                        "diagnostics": [{"code": "speaker_clustering_unresolved", "count": 1}],
                        "provenance": {"turn_count": 0, "quality_diagnostics_enabled": True}}
            raise WorkerError("invalid_embedding")
    turns, padding_diagnostics = intersect_pyannote_media(
        ((turn.start, turn.end, str(label)) for turn, _, label in output.speaker_diarization.itertracks(yield_label=True)), duration_us)
    result = diarization_result(turns, duration_us)
    result["diagnostics"].extend(padding_diagnostics)
    return result


def _peak_memory():
    if os.name == "nt":
        import ctypes
        from ctypes import wintypes
        class Counters(ctypes.Structure):
            _fields_ = [("cb", wintypes.DWORD), ("PageFaultCount", wintypes.DWORD)] + [
                (name, ctypes.c_size_t) for name in ("PeakWorkingSetSize", "WorkingSetSize", "QuotaPeakPagedPoolUsage", "QuotaPagedPoolUsage", "QuotaPeakNonPagedPoolUsage", "QuotaNonPagedPoolUsage", "PagefileUsage", "PeakPagefileUsage")]
        counters = Counters()
        counters.cb = ctypes.sizeof(counters)
        kernel = ctypes.WinDLL("kernel32", use_last_error=True)
        kernel.GetCurrentProcess.restype = wintypes.HANDLE
        api = ctypes.WinDLL("psapi", use_last_error=True).GetProcessMemoryInfo
        api.argtypes = (wintypes.HANDLE, ctypes.POINTER(Counters), wintypes.DWORD)
        if api(kernel.GetCurrentProcess(), ctypes.byref(counters), counters.cb):
            return counters.PeakWorkingSetSize
        return None
    import resource
    peak = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss
    return peak * 1024


def run_selected(request, native):
    forbid_ci()
    request = validate_request(request)
    os.environ.update(HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1",
                      HF_HUB_DISABLE_TELEMETRY="1", PYANNOTE_METRICS_ENABLED="0",
                      TOKENIZERS_PARALLELISM="false")
    threads = request.get("threads", 2)
    os.environ["OMP_NUM_THREADS"] = str(threads)
    wall, cpu = time.perf_counter(), time.process_time()
    pcm, count, rate = read_audio(request["audio_path"], request.get("max_duration_us", 3600000000))
    duration_us = count * 1000000 // rate
    device = request.get("device", "cpu")
    if request["operation"] == "transcribe":
        versions = _versions(("faster-whisper", "ctranslate2", "av"))
        if versions["faster-whisper"] != "1.2.1" or versions["ctranslate2"] != "4.8.2":
            raise WorkerError("incompatible_version")
        import numpy as np
        import ctranslate2
        from faster_whisper import WhisperModel
        if device == "cuda":
            native.recognition(ctranslate2)
        model = WhisperModel(request["model_path"], device=device,
                             compute_type="int8" if device == "cpu" else "float16",
                             cpu_threads=threads, num_workers=1, local_files_only=True)
        language = request.get("language", "en")
        if language != "auto" and language not in model.supported_languages:
            raise WorkerError("unsupported_language")
        audio = np.frombuffer(pcm, dtype="<i2").astype(np.float32) / 32768.0
        segments, info = model.transcribe(audio, **recognition_arguments(request))
        origin = Fraction(int(request.get("source_start_numerator", "0")), int(request.get("source_start_denominator", "1")))
        result = silence_result(pcm, duration_us)
        if result is None:
            result = recognition_result(({"start": segment.start, "end": segment.end, "text": segment.text, "words": [{"start": word.start, "end": word.end, "word": word.word} for word in (getattr(segment, "words", None) or [])]} for segment in segments), duration_us, origin, pinned_whisper=True)
        else:
            # Finish the selected engine execution so device provenance remains
            # an observed inference fact. Its invented text never becomes data.
            for index, _ in enumerate(segments):
                if index >= MAX_RESULTS:
                    raise WorkerError("output_limit")
        result["provenance"]["recognition_boundary_policy"] = "pinned-Whisper end/media intersection;max250ms overhang;withhold unusable word timing"
        result["provenance"].update(language=info.language, beam_size=5, vad_filter=False,
                                     condition_on_previous_text=False, compute_type="int8" if device == "cpu" else "float16")
        hints, context_digest = validate_hints(request)
        result["provenance"].update(context_digest=context_digest, hint_count=len(hints),
                                     context_application="hotwords-each-decoding-window")
    else:
        versions = _versions(("pyannote.audio", "torch", "torchaudio"))
        if versions["pyannote.audio"] != "4.0.7":
            raise WorkerError("incompatible_version")
        import numpy as np
        import torch
        from pyannote.audio import Pipeline
        torch.set_num_threads(threads)
        if device == "cuda" and not torch.cuda.is_available():
            raise WorkerError("cuda_no_device")
        pipeline = Pipeline.from_pretrained(request["model_path"])
        if pipeline is None:
            raise WorkerError("model_unavailable")
        pipeline.to(torch.device(device))
        if request["operation"] == "diarize":
            pipeline.segmentation_batch_size = request.get("batch_size", 1)
            pipeline.embedding_batch_size = request.get("batch_size", 1)
        minimum = guard_pyannote_embeddings(pipeline, torch, np)
        audio = torch.from_numpy(np.frombuffer(pcm, dtype="<i2").astype(np.float32) / 32768.0).reshape(1, -1)
        if request["operation"] in {"embed", "embed-batch"}:
            paths = request.get("audio_paths", [request["audio_path"]])
            vectors = []
            skipped = 0
            for path in paths:
                clip_pcm, clip_count, clip_rate = read_audio(path, request.get("max_duration_us", 3600000000))
                if clip_count < minimum:
                    if request["operation"] == "embed-batch":
                        vectors.append(None)
                        skipped += 1
                        continue
                    raise WorkerError("invalid_embedding")
                clip_audio = torch.from_numpy(np.frombuffer(clip_pcm, dtype="<i2").astype(np.float32) / 32768.0).reshape(1, 1, -1)
                with torch.inference_mode():
                    values = pipeline._embedding(clip_audio)
                if values.ndim != 2 or values.shape[0] != 1 or not np.isfinite(values).all():
                    raise WorkerError("invalid_embedding")
                vector = values[0]
                norm = np.linalg.norm(vector)
                if not np.isfinite(norm) or norm < 1e-12:
                    raise WorkerError("invalid_embedding")
                vectors.append((vector/norm).tolist())
            key = "vectors" if request["operation"] == "embed-batch" else "vector"
            diagnostics = [{"code": "embedding_short_clip_excluded", "count": skipped}] if skipped else []
            result = {key: vectors if key == "vectors" else vectors[0], "diagnostics": diagnostics, "provenance": {"input_count": len(paths)}}
        else:
            from pyannote.audio.pipelines.clustering import VBxClustering

            options = {key: request[key] for key in ("min_speakers", "max_speakers") if request.get(key)}
            with observe_vbx_training(pipeline.clustering, VBxClustering) as training_shapes, torch.inference_mode():
                output = pipeline({"waveform": audio, "sample_rate": rate}, **options)
            result = pyannote_diarization_result(output, duration_us, training_shapes, pipeline._embedding.dimension, np)
            result["provenance"]["batch_size"] = request.get("batch_size", 1)
        result["provenance"].update(embedding_minimum_samples=minimum,
                                     model_boundary_policy="Community-1 frame/media intersection;discard zero-overlap padding;max250ms overlapping overhang;diagnose each change")
    with Path(request["audio_path"]).open("rb") as source:
        audio_digest = hashlib.file_digest(source, "sha256").hexdigest()
    result["provenance"].update(packages=versions, device=device, threads=threads,
                                 wall_seconds=time.perf_counter()-wall, cpu_seconds=time.process_time()-cpu,
                                 peak_rss_bytes=_peak_memory(), audio_sha256=audio_digest,
                                 sample_count=count, sample_rate=rate, telemetry_enabled=False, offline=True)
    return result


def run(request):
    forbid_ci()
    request = validate_request(request)
    # The host injects the exact embedded module. No adjacent/ambient Python
    # module may become executable authority for a pinned worker script.
    native = sys.modules.get("insonic_native")
    if native is None:
        raise WorkerError("engine_unavailable")
    device = request.get("device", "cpu")
    try:
        with native.NativeLibraries() if device == "cuda" else nullcontext(None) as libraries:
            return run_selected(request, libraries)
    except WorkerError:
        raise
    except MemoryError:
        raise WorkerError("cuda_resource_exhausted" if device == "cuda" else "resource_exhausted") from None
    except native.NativeFailure as error:
        raise WorkerError(str(error)) from None
    except Exception as error:
        code = native.cuda_failure(error) if device == "cuda" else None
        raise WorkerError(code or "engine_failed") from None


def main():
    if sys.platform not in ("win32", "linux"):
        raise WorkerError("unsupported_platform")
    forbid_ci()
    request = read_request(sys.stdin)
    # Engine libraries can print diagnostics even when they return valid
    # results. Reserve stdout for the single worker protocol response.
    with open(os.devnull, "w", encoding="utf-8") as engine_output, redirect_stdout(engine_output):
        result = run(request)
    encoded = json.dumps(result, ensure_ascii=False, allow_nan=False, separators=(",", ":"))
    if len(encoded.encode("utf-8")) > 16 * 1024 * 1024:
        raise WorkerError("output_limit")
    sys.stdout.write(encoded + "\n")


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        # Raw engine exceptions can contain paths, request data or credentials.
        # Return an actionable bounded code without printing their contents.
        code = str(error) if isinstance(error, WorkerError) else "engine_failed"
        sys.stderr.write(json.dumps({"error": code}) + "\n")
        raise SystemExit(1)
