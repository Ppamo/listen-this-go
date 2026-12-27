# **Listen-This — Hybrid Speech-to-Text Service**

**Engineering Design Review**

| Metadata     | Value                          |
| ------------ | ------------------------------ |
| Document     | RFC 001                        |
| Version      | Draft 0.1                      |
| Date         | December 26, 2026              |
| Status       | Proposed — For team discussion |
| Project      | Raspberry Kiosk                |
| Service      | Listen-This                    |
| Architecture | Hybrid — Docker + Native macOS |
| Target host  | `monet.ppamo`                  |
| Hardware     | Apple M1, 8 GB RAM             |

## **1. Executive Summary**

Introduce a LAN speech-to-text (STT) service for Read-This using a containerized Go API and a native Swift bridge on `monet`, an Apple M1 Mac with 8 GB RAM.

The Go service owns the public contract and operational controls; the bridge owns Apple Speech recognition. Chromium on the Raspberry Pi remains a thin client.

This preserves Docker Compose as the public service deployment mechanism without attempting to run macOS frameworks inside a Linux container.

### **1.1. Decision Requested**

Approve the hybrid architecture for a proof of concept, not production rollout.

Confirm whether native Apple Speech meets offline, language, latency and unattended operation requirements before committing to it as the default engine.

### **1.2. Existing System and Constraints**

Read-This v1 runs Go/Piper on `monet` at:

```
http://monet.ppamo:5002
```

The MV3 extension sends selected or pasted text and plays a single streaming WAV response through HTML audio. Text cleanup and segmentation are server-side.

| Component                  | Current configuration  |
| -------------------------- | ---------------------- |
| TTS server                 | Read-This v1           |
| TTS engine                 | Piper                  |
| Server language            | Go                     |
| Server deployment          | Docker Compose         |
| Server hardware            | Apple M1               |
| Host memory                | 8 GB                   |
| TTS container CPU limit    | 4 CPUs                 |
| TTS container memory limit | 768 MB                 |
| Client hardware            | Raspberry Pi 4         |
| Client memory              | 4 GB                   |
| Client application         | Chromium MV3 extension |
| Audio playback             | Native HTML audio      |
| Audio format               | Streaming WAV          |

The extension currently has no sentence-to-audio mapping and does not retain reading history.

These are baseline facts from the December 25 design, not new requirements.

### **1.3. Scope**

#### **In Scope**

- Microphone capture.
- Audio transport.
- Audio normalization.
- Speech-to-text transcription.
- Language selection.
- Request cancellation.
- Service health and readiness.
- Deployment and service supervision.
- Read-This client integration.

#### **Out of Scope**

- LLM selection.
- Prompt engineering.
- Retrieval-augmented generation.
- Wake-word detection.
- Full-duplex acoustic echo cancellation.
- Changes to Piper synthesis.

A future LLM may be local or cloud-based. The STT service must not depend on it.

## **2. Architecture and Boundaries**

### **2.1. High-Level Architecture**

\#chatgpt-mermaid-\_r_i3k\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i3k\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i3k\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i3k\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i3k\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i3k\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i3k\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i3k\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i3k\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i3k\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i3k\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i3k\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i3k\_ p{margin:0;}#chatgpt-mermaid-\_r_i3k\_ .label{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .cluster-label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .cluster-label span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_i3k\_ .label text,#chatgpt-mermaid-\_r_i3k\_ span{fill:rgb(255, 255, 255);color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .node rect,#chatgpt-mermaid-\_r_i3k\_ .node circle,#chatgpt-mermaid-\_r_i3k\_ .node ellipse,#chatgpt-mermaid-\_r_i3k\_ .node polygon,#chatgpt-mermaid-\_r_i3k\_ .node path{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .rough-node .label text,#chatgpt-mermaid-\_r_i3k\_ .node .label text,#chatgpt-mermaid-\_r_i3k\_ .image-shape .label,#chatgpt-mermaid-\_r_i3k\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_i3k\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .rough-node .label,#chatgpt-mermaid-\_r_i3k\_ .node .label,#chatgpt-mermaid-\_r_i3k\_ .image-shape .label,#chatgpt-mermaid-\_r_i3k\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_i3k\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_i3k\_ .root .anchor path{fill:rgba(255, 255, 255, 0.4980392156862745)!important;stroke-width:0;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i3k\_ .arrowheadPath{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i3k\_ .edgePath .path{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .flowchart-link{stroke:rgba(255, 255, 255, 0.4980392156862745);fill:none;}#chatgpt-mermaid-\_r_i3k\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i3k\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i3k\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i3k\_ .labelBkg{background-color:rgba(24, 24, 24, 0.5);}#chatgpt-mermaid-\_r_i3k\_ .cluster rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgba(255, 255, 255, 0.082);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .cluster text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ .cluster span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:12px;background:rgba(255, 255, 255, 0.03137254901960784);border:1px solid rgba(255, 255, 255, 0.082);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_i3k\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i3k\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_i3k\_ .icon-shape,#chatgpt-mermaid-\_r_i3k\_ .image-shape{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i3k\_ .icon-shape p,#chatgpt-mermaid-\_r_i3k\_ .image-shape p{background-color:rgba(24, 24, 24, 1);padding:2px;}#chatgpt-mermaid-\_r_i3k\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_i3k\_ .image-shape .label rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i3k\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_i3k\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_i3k\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i3k\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i3k\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i3k\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i3k\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i3k\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i3k\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i3k\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i3k\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i3k\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_i3k\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_i3k\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .node rect,#chatgpt-mermaid-\_r_i3k\_ .node circle,#chatgpt-mermaid-\_r_i3k\_ .node ellipse,#chatgpt-mermaid-\_r_i3k\_ .node polygon,#chatgpt-mermaid-\_r_i3k\_ .node path{fill:rgb(0, 40, 77);stroke:rgba(255, 255, 255, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_i3k\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_i3k\_ .mermaid-decision .label-container{fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_i3k\_ .edgePaths .flowchart-link{stroke:rgba(255, 255, 255, 0.498);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_i3k\_ .marker{fill:rgba(255, 255, 255, 0.498);stroke:rgba(255, 255, 255, 0.498);}#chatgpt-mermaid-\_r_i3k\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}Future LLM Infrastructuremonet · Apple M1 · 8 GB RAMRaspberry Pi 4Native macOSDocker DesktopLLM GatewayLocal LLMCloud LLMSTT BridgeSwift · Port 15003Apple Speech FrameworkAVFoundationListen-This APIGo · Port 5003Read-This TTSGo + Piper · Port 5002MicrophoneRead-This MV3 ExtensionSpeakersPrivate HTTP / WebSocketAudio / TranscriptText / WAVQuestion / Answer

The API is the only STT entry point for LAN clients.

The native bridge is an internal dependency, not a second public service.

Docker reaches it via:

