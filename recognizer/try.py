"""Transcribes one recording, in any format that macOS can read."""
import subprocess, sys, tempfile
from pathlib import Path
from bench import Recognizer

source, language = sys.argv[1:3]
with tempfile.TemporaryDirectory() as folder:
    wav = Path(folder) / "audio.wav"
    subprocess.run(["afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", source, wav], check=True)
    recognizer = Recognizer(language)
    elapsed, reply = recognizer.call("transcribe", wav.read_bytes(), language=language,
                                     vocabulary=["Docker", "Kubernetes"])
    recognizer.close()
if "error" in reply:
    sys.exit(f"{reply['error']}: {reply['message']}")
print(reply["text"] or "(silence)")
print(f"{reply['audio_ms'] / 1000:.1f} s of audio, {elapsed:.0f} ms")
