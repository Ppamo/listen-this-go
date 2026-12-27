# Listen-This — Speech-to-Text Service

*RFC 001 · Draft 0.5 · December 27, 2026 · Proposed. Companion to [Read-This v1](/030-projects/web-tts/v1).*

## 1. Summary

Listen-This turns short spoken questions, in Spanish or English, into text for the devices on the local network. Its first client is the Read-This extension, running in Chromium on a Raspberry Pi 4.

It is a native macOS service on `monet` (Apple M1, 8 GB RAM), at `http://monet.ppamo:5003`. It has two programs, installed and started as one:

- **Server:** written in Go. It is the only entry point for clients.
- **Recognizer:** a small Swift program that the server starts and keeps running. It does the recognition with Apple Speech.

To answer quickly, the speech model stays loaded, and the extension tells the service when a recording starts, so that it gets ready while the person speaks.

All processing happens on the local network. No audio or text is sent to a cloud service.

### 1.1 Changes since draft 0.4

The server of phase 1 exists, without the installer. Its code settled some details:

| Topic | Draft 0.5 |
| --- | --- |
| Announcement of a language that is not available | Still 202; the failure only appears in the log |
| Failed recognition | 500, `recognition_failed` |
| Restart of the recognizer | After 1 second, and up to 30 if it keeps failing |
| Path of the recognizer | `STT_RECOGNIZER` |

## 2. Scope

**In scope**

- Microphone capture in the Read-This extension.
- Transcription of recordings of up to 30 seconds, in a language chosen by the client.
- Getting ready while the person is still speaking.
- A configurable vocabulary for technical terms.
- Cancellation, health check, installation and automatic restart.

**Out of scope**

- The LLM that will answer the questions. The service must work without one.
- Wake words, hands-free use and echo cancellation.
- Automatic language detection.
- Access from the Internet.

## 3. Architecture

```mermaid
flowchart LR
    subgraph pi["Raspberry Pi 4 · Chromium"]
        mic["Microphone"]
        ext["Read-This extension"]
    end
    subgraph monet["monet · macOS"]
        subgraph service["Listen-This · launchd"]
            api["Server<br/>Go · port 5003"]
            rec["Recognizer<br/>Swift · child process"]
        end
        apple["Apple Speech"]
        tts["Read-This server<br/>port 5002"]
    end
    mic --> ext
    ext -->|"prepare, WAV"| api
    api -->|"text"| ext
    ext -->|"GET /speech"| tts
    api -->|"pipes"| rec
    rec --> apple
```

### 3.1 Responsibilities

| Component | Responsibilities |
| --- | --- |
| Extension | Microphone permission, announcing the recording, recording, conversion to WAV, pausing and resuming the reading, showing the text |
| Server | Public API, validation, limits, queue, vocabulary, error messages, logs, test page, running the recognizer |
| Recognizer | Loading models, recognition, cancellation, and reporting whether each language's model is ready |

Clients never see Apple-specific types or names. In the server, the engine sits behind a Go interface with two operations, `Prepare` and `Transcribe`, so it can be replaced without changing the API.

### 3.2 A question, step by step

```mermaid
sequenceDiagram
    participant E as Extension
    participant S as Server
    participant R as Recognizer
    E->>E: Pause the reading and start recording
    E->>S: POST /v1/prepare
    S-->>E: 202, at once
    S->>R: Prepare the language
    Note over E,R: The person speaks while the model gets ready
    E->>E: Stop and convert to WAV
    E->>S: POST /v1/transcribe
    S->>R: Audio and vocabulary
    R-->>S: Text
    S-->>E: Text
```

If the client disconnects or the deadline expires, the server cancels the recognition.

## 4. Server

### 4.1 API

| Request | Response |
| --- | --- |
| `POST /v1/prepare` | 202 at once; the service gets ready for a recording |
| `POST /v1/transcribe` | The text of a recording |
| `GET /health` | 200 when the recognizer runs and the default language is ready, otherwise 503 |
| `GET /` | Test page |

The body of a transcription request is the WAV file itself. Both `POST` requests take the language in the query, and it is required:

```bash
curl -X POST 'http://monet.ppamo:5003/v1/prepare?language=es-CL'

curl --data-binary @question.wav -H 'Content-Type: audio/wav' \
  'http://monet.ppamo:5003/v1/transcribe?language=es-CL'
```

```json
{
  "text": "Puedes explicarme con más detalle la última idea del texto",
  "language": "es-CL",
  "audio_ms": 5979,
  "processing_ms": 214
}
```

Silence is a successful response with an empty `text`. An unsupported language is an error; the server never switches to another one.

The test page accepts a WAV file. Browsers only allow the microphone in secure contexts, and a plain HTTP page on the network is not one. Extension pages are.

### 4.2 Announcing a recording