```
host.docker.internal
```

Reachability and restricted binding must be proven on the installed Docker Desktop version.

No client depends on Apple-specific types or model identifiers.

### **2.2. Component Responsibilities**

| Component            | Responsibilities                                                                                                      |
| -------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Go API               | Request validation, limits, authentication, routing, format negotiation, normalized results, cancellation and metrics |
| Swift bridge         | Asset readiness, audio conversion, Speech session lifecycle, language resolution, native errors and resource cleanup  |
| Chromium extension   | Microphone permission, capture, playback pause/resume, user-visible state, transcript and future LLM context          |
| LLM gateway (future) | Provider selection, conversation state and document context; independent of STT                                       |

### **2.3. Alternatives Considered**

| Alternative                    | Trade-off                                                                                                |
| ------------------------------ | -------------------------------------------------------------------------------------------------------- |
| Native Swift API only          | Simpler and fewer hops; loses containerized public API                                                   |
| All Docker / Whisper.cpp CPU   | Portable and self-contained; no native Apple Speech or Metal                                             |
| Hybrid architecture (selected) | Stable Go contract and native recognition; requires two supervised processes and a secured host boundary |

### **2.4. Engine Abstraction**

Use an engine adapter in Go so a future Whisper or Sherpa-ONNX backend can implement the same contract.

Do not silently switch engines or send audio to a cloud service.

## **3. Public API Contract**

### **3.1. Base URL**

Proposed base URL:

```
http://monet.ppamo:5003/v1
```

JSON responses use UTF-8.

All operational routes require the configured LAN access policy. Liveness may be exposed only to local health probes.

### **3.2. Endpoints**

| Method | Endpoint           | Contract                                                                       |
| ------ | ------------------ | ------------------------------------------------------------------------------ |
| GET    | `/healthz`         | Process liveness; HTTP 200 if API loop is healthy                              |
| GET    | `/readyz`          | HTTP 200 only when bridge and default language assets are ready; otherwise 503 |
| GET    | `/v1/capabilities` | Engine, installed locales, accepted formats, limits and streaming availability |
| POST   | `/v1/transcribe`   | Multipart audio and language; final transcript, no persistent job              |
| GET    | `/`                | Minimal test UI; microphone capture requires a secure browser context          |
| WS     | `/v1/stream`       | Phase 2; negotiated audio and incremental events                               |

### **3.3. Batch Transcription Request**

```
curl -X POST \
    http://monet.ppamo:5003/v1/transcribe \
    -H "Authorization: Bearer $TOKEN" \
    -F "audio=@question.webm" \
    -F "language=es-CL"
```

### **3.4. Batch Transcription Response**

```
{
  "request_id": "req-123",
  "text": "Explain the last idea",
  "language": "en-US",
  "engine": "apple-speech",
  "on_device": true,
  "audio_duration_ms": 4200,
  "processing_time_ms": 850
}
```

The example response is illustrative and corresponds to an English request, not the Spanish curl example.

Locale is explicit. Unsupported locales return an error rather than silently falling back.

`processing_time_ms` measures server processing after upload, including queue and bridge work.

Audio duration is decoded duration. No confidence score is required.

### **3.5. Error Response**

Use a stable error envelope:

```
{
  "error": {
    "code": "unsupported_language",
    "message": "The requested language is not supported",
    "request_id": "req-123"
  }
}
```

### **3.6. HTTP Status Codes**

| Status | Condition                   |
| ------ | --------------------------- |
| 200    | Successful transcription    |
| 400    | Malformed input             |
| 401    | Missing credentials         |
| 413    | Size or duration violations |
| 415    | Unsupported media           |
| 422    | Unsupported locale          |
| 429    | Service saturation          |
| 503    | Bridge unavailable          |
| 504    | Deadline expiry             |

Empty speech is a successful empty transcript.

No automatic retries of audio uploads.

### **3.7. Initial Resource Limits**

| Parameter                      | Proposed value |
| ------------------------------ | -------------- |
| Maximum upload size            | 10 MiB         |
| Maximum decoded audio duration | 30 seconds     |
| Total request deadline         | 45 seconds     |

These limits are initial proposals and must be tuned after testing.

## **4. Audio Transport and Streaming**

### **4.1. Phase 1 — Request/Response**

The extension uses `getUserMedia` and `MediaRecorder` with an explicitly negotiated MIME type.

Prefer WebM/Opus if supported by Chromium. Accept WAV PCM as a reference format.

Browser output is not assumed to be decodable by AVFoundation.

The Go container may use a pinned FFmpeg build to decode WebM/Opus and normalize audio. The bridge uses `AVAudioConverter` to match the native recognizer's required format.

\#chatgpt-mermaid-\_r_i4i\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i4i\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i4i\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i4i\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i4i\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i4i\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i4i\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i4i\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i4i\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i4i\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i4i\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i4i\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i4i\_ p{margin:0;}#chatgpt-mermaid-\_r_i4i\_ .label{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .cluster-label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .cluster-label span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_i4i\_ .label text,#chatgpt-mermaid-\_r_i4i\_ span{fill:rgb(255, 255, 255);color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .node rect,#chatgpt-mermaid-\_r_i4i\_ .node circle,#chatgpt-mermaid-\_r_i4i\_ .node ellipse,#chatgpt-mermaid-\_r_i4i\_ .node polygon,#chatgpt-mermaid-\_r_i4i\_ .node path{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .rough-node .label text,#chatgpt-mermaid-\_r_i4i\_ .node .label text,#chatgpt-mermaid-\_r_i4i\_ .image-shape .label,#chatgpt-mermaid-\_r_i4i\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_i4i\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .rough-node .label,#chatgpt-mermaid-\_r_i4i\_ .node .label,#chatgpt-mermaid-\_r_i4i\_ .image-shape .label,#chatgpt-mermaid-\_r_i4i\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_i4i\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_i4i\_ .root .anchor path{fill:rgba(255, 255, 255, 0.4980392156862745)!important;stroke-width:0;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i4i\_ .arrowheadPath{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i4i\_ .edgePath .path{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .flowchart-link{stroke:rgba(255, 255, 255, 0.4980392156862745);fill:none;}#chatgpt-mermaid-\_r_i4i\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i4i\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i4i\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i4i\_ .labelBkg{background-color:rgba(24, 24, 24, 0.5);}#chatgpt-mermaid-\_r_i4i\_ .cluster rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgba(255, 255, 255, 0.082);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .cluster text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ .cluster span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:12px;background:rgba(255, 255, 255, 0.03137254901960784);border:1px solid rgba(255, 255, 255, 0.082);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_i4i\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i4i\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_i4i\_ .icon-shape,#chatgpt-mermaid-\_r_i4i\_ .image-shape{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i4i\_ .icon-shape p,#chatgpt-mermaid-\_r_i4i\_ .image-shape p{background-color:rgba(24, 24, 24, 1);padding:2px;}#chatgpt-mermaid-\_r_i4i\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_i4i\_ .image-shape .label rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i4i\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_i4i\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_i4i\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i4i\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i4i\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i4i\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i4i\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i4i\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i4i\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i4i\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i4i\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i4i\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_i4i\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_i4i\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .node rect,#chatgpt-mermaid-\_r_i4i\_ .node circle,#chatgpt-mermaid-\_r_i4i\_ .node ellipse,#chatgpt-mermaid-\_r_i4i\_ .node polygon,#chatgpt-mermaid-\_r_i4i\_ .node path{fill:rgb(0, 40, 77);stroke:rgba(255, 255, 255, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_i4i\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_i4i\_ .mermaid-decision .label-container{fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_i4i\_ .edgePaths .flowchart-link{stroke:rgba(255, 255, 255, 0.498);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_i4i\_ .marker{fill:rgba(255, 255, 255, 0.498);stroke:rgba(255, 255, 255, 0.498);}#chatgpt-mermaid-\_r_i4i\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}MicrophoneMediaRecorderWebM / OpusGo APIFFmpeg DecoderPCM WAVSwift BridgeAVAudioConverterApple Speech

