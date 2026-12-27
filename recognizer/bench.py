#!/usr/bin/env python3
"""Measures the recognizer: wait, memory and cancellation.

    python3 recognizer/bench.py testdata/es1.wav testdata/es2.wav

With --tts, it repeats the measurement while Read-This generates speech.
"""
import argparse, json, re, statistics, subprocess, threading, time, urllib.parse, urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TEXT = ("La memoria virtual permite que cada programa use más espacio del que existe. "
        "El sistema mueve las páginas menos usadas al disco y las recupera cuando hacen falta. ") * 6


class Recognizer:
    def __init__(self, language, env=None):
        self.start = time.monotonic()
        self.process = subprocess.Popen([ROOT / "build/recognizer", language], env=env,
                                        stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self.id, self.replies, self.changed = 0, {}, threading.Condition()
        threading.Thread(target=self._read, daemon=True).start()
        self.ready = self.wait(None)
        self.startup_ms = (time.monotonic() - self.start) * 1000

    def _read(self):
        for line in self.process.stdout:
            reply = json.loads(line)
            with self.changed:
                self.replies[reply.get("id")] = reply
                self.changed.notify_all()

    def send(self, op, wav=b"", **fields):
        self.id += 1
        request = {"id": self.id, "op": op, **fields}
        if op == "transcribe":
            request["bytes"] = len(wav)
        self.process.stdin.write(json.dumps(request).encode() + b"\n" + wav)
        self.process.stdin.flush()
        return self.id

    def wait(self, id, timeout=10):
        with self.changed:
            if not self.changed.wait_for(lambda: id in self.replies, timeout):
                raise TimeoutError(f"no reply to request {id}")
            return self.replies.pop(id)

    def call(self, op, wav=b"", **fields):
        start = time.monotonic()
        reply = self.wait(self.send(op, wav, **fields))
        return (time.monotonic() - start) * 1000, reply

    def close(self):
        self.process.stdin.close()
        return self.process.wait(5)


def footprint(pid):
    out = subprocess.run(["footprint", "-p", str(pid)], capture_output=True, text=True).stdout
    match = re.search(r"Footprint:\s*([\d.]+ \w+)", out)
    return match.group(1) if match else "unknown"


def summary(name, values):
    values = sorted(values)
    p95 = values[min(len(values) - 1, int(len(values) * 0.95))]
    print(f"{name:34} n={len(values):<3} median {statistics.median(values):4.0f}  "
          f"p95 {p95:4.0f}  max {values[-1]:4.0f} ms", flush=True)


def waits(recognizer, wavs, language, runs, vocabulary, label=""):
    """Alternates both cases, with the same pause, so that they are comparable."""
    times, texts = {"prepared": [], "not prepared": []}, {}
    for i in range(runs):
        path, wav = wavs[i % len(wavs)]
        for case in sorted(times, reverse=i % 2):
            if case == "prepared":
                recognizer.call("prepare", language=language, vocabulary=vocabulary)
            time.sleep(0.5)
            elapsed, reply = recognizer.call("transcribe", wav, language=language, vocabulary=vocabulary)
            if "error" in reply:
                raise SystemExit(f"{path}: {reply}")
            times[case].append(elapsed)
            texts.setdefault(path, set()).add(reply["text"])
    for case, values in times.items():
        summary(case + label, values)
    return texts


class Speech:
    """Asks Read-This for speech, one request after another, until stopped.

    It reads as fast as it can, so Piper never rests. That is the worst case.
    """
    def __init__(self, url):
        self.url = url + "?" + urllib.parse.urlencode({"text": TEXT, "voice": "es_MX-claude-high"})
        self.stopped = threading.Event()
        self.audio = self.elapsed = 0.0
        self.lead = float("inf")  # least audio ahead of a player that started with the first block
        self.thread = threading.Thread(target=self._run)

    def _run(self):
        while not self.stopped.is_set():
            start = time.monotonic()
            with urllib.request.urlopen(self.url, timeout=60) as response:
                header = response.read(44)
                rate = int.from_bytes(header[28:32], "little")
                first, audio = None, 0.0
                while not self.stopped.is_set() and (block := response.read1(65536)):
                    now = time.monotonic()
                    if first is None:
                        first = now
                    else:
                        self.lead = min(self.lead, audio - (now - first))
                    audio += len(block) / rate
            self.audio += audio
            self.elapsed += time.monotonic() - start

    def __enter__(self):
        self.thread.start()
        time.sleep(1)
        return self

    def __exit__(self, *_):
        self.stopped.set()
        self.thread.join()

    def report(self, name):
        print(f"{name}: speech generated at {self.audio / self.elapsed:.1f}x real time, "
              f"longest gap for a player {max(0, -self.lead) * 1000:.0f} ms", flush=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("wavs", nargs="+")
    parser.add_argument("--language", default="es-CL")
    parser.add_argument("--runs", type=int, default=20)
    parser.add_argument("--vocabulary", default="", help="comma-separated terms")
    parser.add_argument("--tts", help="URL of Read-This, such as http://monet.ppamo:5002/speech")
    args = parser.parse_args()
    wavs = [(p, Path(p).read_bytes()) for p in args.wavs]
    vocabulary = [t for t in args.vocabulary.split(",") if t]

    r = Recognizer(args.language)
    print(f"startup {r.startup_ms:.0f} ms, {r.ready}, footprint {footprint(r.process.pid)}")
    for path, found in waits(r, wavs, args.language, args.runs, vocabulary).items():
        print(f"  {path}: {' | '.join(sorted(found))}")
    print(f"footprint {footprint(r.process.pid)}")

    if args.tts:
        with Speech(args.tts) as alone:
            time.sleep(10)
        alone.report("Piper alone")
        with Speech(args.tts) as busy:
            waits(r, wavs, args.language, args.runs, vocabulary, ", Piper busy")
        busy.report("Piper while recognizing")

    # Cancel at different moments, then check that nothing is left running.
    late, cancelled = 0, []
    for i in range(20):
        path, wav = wavs[i % len(wavs)]
        id = r.send("transcribe", wav, language=args.language)
        time.sleep(i * 0.01)
        start = time.monotonic()
        r.send("cancel", target=id)
        reply = r.wait(id)
        cancelled.append((time.monotonic() - start) * 1000)
        late += reply.get("error") != "cancelled"
    summary("cancellation", cancelled)
    print(f"  {late} of 20 finished before the cancellation")
    waits(r, wavs, args.language, 3, vocabulary, ", after cancelling")
    print(f"footprint {footprint(r.process.pid)}, exit code {r.close()}")


if __name__ == "__main__":
    main()