`POST /v1/prepare` tells the service that a recording has started and that its audio will arrive soon. The recognizer then prepares the recognition for that language, and the next transcription in that language uses it.

- It is only a hint. A transcription without it works the same, but may take longer.
- It has no body and creates no session. Repeating it does no harm.
- The server answers without waiting for the model, so it is 202 even if the language turns out not to be available. The transcription will say so.
- An announcement that arrives while another is being attended to is ignored.
- If a recognition is running, the announcement is ignored: the model is already in use.
- If no audio arrives in 60 seconds, because the recording was discarded, what was prepared is released. The model itself stays loaded.

The server sends the vocabulary to the recognizer when it prepares, not only with the recording. With the model loaded, preparing without the vocabulary saved nothing; with it, about 0.1 s.

It also helps when the language has not been used yet (0.34 s without it, 0.22 s with it, three runs each). It may help more when the service has been idle for hours and macOS has moved the model out of memory. That is likely on `monet`, which was using 11 GB of swap, but has not been measured.

### 4.3 Audio format

WAV, 16-bit PCM, 16,000 Hz, one channel. On `monet`, both Apple transcribers list this format as compatible, so nothing needs to resample it. Thirty seconds take about 940 KB, which is negligible on the local network.

### 4.4 Errors

```json
{ "error": "unsupported_language", "message": "Language xx-XX is not available" }
```

| Status | Condition |
| --- | --- |
| 400 | Missing language or invalid WAV |
| 413 | Recording over the limit |
| 415 | Not `audio/wav`, or a WAV in another format |
| 422 | Language that Apple Speech does not support |
| 429 | Busy; includes `Retry-After` |
| 500 | The recognition failed |
| 503 | Recognizer unavailable, or supported language whose model is not installed |
| 504 | Deadline expired |

### 4.5 Limits

| Limit | Initial value |
| --- | --- |
| Request body | 1 MiB |
| Recording | 30 seconds |
| Total deadline | 15 seconds |
| Recognitions at a time | 1 |
| Requests waiting | 1 |

### 4.6 Vocabulary

Apple Speech accepts a list of expected terms. In a test it fixed "Docker", which was otherwise heard as "Duque". The server reads one optional file per language, such as `vocabulary/es.txt`, with one term per line, and sends the terms when it prepares and with each recording. Applying them takes about 0.1 s, which the announcement hides.

It is a hint, not a guarantee: "máquina virtual" was in the list and was still heard as "máquina habitual".

## 5. Recognizer

### 5.1 Engine

`SpeechAnalyzer` with `DictationTranscriber` and the `longDictation` preset.

| Option | Decision |
| --- | --- |
| `DictationTranscriber` | Selected. `es-CL` and `en-US` are already installed and gave results. Both work in the same process |
| `SpeechTranscriber` | To compare in phase 0. Gave correct English; `es-CL` is supported but needs a download |
| `SFSpeechRecognizer` | Discarded: older API, not needed on this macOS version |
| Parakeet v3 or Whisper | Plan B, if Spanish accuracy is not enough |

`shortDictation` was discarded: it returned the text but never marked a result as final.

The recognizer must check that a language's model is on the Mac before using it, and must not download models while serving a request. They are installed once, during setup.

### 5.2 Keeping the model ready

- At startup, the recognizer prepares the default language with `prepareToAnalyze`, before the service reports that it is healthy.
- It uses the `processLifetime` retention option, which asks macOS to keep the model until the program ends.
- On each announcement, it prepares a new analyzer, with the vocabulary, for the recording that is coming.

The model does not live in the recognizer, but in a process that macOS starts for it, `localspeechrecognition`, which ends a little after the recognizer does. See 10.2 for the memory of both.

### 5.3 Link with the server

The server starts the recognizer as a child process and talks to it through its standard input and output. Each request is a line of JSON, followed by the WAV if there is one; each response is a line of JSON. There is no internal port to protect.

- If the recognizer ends, the server starts it again after 1 second, or up to 30 if it keeps failing, and `/health` returns 503 until it is ready.
- If it does not confirm a cancellation within 2 seconds, the server restarts it.
- If the server ends, the recognizer sees its input close and ends too.

The recognizer refuses a second recognition while one is running; the queue belongs to the server.

Audio stays in memory, and no files are written.

## 6. Installation

`make install` runs the tests, builds both programs, copies them to a fixed directory and loads one LaunchAgent with `RunAtLoad` and `KeepAlive`. `make uninstall` removes it. Building requires Go and Xcode, both already on `monet`.

| Setting | Value |
| --- | --- |
| `STT_ADDRESS` | `monet.ppamo:5003`, so that it only listens on the LAN address |
| `STT_DEFAULT_LANGUAGE` | `es-CL` |
| `STT_VOCABULARY` | Directory with the vocabulary files. They are read again for each request |
| `STT_RECOGNIZER` | Path of the recognizer; by default, next to the server |