Keep decoding bounded and run without shell interpolation.

### **4.2. Canonical Internal Audio Format**

| Property    | Proposed value    |
| ----------- | ----------------- |
| Container   | WAV               |
| Encoding    | PCM signed 16-bit |
| Sample rate | 16,000 Hz         |
| Channels    | 1                 |
| Byte order  | Little-endian     |

The canonical format is subject to validation against Apple's preferred recognition format.

### **4.3. Audio Storage Policy**

No raw audio is written to durable storage.

If a native API requires a file:

- Use a bounded private temporary directory.
- Delete files on all exit paths.
- Sweep stale files at startup.
- Enforce decoded duration and byte limits independently of compressed upload size.

### **4.4. Phase 2 — WebSocket Protocol**

Endpoint:

```
ws://monet.ppamo:5003/v1/stream
```

#### **Session Initialization**

Client:

```
{
  "type": "start",
  "language": "es-CL",
  "format": "pcm_s16le",
  "sample_rate": 16000,
  "channels": 1
}
```

Server:

```
{
  "type": "ready",
  "session_id": "s-123"
}
```

#### **Audio Transmission**

The client sends binary PCM frames of 20–100 ms each.

#### **Partial Result**

```
{
  "type": "partial",
  "segment_id": 0,
  "text": "Explain the last"
}
```

#### **End of Audio**

Client:

```
{
  "type": "end"
}
```

#### **Final Segment**

Server:

```
{
  "type": "final",
  "segment_id": 0,
  "text": "Explain the last idea"
}
```

#### **Session Completion**

Server:

```
{
  "type": "complete",
  "text": "Explain the last idea"
}
```

#### **Cancellation**

Client:

```
{
  "type": "cancel"
}
```

### **4.5. Streaming Semantics**

Partial events replace the current segment. Final events commit it.

The `complete` event contains the authoritative concatenated transcript.

The client may send `cancel` at any point.

On disconnect, cancel the native session and release buffers.

Reject audio before `ready` or after `end`. Enforce frame size, total duration and idle timeout.

Use bounded queues and terminate overloaded sessions rather than dropping speech silently.

### **4.6. Streaming Sequence**

Apple SpeechSwift BridgeGo APIChromiumApple SpeechSwift BridgeGo APIChromium#chatgpt-mermaid-\_r_i60\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i60\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i60\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i60\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i60\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i60\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i60\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i60\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i60\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i60\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i60\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i60\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i60\_ p{margin:0;}#chatgpt-mermaid-\_r_i60\_ .actor{stroke:rgb(31, 78, 148);fill:rgb(26, 40, 61);stroke-width:1;}#chatgpt-mermaid-\_r_i60\_ rect.actor.outer-path[data-look="neo"]{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ rect.note[data-look="neo"]{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ text.actor>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i60\_ .actor-line{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ .innerArc{stroke-width:1.5;stroke-dasharray:none;}#chatgpt-mermaid-\_r_i60\_ .messageLine0{stroke-width:1.5;stroke-dasharray:none;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ .messageLine1{stroke-width:1.5;stroke-dasharray:2,2;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ [id$="-arrowhead"] path{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ .sequenceNumber{fill:rgba(0, 0, 0, 0.4980392157);}#chatgpt-mermaid-\_r_i60\_ [id$="-sequencenumber"]{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ [id$="-crosshead"] path{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i60\_ .messageText{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i60\_ .labelBox{stroke:rgba(255, 255, 255, 0.082);fill:rgba(24, 24, 24, 1);filter:none;}#chatgpt-mermaid-\_r_i60\_ .labelText,#chatgpt-mermaid-\_r_i60\_ .labelText>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i60\_ .loopText,#chatgpt-mermaid-\_r_i60\_ .loopText>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i60\_ .sectionTitle,#chatgpt-mermaid-\_r_i60\_ .sectionTitle>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i60\_ .loopLine{stroke-width:2px;stroke-dasharray:2,2;stroke:rgba(255, 255, 255, 0.082);fill:rgba(255, 255, 255, 0.082);}#chatgpt-mermaid-\_r_i60\_ .note{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i60\_ .noteText,#chatgpt-mermaid-\_r_i60\_ .noteText>tspan{fill:rgb(255, 255, 255);stroke:none;font-weight:normal;}#chatgpt-mermaid-\_r_i60\_ .activation0{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i60\_ .activation1{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i60\_ .activation2{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i60\_ .actorPopupMenu{position:absolute;}#chatgpt-mermaid-\_r_i60\_ .actorPopupMenuPanel{position:absolute;fill:rgb(26, 40, 61);box-shadow:0px 8px 16px 0px rgba(0,0,0,0.2);filter:drop-shadow(3px 5px 2px rgb(0 0 0 / 0.4));}#chatgpt-mermaid-\_r_i60\_ .actor-man circle,#chatgpt-mermaid-\_r_i60\_ line{fill:rgb(26, 40, 61);stroke-width:2px;}#chatgpt-mermaid-\_r_i60\_ g rect.rect{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i60\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i60\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i60\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i60\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i60\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i60\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i60\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}loop[Audio capture]WebSocket connectionstartInitialize sessionInitialize recognizerreadyreadyBinary PCMAudio frameAudio bufferPartial resultpartialpartialendFinalizeFinalize recognitionFinal transcriptfinal / completefinal / complete

### **4.7. Capture Strategy**

For the MVP, use toggle-to-talk or an explicit start/stop control.

Push-to-talk via DOIO is a candidate, but key-up handling and extension focus must be tested.

Streaming PCM via AudioWorklet adds client complexity and is deferred until batch latency is measured.

