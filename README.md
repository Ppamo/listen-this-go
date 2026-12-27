# LISTEN THIS - GO

Speech-to-text for the local network, in Spanish and English. It turns recordings of up to 30 seconds into text with Apple Speech, so it runs on a Mac, without Docker:

- A Go server, at the top of the repository.
- `recognizer/`: a Swift program that the server starts and keeps running.

There is no authentication: anyone on the network can use the server. Do not forward its port to the internet. Audio stays in memory, and the text is never logged.

The design is in [docs/listen-this-design-rfc.md](docs/listen-this-design-rfc.md).

## Run

It needs Go, Xcode and the dictation models of macOS for `es-CL` and `en-US`. There is no installer yet: the server runs until the terminal is closed.

```sh
make run
```

Then open `http://monet.ppamo:5003` to try it with a WAV file, or:

```sh
curl --data-binary @testdata/es1.wav -H 'Content-Type: audio/wav' \
  'http://monet.ppamo:5003/v1/transcribe?language=es-CL'
```

The recording must be WAV, 16-bit PCM, 16,000 Hz, one channel. To convert another format on a Mac:

```sh
afconvert -f WAVE -d LEI16@16000 -c 1 question.m4a question.wav
```

## API

| Request | Response |
|---|---|
| `GET /` | Test page |
| `GET /health` | 200 once the default language is ready |
| `POST /v1/prepare?language=es-CL` | 202 at once. Optional: call it when a recording starts, to get its text about 0.1 s sooner |
| `POST /v1/transcribe?language=es-CL` | JSON with `text`, `language`, `audio_ms` and `processing_ms`. The body is the WAV file |

Errors are JSON with `error` and `message`. One recording is transcribed at a time and another one can wait; more get a 429.

## Settings

| Variable | Default |
|---|---|
| `STT_ADDRESS` | `monet.ppamo:5003` |
| `STT_DEFAULT_LANGUAGE` | `es-CL` |
| `STT_VOCABULARY` | None. Directory with expected terms, one per line, in `es.txt` and `en.txt`. `make run` uses `vocabulary/` |
| `STT_RECOGNIZER` | `recognizer`, next to the server |

## Development

```sh
make test                                       # includes Apple Speech
make try FILE=question.m4a LANGUAGE=en-US       # the recognizer alone, any audio format
make bench                                      # wait, memory and cancellation; needs Read-This
```