Logs go to `~/Library/Logs/listen-this.log`.

- **Login:** a LaunchAgent only runs while the user is logged in. After a reboot, `monet` needs a login before the service is available.
- **Network:** if the address is not available yet, the server exits and launchd tries again.
- **Firewall:** it is off on `monet`. If it is turned on, it must allow the server.
- **Isolation:** without a container, the service runs with the user's permissions and without memory or CPU limits. The limits on requests become more important.

## 7. Extension

### 7.1 Recording

1. One button starts the recording. The extension pauses the reading and opens the microphone.
2. As soon as the recording starts, it sends `POST /v1/prepare`. It does not wait for the answer, and ignores any failure.
3. It also cancels the preload of the next paragraph, so that Read-This does not compete for the CPU. The preload starts again when the text arrives or the recording is discarded.
4. The same button stops the recording. The extension converts it to WAV with the browser's own audio functions and sends it.
5. The text is shown so that it can be corrected. The reading resumes only when the user asks for it.

Closing the side panel stops the microphone and discards the recording.

### 7.2 Permissions

Extension developers report that [a side panel cannot show the microphone prompt](https://groups.google.com/a/chromium.org/g/chromium-extensions/c/0E-rWDb98J4). The extension therefore opens a page of its own in a tab, once, to ask for it. This must be confirmed in Chromium on the Raspberry Pi.

The current host permission, `http://monet.ppamo/*`, already covers port 5003.

### 7.3 Reading position and context

Read-This reads pages paragraph by paragraph and keeps the audio of the current one in memory.

- **Resuming** continues from the audio already in memory. Only a paragraph with more than about two minutes of audio left to download keeps its connection to the server open during a pause.
- **Context** for a future question can include the current paragraph, not just the whole document. With selected or pasted text, the whole text is a single segment.

Answers, once there is an LLM, need a second player so that the reading keeps its place.

## 8. Security and privacy

The local network is the security boundary, as in Read-This: the server has no authentication and uses unencrypted HTTP. A token would travel unencrypted as well, so it would add little. This requires that:

- The router does not forward port 5003.
- Guests use a separate network.

Anyone on the network can use the service, and could intercept the audio in transit. If that stops being acceptable, the answer is TLS together with authentication, not a token alone.

| Data | Policy |
| --- | --- |
| Audio | Memory only |
| Text | Returned to the client; never stored or logged |
| Logs | Language, durations, status and error code |

## 9. Failures

| Failure | Behavior |
| --- | --- |
| Announcement lost or failed | The transcription works the same, perhaps more slowly |
| Model missing | 503 at once. No other engine or cloud service is used |
| Recognizer crash | The server restarts it; the current request fails |
| Server crash | launchd restarts the service |
| Client disconnects | Recognition is cancelled |
| Server busy | 429 with `Retry-After` |
| `monet` asleep or logged out | The service is unavailable; the extension says so and keeps the reading paused |

The extension never repeats a transcription on its own.

## 10. Measurements

Taken on `monet` on December 26 and 27, 2026, with macOS 27.2.1, in normal use. The audio was generated by Read-This, in sentences of 5 to 6.5 seconds, so it is clean, synthetic speech. The network and the recording are not included. They can be repeated with `recognizer/bench.py`.

### 10.1 Wait after the end of the audio

`es-CL`, with a vocabulary of four terms and the model loaded. Cases alternate, with the same pause before each one.

| Case | Runs | Median | Maximum |
| --- | ---: | ---: | ---: |
| **Prepared** | 15 | **0.25 s** | 0.29 s |
| Not prepared | 15 | 0.35 s | 0.45 s |
| **Prepared, Piper busy** | 15 | **0.21 s** | 0.37 s |
| Not prepared, Piper busy | 15 | 0.38 s | 0.50 s |

With 100 prepared recognitions in a row, the median was 0.19 s and the maximum 0.40 s. In a shorter test of 9 runs per case, one prepared recognition took 0.62 s.

**Outlier:** in a later run, one recognition out of 53 without preparing and with Piper busy took 3.0 s. The cause is not known; the Mac was using 11 GB of swap. None of the 53 prepared ones with Piper busy took more than 0.37 s, but that is not enough to say that preparing avoids it.

Draft 0.3 credited preparing the model with a larger saving. That came from a few runs that were not comparable.

"Piper busy" is the worst case: a client that asks for speech without a pause. Meanwhile, Read-This kept generating it at about 6 times real time, with no gaps for a player.

The recognizer starts and gets ready in 0.14–1.3 s.

### 10.2 Memory

| Process | Memory |
| --- | --- |
| Recognizer | 6 MB, stable over 100 recognitions |
| `localspeechrecognition`, only Spanish | About 38 MB |
| `localspeechrecognition`, both languages | About 54 MB |

These are the figures of `footprint`. They leave out about 325 MB of mapped files, of which 45 MB were in memory; macOS can discard those without using swap. Memory that macOS may use for the model in other processes was not found, but cannot be ruled out.

### 10.3 Cancellation

20 recognitions were cancelled between 0 and 0.2 s after they were sent. All of them stopped, in 66 ms at most, and the following ones took the usual time. In a repetition, one of the 20 had already finished when it was cancelled.

### 10.4 Accuracy

| Said | Recognized in Spanish |
| --- | --- |
| "la última idea del texto y darme un ejemplo" | Correct |
| "un contenedor de Docker y una máquina virtual" | "un contenedor de Duque y una máquina habitual" |
| "Resume el párrafo sobre Kubernetes" | "Presume el párrafo sobre Kubernetes" |

The vocabulary fixed "Docker", but not "virtual" or "Resume", which were also in it. Both English sentences were correct with `DictationTranscriber`. Spanish accuracy is the main open risk.

## 11. Alternatives

| Alternative | Why not |
| --- | --- |
| Go server in Docker and a Swift bridge | A Linux container cannot use Apple Speech, so it would only forward requests to the Mac, at the cost of two deployments and an internal port |
| Only Swift, without Go | One program instead of two, but the API would depend on the engine's language, and changing the engine would be harder |
| A new process for each request | Simpler, but it cannot keep the model prepared |
| Parakeet v3 on ONNX Runtime | [A measurement on an M1](https://huggingface.co/OpenASR/parakeet-tdt-0.6b-v3), with another runtime, shows about 1 GB of memory. Kept as plan B |
| Sending the audio while speaking | Saves about 0.1 s more, but needs a WebSocket, sessions and capture in blocks. Deferred |
| Cloud service | Audio would leave the local network |

## 12. Plan

| Phase | Deliverable | Done when |
| --- | --- | --- |
| 0 — Validation | Test program in Swift and about 20 recorded questions | See below |
| 1 — Service | Server, recognizer and installer | A WAV sent from another device returns its text; announcements, cancellation and errors are tested |
| 2 — Extension | Recording button and text in the side panel | Works on the Raspberry Pi, including pausing and resuming |
| 3 — Conversation | Separate RFC for the LLM | — |
| 4 — Streaming | Partial results while speaking | Only if there is a need to see the text while speaking |

Streaming is feasible: with the progressive presets, `DictationTranscriber` returned about 20 partial results per sentence.

### 12.1 Phase 1 status

- [x] API, queue, limits, cancellation and restart of the recognizer, with tests.
- [x] A WAV sent to the LAN address of `monet` returns its text.
- [ ] The same, sent from another device.
- [ ] Installer and LaunchAgent.

### 12.2 Phase 0 checks

- [ ] Accuracy with a real voice and the Raspberry Pi's microphone, in both languages. Agree on what is acceptable after the first results.
- [ ] If Spanish is not good enough, compare `SpeechTranscriber` with `es-CL` and Parakeet v3 on the same recordings.
- [ ] Recognition with the Internet disconnected.
- [ ] Recognition from a LaunchAgent, after a reboot and after sleep, without permission dialogs.
- [ ] Wait after several idle hours, with and without the announcement.
- [x] Wait with the model loaded while Read-This generates speech.
- [x] Memory used by the loaded model.
- [ ] Cause and frequency of the 3-second outlier (10.1).

### 12.3 Acceptance targets

- From the end of the recording to the text in the extension: 1 second or less in 95% of questions of 5 to 10 seconds.
- No audible gaps in Read-This while a recording is transcribed.
- No recognition left running after repeated cancellations.

## 13. Decisions

| ID | Decision | Status |
| --- | --- | --- |
| D01 | macOS and languages: 27.2.1, with `es-CL` and `en-US` installed for `DictationTranscriber` | Verified |
| D02 | Native service, without Docker | Decided |
| D03 | The extension announces each recording with `POST /v1/prepare` | Decided |
| D04 | The model stays loaded while the service runs | Verified: it uses little memory |
| D05 | Access: local network, without tokens or TLS | Proposed |
| D06 | Other engine: chosen by configuration, never automatically | Proposed |
| D07 | Activation: one button to start and stop. A physical key can come later | Proposed |
| D08 | LLM provider | Open, outside this RFC |

## 14. Repository layout

```text
listen-this-go/
  *.go           server and its tests
  index.html     test page
  recognizer/    Swift program and its benchmark
  vocabulary/    terms for each language
  launchd/       LaunchAgent template
  testdata/      recordings and their expected text
  Makefile       build, test, install and uninstall
```

The changes to the extension belong to the `read-this-go` repository.

## 15. References

- [Read-This v1](/030-projects/web-tts/v1)
- [Apple Speech](https://developer.apple.com/documentation/speech)