Voice Activity Detection (VAD) and automatic endpointing are optional later capabilities, not prerequisites for the first release.

## **5. Native Swift Bridge**

### **5.1. Engine Selection**

Prefer `SpeechAnalyzer` with `SpeechTranscriber` on macOS 26 or later if the installed OS, hardware and requested locales support it.

Query supported locales and model asset status at runtime.

Use the system asset installation workflow during provisioning, not on the first user request.

The M1 and exact macOS version must be checked. No particular Spanish regional locale is assumed available.

### **5.2. Alternative Recognition Engines**

| Engine                                    | Role                               |
| ----------------------------------------- | ---------------------------------- |
| `SpeechAnalyzer` + `SpeechTranscriber`    | Preferred native engine            |
| `SpeechAnalyzer` + `DictationTranscriber` | Candidate native fallback          |
| `SFSpeechRecognizer`                      | Candidate for older macOS versions |
| Whisper.cpp                               | Future alternative backend         |
| Sherpa-ONNX                               | Future alternative backend         |

`DictationTranscriber` is a candidate fallback on supported systems.

On older macOS versions, evaluate `SFSpeechRecognizer` with:

```
requiresOnDeviceRecognition = true
```

Verify:

```
supportsOnDeviceRecognition
```

Reject requests if offline recognition cannot be guaranteed.

Never silently permit server-side Apple recognition.

Verify native authorization and entitlement requirements for the selected API and executable packaging.

### **5.3. Internal Bridge Contract**

Proposed internal endpoint:

```
http://host.docker.internal:15003
```

| Route                       | Behavior                                                           |
| --------------------------- | ------------------------------------------------------------------ |
| `GET /internal/ready`       | Engine, asset readiness, available locales and protocol version    |
| `POST /internal/transcribe` | Canonical WAV body; locale and request ID headers; normalized JSON |
| `WS /internal/stream`       | Future session protocol mirroring public event semantics           |
| `GET /internal/health`      | Process liveness only                                              |

Authenticate every internal call using a separate shared secret.

Keep the bridge protocol versioned independently. The API checks compatibility on readiness.

### **5.4. Recognition Lifecycle**

Propagate request deadlines and cancellation to Swift tasks.

Close analyzer input, finalize or cancel recognition and release resources.

A disconnected caller must not leave an active analyzer.

\#chatgpt-mermaid-\_r_i6l\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i6l\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i6l\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i6l\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i6l\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i6l\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i6l\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i6l\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i6l\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i6l\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i6l\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i6l\_ p{margin:0;}#chatgpt-mermaid-\_r_i6l\_ defs [id$="-barbEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ g.stateGroup text{fill:rgb(31, 78, 148);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i6l\_ g.stateGroup text{fill:rgb(255, 255, 255);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i6l\_ g.stateGroup .state-title{font-weight:bolder;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ g.stateGroup rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i6l\_ g.stateGroup line{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;}#chatgpt-mermaid-\_r_i6l\_ .transition{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;fill:none;}#chatgpt-mermaid-\_r_i6l\_ .stateGroup .composit{fill:transparent;border-bottom:1px;}#chatgpt-mermaid-\_r_i6l\_ .stateGroup .alt-composit{fill:#e0e0e0;border-bottom:1px;}#chatgpt-mermaid-\_r_i6l\_ .state-note{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i6l\_ .state-note text{fill:rgb(255, 255, 255);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i6l\_ .stateLabel .box{stroke:none;stroke-width:0;fill:rgb(26, 40, 61);opacity:0.5;}#chatgpt-mermaid-\_r_i6l\_ .edgeLabel .label rect{fill:rgb(26, 40, 61);opacity:0.5;}#chatgpt-mermaid-\_r_i6l\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i6l\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i6l\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i6l\_ .edgeLabel .label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .label div .edgeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .stateLabel text{fill:rgb(255, 255, 255);font-size:10px;font-weight:bold;}#chatgpt-mermaid-\_r_i6l\_ .node circle.state-start{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ .node .fork-join{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ .node circle.state-end{fill:rgb(31, 78, 148);stroke:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_i6l\_ .end-state-inner{fill:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_i6l\_ .node rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i6l\_ .node polygon{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i6l\_ [id$="-barbEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i6l\_ .statediagram-cluster rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i6l\_ .cluster-label,#chatgpt-mermaid-\_r_i6l\_ .nodeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .statediagram-cluster rect.outer{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-state .divider{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i6l\_ .statediagram-state .title-state{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-cluster.statediagram-cluster .inner{fill:transparent;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-cluster.statediagram-cluster-alt .inner{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i6l\_ .statediagram-cluster .inner{rx:0;ry:0;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-state rect.basic{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-state rect.divider{stroke-dasharray:10,10;fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i6l\_ .note-edge{stroke-dasharray:5;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-note rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgb(58, 132, 63);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-note rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgb(58, 132, 63);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_i6l\_ .statediagram-note text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .statediagram-note .nodeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ .statediagram .edgeLabel{color:red;}#chatgpt-mermaid-\_r_i6l\_ [id$="-dependencyStart"],#chatgpt-mermaid-\_r_i6l\_ [id$="-dependencyEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;}#chatgpt-mermaid-\_r_i6l\_ .statediagramTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].statediagram-cluster rect{fill:rgb(26, 40, 61);stroke:url(#chatgpt-mermaid-\_r_i6l\_-gradient);stroke-width:1;}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].statediagram-cluster rect.outer{rx:5px;ry:5px;filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i6l\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i6l\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i6l\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i6l\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i6l\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i6l\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}InitializingReadyFailedRecognizingFinalizingCancelledCompletedCleanup

### **5.5. Implementation Structure**

```
listen-this/
├── server/
│   └── Go API, engine adapter, decoder, limits
├── native/
│   └── Swift Package, Speech engine, bridge routes
├── extension/
│   └── Integration changes or separate PR
├── launchd/
│   └── Service template and installer
├── testdata/
│   └── Consented audio fixtures and transcripts
├── Dockerfile
├── compose.yaml
├── Makefile
└── README.md
```

Use Swift concurrency for per-session lifecycle and a small HTTP implementation, such as Vapor or SwiftNIO, after dependency review.

The Go adapter should expose `Transcribe` and, later, `Stream` operations.

Keep native types and asset-management operations behind the bridge.

## **6. Deployment, Network and Privacy**

### **6.1. Deployment Architecture**

\#chatgpt-mermaid-\_r_i70\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i70\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i70\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i70\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i70\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i70\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i70\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i70\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i70\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i70\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i70\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i70\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i70\_ p{margin:0;}#chatgpt-mermaid-\_r_i70\_ .label{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .cluster-label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .cluster-label span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_i70\_ .label text,#chatgpt-mermaid-\_r_i70\_ span{fill:rgb(255, 255, 255);color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .node rect,#chatgpt-mermaid-\_r_i70\_ .node circle,#chatgpt-mermaid-\_r_i70\_ .node ellipse,#chatgpt-mermaid-\_r_i70\_ .node polygon,#chatgpt-mermaid-\_r_i70\_ .node path{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .rough-node .label text,#chatgpt-mermaid-\_r_i70\_ .node .label text,#chatgpt-mermaid-\_r_i70\_ .image-shape .label,#chatgpt-mermaid-\_r_i70\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_i70\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .rough-node .label,#chatgpt-mermaid-\_r_i70\_ .node .label,#chatgpt-mermaid-\_r_i70\_ .image-shape .label,#chatgpt-mermaid-\_r_i70\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_i70\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_i70\_ .root .anchor path{fill:rgba(255, 255, 255, 0.4980392156862745)!important;stroke-width:0;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i70\_ .arrowheadPath{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i70\_ .edgePath .path{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .flowchart-link{stroke:rgba(255, 255, 255, 0.4980392156862745);fill:none;}#chatgpt-mermaid-\_r_i70\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i70\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i70\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i70\_ .labelBkg{background-color:rgba(24, 24, 24, 0.5);}#chatgpt-mermaid-\_r_i70\_ .cluster rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgba(255, 255, 255, 0.082);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .cluster text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ .cluster span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:12px;background:rgba(255, 255, 255, 0.03137254901960784);border:1px solid rgba(255, 255, 255, 0.082);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_i70\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i70\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_i70\_ .icon-shape,#chatgpt-mermaid-\_r_i70\_ .image-shape{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i70\_ .icon-shape p,#chatgpt-mermaid-\_r_i70\_ .image-shape p{background-color:rgba(24, 24, 24, 1);padding:2px;}#chatgpt-mermaid-\_r_i70\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_i70\_ .image-shape .label rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i70\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_i70\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_i70\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i70\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i70\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i70\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i70\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i70\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i70\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i70\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i70\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i70\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_i70\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_i70\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .node rect,#chatgpt-mermaid-\_r_i70\_ .node circle,#chatgpt-mermaid-\_r_i70\_ .node ellipse,#chatgpt-mermaid-\_r_i70\_ .node polygon,#chatgpt-mermaid-\_r_i70\_ .node path{fill:rgb(0, 40, 77);stroke:rgba(255, 255, 255, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_i70\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_i70\_ .mermaid-decision .label-container{fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_i70\_ .edgePaths .flowchart-link{stroke:rgba(255, 255, 255, 0.498);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_i70\_ .marker{fill:rgba(255, 255, 255, 0.498);stroke:rgba(255, 255, 255, 0.498);}#chatgpt-mermaid-\_r_i70\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}macOS · monetlaunchdDocker DesktopNative Swift BridgeApple Speech FrameworkDocker ComposeListen-This APIRead-This TTSLAN ClientsInternal HTTPPort 5003Port 5002

### **6.2. Docker Compose Configuration**

Illustrative configuration:

```
services:
  listen-this:
    build: ./server

    restart: unless-stopped

    ports:
      - "${HOST_IP}:5003:5003"

    environment:
      STT_BACKEND_URL: http://host.docker.internal:15003
      STT_ENGINE: apple

    secrets:
      - bridge_token
      - api_token

    mem_limit: 256m
    cpus: 1.0

    read_only: true

    tmpfs:
      - /tmp:size=32m

    security_opt:
      - no-new-privileges:true

secrets:
  bridge_token:
    file: ./secrets/bridge_token

  api_token:
    file: ./secrets/api_token
```

Run as a non-root user.

Pin base images and decoder versions.

Add a readiness probe using a compiled health subcommand.

The resource values are initial proposals for the Go layer only, not the native engine.

Docker does not supervise the Swift process.

### **6.3. Native Service Deployment**

Install the ARM64 executable in a controlled directory and a LaunchAgent plist with:

- `RunAtLoad`.
- `KeepAlive`.
- A fixed working directory.

Provision assets and permissions interactively first.

Test logout, reboot, sleep/wake and crash recovery.

Move to LaunchDaemon only if recognition and permissions work without a logged-in user.

Store the bridge secret in a restricted file or Keychain if compatible with unattended startup.

### **6.4. Network Configuration**

| Service           | Host  | Port  | Exposure                   |
| ----------------- | ----- | ----- | -------------------------- |
| Read-This TTS     | monet | 5002  | LAN                        |
| Listen-This API   | monet | 5003  | LAN                        |
| Native STT Bridge | monet | 15003 | Restricted internal access |

Bind public port 5003 to `monet`'s reserved LAN IP.

Try a loopback-only bridge first. If Docker cannot reach it, bind a narrowly scoped host interface and enforce host firewall rules plus bridge authentication.

Never publish port 15003 to the LAN without protection.

Verify access from Docker and denial from another LAN host.

### **6.5. Transport Security**

Use TLS/WSS where feasible, especially for browser microphone test pages.

An HTTP LAN page is not generally a secure browser context.

The extension page is a separate permission context. Test its host permissions and cross-origin requests.

No router port forwarding.

If using HTTP during a trusted-LAN prototype, explicitly accept that traffic and bearer tokens are unencrypted.

### **6.6. Privacy Requirements**

| Data                  | Policy                          |
| --------------------- | ------------------------------- |
| Raw audio             | No durable persistence          |
| Transcripts           | No server-side persistence      |
| Document text         | Not required by the STT service |
| Authentication tokens | Never logged                    |
| Recognition models    | Provisioned and managed locally |
| External inference    | Prohibited                      |
| Operational metrics   | Content-free                    |

Do not log audio, transcripts, tokens or document text.

## **7. Read-This Integration**

### **7.1. Interaction Lifecycle**

\#chatgpt-mermaid-\_r_i7c\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i7c\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7c\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7c\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7c\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i7c\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i7c\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i7c\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i7c\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i7c\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i7c\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i7c\_ p{margin:0;}#chatgpt-mermaid-\_r_i7c\_ defs [id$="-barbEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ g.stateGroup text{fill:rgb(31, 78, 148);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i7c\_ g.stateGroup text{fill:rgb(255, 255, 255);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i7c\_ g.stateGroup .state-title{font-weight:bolder;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ g.stateGroup rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7c\_ g.stateGroup line{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;}#chatgpt-mermaid-\_r_i7c\_ .transition{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;fill:none;}#chatgpt-mermaid-\_r_i7c\_ .stateGroup .composit{fill:transparent;border-bottom:1px;}#chatgpt-mermaid-\_r_i7c\_ .stateGroup .alt-composit{fill:#e0e0e0;border-bottom:1px;}#chatgpt-mermaid-\_r_i7c\_ .state-note{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7c\_ .state-note text{fill:rgb(255, 255, 255);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_i7c\_ .stateLabel .box{stroke:none;stroke-width:0;fill:rgb(26, 40, 61);opacity:0.5;}#chatgpt-mermaid-\_r_i7c\_ .edgeLabel .label rect{fill:rgb(26, 40, 61);opacity:0.5;}#chatgpt-mermaid-\_r_i7c\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i7c\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i7c\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i7c\_ .edgeLabel .label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .label div .edgeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .stateLabel text{fill:rgb(255, 255, 255);font-size:10px;font-weight:bold;}#chatgpt-mermaid-\_r_i7c\_ .node circle.state-start{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ .node .fork-join{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ .node circle.state-end{fill:rgb(31, 78, 148);stroke:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_i7c\_ .end-state-inner{fill:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_i7c\_ .node rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i7c\_ .node polygon{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i7c\_ [id$="-barbEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7c\_ .statediagram-cluster rect{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i7c\_ .cluster-label,#chatgpt-mermaid-\_r_i7c\_ .nodeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .statediagram-cluster rect.outer{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-state .divider{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7c\_ .statediagram-state .title-state{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-cluster.statediagram-cluster .inner{fill:transparent;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-cluster.statediagram-cluster-alt .inner{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7c\_ .statediagram-cluster .inner{rx:0;ry:0;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-state rect.basic{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-state rect.divider{stroke-dasharray:10,10;fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7c\_ .note-edge{stroke-dasharray:5;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-note rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgb(58, 132, 63);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-note rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgb(58, 132, 63);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_i7c\_ .statediagram-note text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .statediagram-note .nodeLabel{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ .statediagram .edgeLabel{color:red;}#chatgpt-mermaid-\_r_i7c\_ [id$="-dependencyStart"],#chatgpt-mermaid-\_r_i7c\_ [id$="-dependencyEnd"]{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1;}#chatgpt-mermaid-\_r_i7c\_ .statediagramTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].statediagram-cluster rect{fill:rgb(26, 40, 61);stroke:url(#chatgpt-mermaid-\_r_i7c\_-gradient);stroke-width:1;}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].statediagram-cluster rect.outer{rx:5px;ry:5px;filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i7c\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i7c\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i7c\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i7c\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i7c\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7c\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}READINGPAUSEDRECORDINGTRANSCRIBINGQUESTION_READYLLM_PENDINGANSWERINGCANCELLEDERRORUser activationOpen microphoneStop recordingTranscript receivedSubmit questionAnswer receivedPlayback completedResume

On activation, pause the original audio before opening the microphone.

Capture until the user stops. Stop microphone tracks and submit audio.

Display the final transcript and optionally allow correction.

A future gateway receives the question and document context, returns a textual answer, and the extension requests the existing `GET /speech` endpoint.

Use a separate HTML audio element for answers.

Resume the original element only after the user requests it or an agreed automatic policy fires.

Never resume both audio elements simultaneously.

### **7.2. Complete Interaction Sequence**

Read-This TTSFuture LLM GatewaySwift BridgeListen-This APIRead-This ExtensionRead-This TTSFuture LLM GatewaySwift BridgeListen-This APIRead-This Extension#chatgpt-mermaid-\_r_i7j\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i7j\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7j\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7j\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7j\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7j\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i7j\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i7j\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i7j\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i7j\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i7j\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i7j\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i7j\_ p{margin:0;}#chatgpt-mermaid-\_r_i7j\_ .actor{stroke:rgb(31, 78, 148);fill:rgb(26, 40, 61);stroke-width:1;}#chatgpt-mermaid-\_r_i7j\_ rect.actor.outer-path[data-look="neo"]{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ rect.note[data-look="neo"]{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ text.actor>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i7j\_ .actor-line{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ .innerArc{stroke-width:1.5;stroke-dasharray:none;}#chatgpt-mermaid-\_r_i7j\_ .messageLine0{stroke-width:1.5;stroke-dasharray:none;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ .messageLine1{stroke-width:1.5;stroke-dasharray:2,2;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ [id$="-arrowhead"] path{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ .sequenceNumber{fill:rgba(0, 0, 0, 0.4980392157);}#chatgpt-mermaid-\_r_i7j\_ [id$="-sequencenumber"]{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ [id$="-crosshead"] path{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7j\_ .messageText{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i7j\_ .labelBox{stroke:rgba(255, 255, 255, 0.082);fill:rgba(24, 24, 24, 1);filter:none;}#chatgpt-mermaid-\_r_i7j\_ .labelText,#chatgpt-mermaid-\_r_i7j\_ .labelText>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i7j\_ .loopText,#chatgpt-mermaid-\_r_i7j\_ .loopText>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i7j\_ .sectionTitle,#chatgpt-mermaid-\_r_i7j\_ .sectionTitle>tspan{fill:rgb(255, 255, 255);stroke:none;}#chatgpt-mermaid-\_r_i7j\_ .loopLine{stroke-width:2px;stroke-dasharray:2,2;stroke:rgba(255, 255, 255, 0.082);fill:rgba(255, 255, 255, 0.082);}#chatgpt-mermaid-\_r_i7j\_ .note{stroke:rgb(58, 132, 63);fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7j\_ .noteText,#chatgpt-mermaid-\_r_i7j\_ .noteText>tspan{fill:rgb(255, 255, 255);stroke:none;font-weight:normal;}#chatgpt-mermaid-\_r_i7j\_ .activation0{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7j\_ .activation1{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7j\_ .activation2{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:hsla(0, 0%, 90%, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7j\_ .actorPopupMenu{position:absolute;}#chatgpt-mermaid-\_r_i7j\_ .actorPopupMenuPanel{position:absolute;fill:rgb(26, 40, 61);box-shadow:0px 8px 16px 0px rgba(0,0,0,0.2);filter:drop-shadow(3px 5px 2px rgb(0 0 0 / 0.4));}#chatgpt-mermaid-\_r_i7j\_ .actor-man circle,#chatgpt-mermaid-\_r_i7j\_ line{fill:rgb(26, 40, 61);stroke-width:2px;}#chatgpt-mermaid-\_r_i7j\_ g rect.rect{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7j\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i7j\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i7j\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i7j\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i7j\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i7j\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7j\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}Pause original audioResume original audioUserOriginal document WAV streamDocument playbackActivate microphoneSpoken questionPOST /v1/transcribePOST /internal/transcribeTranscriptNormalized transcriptQuestion + document contextTextual answerGET /speechAnswer WAV streamSpoken answerResume readingUser

### **7.3. Context and Reading Position**

Retain the selected or pasted source text in panel memory for the current session. Clear it when the session ends.

Capture:

```
audio.currentTime
audio.playbackRate
```

when pausing, but do not interpret these values as a sentence offset.

Read-This currently has no mapping from synthesized fragments to source text.

The MVP supports questions about the entire document, not reliable references to the last sentence.

A later TTS metadata channel or timestamp-to-text map must account for cleanup, segmentation and pauses.

### **7.4. TTS Stream Preservation**

The existing TTS stream may remain paused while the LLM responds.

However, buffering, server backpressure and connection lifetime must be tested over realistic conversation durations.

If the stream is lost, notify the user.

Exact resume is not guaranteed without a text/audio checkpoint mechanism.

Do not silently restart from an estimated sentence.

### **7.5. LLM Boundary**

STT returns text only.

A future Ask-This gateway receives a session ID, question, selected document and optional reading-position metadata.

\#chatgpt-mermaid-\_r_i7v\_{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;fill:rgb(255, 255, 255);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_i7v\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7v\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_i7v\_ .error-icon{fill:rgba(255, 255, 255, 0.03137254901960784);}#chatgpt-mermaid-\_r_i7v\_ .error-text{fill:rgb(255, 255, 255);stroke:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_i7v\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_i7v\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_i7v\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_i7v\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_i7v\_ .marker{fill:rgba(255, 255, 255, 0.4980392156862745);stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7v\_ .marker.cross{stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7v\_ svg{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:14px;}#chatgpt-mermaid-\_r_i7v\_ p{margin:0;}#chatgpt-mermaid-\_r_i7v\_ .label{font-family:-apple-system,"system-ui","Segoe UI",sans-serif;color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .cluster-label text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .cluster-label span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_i7v\_ .label text,#chatgpt-mermaid-\_r_i7v\_ span{fill:rgb(255, 255, 255);color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .node rect,#chatgpt-mermaid-\_r_i7v\_ .node circle,#chatgpt-mermaid-\_r_i7v\_ .node ellipse,#chatgpt-mermaid-\_r_i7v\_ .node polygon,#chatgpt-mermaid-\_r_i7v\_ .node path{fill:rgb(26, 40, 61);stroke:rgb(31, 78, 148);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .rough-node .label text,#chatgpt-mermaid-\_r_i7v\_ .node .label text,#chatgpt-mermaid-\_r_i7v\_ .image-shape .label,#chatgpt-mermaid-\_r_i7v\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_i7v\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .rough-node .label,#chatgpt-mermaid-\_r_i7v\_ .node .label,#chatgpt-mermaid-\_r_i7v\_ .image-shape .label,#chatgpt-mermaid-\_r_i7v\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_i7v\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_i7v\_ .root .anchor path{fill:rgba(255, 255, 255, 0.4980392156862745)!important;stroke-width:0;stroke:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7v\_ .arrowheadPath{fill:rgba(255, 255, 255, 0.4980392156862745);}#chatgpt-mermaid-\_r_i7v\_ .edgePath .path{stroke:rgba(255, 255, 255, 0.4980392156862745);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .flowchart-link{stroke:rgba(255, 255, 255, 0.4980392156862745);fill:none;}#chatgpt-mermaid-\_r_i7v\_ .edgeLabel{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i7v\_ .edgeLabel p{background-color:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i7v\_ .edgeLabel rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i7v\_ .labelBkg{background-color:rgba(24, 24, 24, 0.5);}#chatgpt-mermaid-\_r_i7v\_ .cluster rect{fill:rgba(255, 255, 255, 0.03137254901960784);stroke:rgba(255, 255, 255, 0.082);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .cluster text{fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ .cluster span{color:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system,"system-ui","Segoe UI",sans-serif;font-size:12px;background:rgba(255, 255, 255, 0.03137254901960784);border:1px solid rgba(255, 255, 255, 0.082);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_i7v\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(255, 255, 255);}#chatgpt-mermaid-\_r_i7v\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_i7v\_ .icon-shape,#chatgpt-mermaid-\_r_i7v\_ .image-shape{background-color:rgba(24, 24, 24, 1);text-align:center;}#chatgpt-mermaid-\_r_i7v\_ .icon-shape p,#chatgpt-mermaid-\_r_i7v\_ .image-shape p{background-color:rgba(24, 24, 24, 1);padding:2px;}#chatgpt-mermaid-\_r_i7v\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_i7v\_ .image-shape .label rect{opacity:0.5;background-color:rgba(24, 24, 24, 1);fill:rgba(24, 24, 24, 1);}#chatgpt-mermaid-\_r_i7v\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_i7v\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_i7v\_ .node .neo-node{stroke:rgb(31, 78, 148);}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_i7v\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_i7v\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node .neo-line path{stroke:rgb(31, 78, 148);filter:none;}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_i7v\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_i7v\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7v\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_i7v\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_i7v\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i7v\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(153, 206, 255);}#chatgpt-mermaid-\_r_i7v\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_i7v\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_i7v\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .node rect,#chatgpt-mermaid-\_r_i7v\_ .node circle,#chatgpt-mermaid-\_r_i7v\_ .node ellipse,#chatgpt-mermaid-\_r_i7v\_ .node polygon,#chatgpt-mermaid-\_r_i7v\_ .node path{fill:rgb(0, 40, 77);stroke:rgba(255, 255, 255, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_i7v\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_i7v\_ .mermaid-decision .label-container{fill:rgb(0, 14, 26);stroke:rgb(26, 62, 95);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_i7v\_ .edgePaths .flowchart-link{stroke:rgba(255, 255, 255, 0.498);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_i7v\_ .marker{fill:rgba(255, 255, 255, 0.498);stroke:rgba(255, 255, 255, 0.498);}#chatgpt-mermaid-\_r_i7v\_ :root{--mermaid-font-family:-apple-system,"system-ui","Segoe UI",sans-serif;}Read-This ExtensionListen-This STTRead-This TTSAsk-This GatewayProvider AdapterLocal LLMCloud LLMAudio / TranscriptText / AudioQuestion / Answer

Provider credentials stay server-side.

Local and cloud providers implement a common adapter.

Any transmission of document text to a cloud provider is a separate explicit policy decision.

STT must work with no LLM configured.

### **7.6. Extension Permissions**

Request microphone access from an appropriate extension page with visible user consent.

Restrict host permissions to configured STT/TTS origins. Avoid broad host access.

Test MediaRecorder MIME negotiation, permission denial, device removal and DOIO keyboard shortcuts in Chromium on the Raspberry Pi.

A side-panel close cancels capture and clears session data.

## **8. Reliability and Validation**

### **8.1. Resource and Concurrency Policy**

Start with one active native transcription and at most one queued batch request.

Return HTTP 429 with `Retry-After` when full.

Keep queue time within the request deadline.

The Go container and native bridge each enforce independent limits.

| Resource                         | Initial proposal |
| -------------------------------- | ---------------- |
| Go API CPU limit                 | 1 CPU            |
| Go API memory limit              | 256 MiB          |
| Temporary filesystem             | 32 MiB           |
| Concurrent native transcriptions | 1                |
| Maximum queued batch requests    | 1                |
| Maximum recording duration       | 30 seconds       |
| Request deadline                 | 45 seconds       |

Track host memory pressure, native model residency and Docker resource usage while Piper runs.

Do not assume Apple hardware acceleration or a specific RAM footprint until measured.

### **8.2. Failure Handling**

| Failure                     | Expected behavior                                                    |
| --------------------------- | -------------------------------------------------------------------- |
| Bridge down or asset absent | Readiness 503; reject requests promptly; no cloud fallback           |
| Malformed audio             | Reject malformed media                                               |
| Silence                     | Return empty transcript                                              |
| Client disconnect           | Cancel decoding and native recognition; release buffers              |
| Request timeout             | Cancel decoding and native recognition; release buffers              |
| Native process crash        | Supervisor restarts; readiness remains false until assets are usable |
| Host sleep                  | Recover service and verify readiness                                 |
| TTS stream lost             | Keep question result; notify client; offer explicit restart          |
| Queue saturation            | Return HTTP 429 with Retry-After                                     |

### **8.3. Observability**

Structured logs should contain:

- Request ID.
- Engine.
- Locale.
- Audio duration.
- Queue time.
- Decode time.
- Inference time.
- Request status.
- Error code.

Metrics should include latency histograms, active sessions, queue depth, error counts, readiness and memory pressure.

No content-bearing logs.

Use a synthetic local WAV for a manual smoke test. Avoid constant inference in health probes.

### **8.4. Acceptance Criteria**

The following targets are proposed and have not been measured.

| Test                 | Initial target or method                                                                                                          |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| Accuracy             | Consent-based Spanish and English corpus; report Word Error Rate (WER) and technical-term errors. Agree thresholds after baseline |
| Latency              | For 5–10 second questions, target p95 ≤ 2 seconds from capture stop to transcript on LAN; report cold and warm separately         |
| Offline operation    | Disconnect Internet after provisioning; both languages transcribe without external traffic                                        |
| TTS coexistence      | Run TTS and STT together; compare latency, audio gaps and host memory pressure to TTS baseline                                    |
| Resilience           | Repeated cancellation, malformed inputs, 30-minute soak, reboot, bridge crash and firewall denial; no leaked sessions             |
| Client compatibility | Real Raspberry Pi Chromium capture, permissions, pause/answer/resume and network loss                                             |

### **8.5. Benchmark Considerations**

The benchmark must distinguish cold and warm recognition performance and account for simultaneous TTS execution.

Record both end-to-end latency and server processing latency. Evaluate Spanish and English independently, including technical vocabulary.

Acceptance thresholds for transcription accuracy must be agreed after establishing the baseline.

## **9. Rollout and Review Decisions**

### **9.1. Implementation Roadmap**

| Phase                   | Deliverable                                               | Exit gate                                                                                                         |
| ----------------------- | --------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| 0 — Native feasibility  | Swift CLI                                                 | Enumerate locales, provision assets, offline test, benchmark and verify launchd. Stop if native requirements fail |
| 1 — Hybrid MVP          | Go REST API, Swift bridge, decoder, Compose and installer | Contract tests and restricted network verified                                                                    |
| 2 — Browser integration | Capture and transcript UI                                 | Pause/resume original stream; test DOIO and microphone permissions                                                |
| 3 — Conversation        | Provider-neutral LLM gateway and existing TTS integration | Retain context in session memory                                                                                  |
| 4 — Streaming           | WebSocket PCM, partial results, cancellation and VAD      | Implement only if batch latency or UX warrants it                                                                 |

### **9.2. Questions for Team Discussion**

#### **D01 — Operating System and Locales**

Confirm macOS version.

Test Spanish and English variants, including `es-CL`.

#### **D02 — Bridge Exposure**

Validate Docker-to-host connectivity and firewall behavior.

Select secure binding.

#### **D03 — Security**

Proposed default: token-based access.

Decide TLS and certificate provisioning before regular use.

#### **D04 — Engine Fallback**

Proposed default: explicitly configured Whisper adapter if Apple Speech fails.

Never use automatic cloud fallback.

#### **D05 — Activation Mechanism**

Proposed default: toggle-to-talk first.

Validate DOIO push-to-talk.

Hands-free operation is deferred.

#### **D06 — Resource Budget**

Measure native RAM and CPU consumption while TTS is running.

Revise concurrency and resource limits based on results.

#### **D07 — LLM Provider**

The local/cloud decision remains open.

The STT MVP must have no dependency on an LLM.

### **9.3. Decision Register**

| ID  | Decision                              | Proposed default                            | Status |
| --- | ------------------------------------- | ------------------------------------------- | ------ |
| D01 | macOS version and locale availability | Apple SpeechAnalyzer, subject to validation | Open   |
| D02 | Bridge network exposure               | Restricted host binding                     | Open   |
| D03 | Authentication and transport security | Tokens; evaluate TLS                        | Open   |
| D04 | Engine fallback                       | Explicit Whisper adapter                    | Open   |
| D05 | Voice activation                      | Toggle-to-talk                              | Open   |
| D06 | Resource budget                       | Measure before consolidation                | Open   |
| D07 | LLM provider                          | Provider-agnostic                           | Open   |

## **10. References**

### **Internal References**

- Read-This v1 — Design Document, December 25, 2026, sections 3–10.
- Listen-This — Architecture discussion, December 26, 2026.

### **External Implementation References**

The following references are provided for implementation verification.

| Technology                | Reference                                                                                                        |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| Apple Speech Framework    | [Apple Developer — Speech](https://developer.apple.com/documentation/speech?utm_source=chatgpt.com)              |
| Apple Audio Framework     | [Apple Developer — AVFAudio](https://developer.apple.com/documentation/avfaudio?utm_source=chatgpt.com)          |
| Docker Desktop Networking | [Docker Documentation — Networking](https://docs.docker.com/desktop/features/networking/?utm_source=chatgpt.com) |
| Vapor                     | [vapor.codes](https://vapor.codes/?utm_source=chatgpt.com)                                                       |
| Whisper.cpp               | [github.com/ggml-org/whisper.cpp](https://github.com/ggml-org/whisper.cpp?utm_source=chatgpt.com)                |

## **11. Document Status and Limitations**

This RFC is a design proposal, not a tested implementation.

API names, ports, resource limits, latency targets, packaging and security controls are proposed defaults.

The following remain unverified on `monet`:

- Apple API availability.
- Locale and recognition model assets.
- Native permissions.
- Unattended execution.
- Docker-to-host bridge reachability.
- Actual transcription performance.
- Resource consumption during simultaneous TTS and STT operation.

No repository or host changes have been made.

This Markdown edition preserves the original document's technical content, with minor formatting and organizational adjustments. Architectural and interaction diagrams are represented using Mermaid.

*Listen-This — RFC 001 — Draft 0.1 — For team discussion.*
