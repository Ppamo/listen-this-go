// Listen-This recognizer: speech recognition with Apple Speech, driven through
// standard input and output.
//
// Each request is a line of JSON, followed by the WAV if there is one:
//
//   {"id":1,"op":"prepare","language":"es-CL","vocabulary":["Docker"]}
//   {"id":2,"op":"transcribe","language":"es-CL","bytes":160044,"vocabulary":["Docker"]}
//   {"id":3,"op":"cancel","target":2}
//
// Each response is a line of JSON with the id of its request. The program ends
// when its input closes. It never downloads models and never writes files.

import AVFoundation
import Foundation
import Speech

struct Request: Decodable, Sendable {
    let id: Int
    let op: String
    var language: String?
    var bytes: Int?
    var vocabulary: [String]?
    var target: Int?
}

struct Response: Encodable, Sendable {
    var id: Int?
    var event: String?
    var text: String?
    var audio_ms: Int?
    var processing_ms: Int?
    var prepared: Bool?
    var error: String?
    var message: String?
}

struct Failure: Error {
    let code: String
    let message: String
}

func log(_ message: String) {
    FileHandle.standardError.write(Data("recognizer: \(message)\n".utf8))
}

func milliseconds(since start: ContinuousClock.Instant) -> Int {
    Int((ContinuousClock.now - start) / .milliseconds(1))
}

// MARK: - Input and output

let outputLock = NSLock()

func send(_ response: Response) {
    guard var line = try? JSONEncoder().encode(response) else { return }
    line.append(0x0A)
    outputLock.withLock { FileHandle.standardOutput.write(line) }
}

/// Blocking reader. It has its own thread, because Swift runs tasks on the others.
struct Input {
    private var buffer = Data()

    private mutating func fill() -> Bool {
        // The reading thread never drains its own pool, which would keep every recording.
        autoreleasepool {
            let chunk = FileHandle.standardInput.availableData
            buffer.append(chunk)
            return !chunk.isEmpty
        }
    }

    mutating func line() -> Data? {
        while true {
            if let end = buffer.firstIndex(of: 0x0A) {
                let line = Data(buffer[buffer.startIndex..<end])
                buffer = Data(buffer[(end + 1)...])
                return line
            }
            if !fill() { return nil }
        }
    }

    mutating func read(_ count: Int) -> Data? {
        while buffer.count < count { if !fill() { return nil } }
        let data = Data(buffer.prefix(count))
        buffer = Data(buffer.dropFirst(count))
        return data
    }
}

// MARK: - Audio

let sampleRate = 16_000
let audioFormat = AVAudioFormat(
    commonFormat: .pcmFormatInt16, sampleRate: Double(sampleRate), channels: 1, interleaved: true)!

/// The samples of a WAV, which must be 16-bit PCM, 16,000 Hz, one channel.
func samples(fromWAV wav: Data) throws -> Data {
    let bytes = [UInt8](wav)
    func number(_ at: Int, _ size: Int) -> Int {
        (0..<size).reduce(0) { $0 | Int(bytes[at + $1]) << (8 * $1) }
    }
    func tag(_ at: Int) -> String { String(decoding: bytes[at..<at + 4], as: UTF8.self) }
    guard bytes.count >= 12, tag(0) == "RIFF", tag(8) == "WAVE" else {
        throw Failure(code: "invalid_audio", message: "Not a WAV file")
    }
    var at = 12
    var formatIsValid = false
    while at + 8 <= bytes.count {
        let name = tag(at), size = number(at + 4, 4), body = at + 8
        if name == "fmt ", size >= 16, body + 16 <= bytes.count {
            // Some programs, such as afconvert, put the real format in an extension.
            let extended = number(body, 2) == 0xFFFE && size >= 40 && body + 40 <= bytes.count
            formatIsValid = number(extended ? body + 24 : body, 2) == 1 && number(body + 2, 2) == 1
                && number(body + 4, 4) == sampleRate && number(body + 14, 2) == 16
        } else if name == "data" {
            guard formatIsValid else { break }
            let end = min(body + size, bytes.count)
            return Data(bytes[body..<(end - (end - body) % 2)])
        }
        at = body + size + size % 2
    }
    throw Failure(code: "unsupported_audio", message: "Expected 16-bit PCM, 16000 Hz, one channel")
}

func audioBuffer(_ samples: Data) -> AVAudioPCMBuffer {
    let frames = AVAudioFrameCount(samples.count / 2)
    let buffer = AVAudioPCMBuffer(pcmFormat: audioFormat, frameCapacity: max(frames, 1))!
    buffer.frameLength = frames
    samples.withUnsafeBytes { source in
        if let base = source.baseAddress { memcpy(buffer.int16ChannelData![0], base, samples.count) }
    }
    return buffer
}

// MARK: - Recognition

/// One recognition. Apple's analyzers cannot be reused after they finish.
struct Session: Sendable {
    let transcriber: DictationTranscriber
    let analyzer: SpeechAnalyzer

    let vocabulary: [String]

    init(language: String, vocabulary: [String]) async throws {
        self.vocabulary = vocabulary
        let locale = Locale(identifier: language)
        let supported = await DictationTranscriber.supportedLocales
        guard supported.contains(where: { $0.identifier(.bcp47) == locale.identifier(.bcp47) }) else {
            throw Failure(code: "unsupported_language", message: "Language \(language) is not available")
        }
        transcriber = DictationTranscriber(locale: locale, preset: .longDictation)
        // No formats means that the model is not on this Mac.
        guard !(await transcriber.availableCompatibleAudioFormats).isEmpty else {
            throw Failure(code: "model_missing", message: "The model for \(language) is not installed")
        }
        analyzer = SpeechAnalyzer(
            modules: [transcriber],
            options: .init(priority: .userInitiated, modelRetention: .processLifetime))
        if !vocabulary.isEmpty { try await setVocabulary(vocabulary) }
        try await analyzer.prepareToAnalyze(in: audioFormat)
    }

    private func setVocabulary(_ terms: [String]) async throws {
        let context = AnalysisContext()
        context.contextualStrings[.general] = terms
        try await analyzer.setContext(context)
    }

    func recognize(_ samples: Data, vocabulary: [String]) async throws -> String {
        if vocabulary != self.vocabulary { try await setVocabulary(vocabulary) }
        let results = Task { [transcriber] in
            var text = ""
            for try await result in transcriber.results where result.isFinal {
                text += String(result.text.characters)
            }
            return text
        }
        let (stream, continuation) = AsyncStream<AnalyzerInput>.makeStream()
        continuation.yield(AnalyzerInput(buffer: audioBuffer(samples)))
        continuation.finish()
        do {
            try await analyzer.start(inputSequence: stream)
            try await analyzer.finalizeAndFinishThroughEndOfInput()
        } catch {
            results.cancel()
            throw error
        }
        return try await results.value.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

actor Engine {
    private struct Prepared {
        let language: String
        let vocabulary: [String]
        let session: Task<Session, Error>
        let token: Int
    }

    private let releaseAfter: Duration
    private var prepared: Prepared?
    private var tokens = 0
    private var running: Int?
    private var runningSession: Session?
    private var cancelled = false

    init(releaseAfter: Duration) { self.releaseAfter = releaseAfter }

    /// Gets ready for a recording. Ignored while a recognition is running.
    func prepare(_ language: String, vocabulary: [String]) async throws {
        guard running == nil else { return }
        if prepared?.language != language || prepared?.vocabulary != vocabulary {
            release()
            prepared = Prepared(
                language: language, vocabulary: vocabulary, session: Task { try await Session(language: language, vocabulary: vocabulary) }, token: 0)
        }
        tokens += 1
        let token = tokens
        let current = Prepared(
            language: language, vocabulary: vocabulary, session: prepared!.session, token: token)
        prepared = current
        Task { [releaseAfter] in
            try? await Task.sleep(for: releaseAfter)
            self.expire(token)
        }
        do {
            _ = try await current.session.value
        } catch {
            if prepared?.token == token { prepared = nil }
            throw error
        }
    }

    private func expire(_ token: Int) {
        if prepared?.token == token { release() }
    }

    private func release() {
        guard let old = prepared else { return }
        prepared = nil
        Task { if let session = try? await old.session.value { await session.analyzer.cancelAndFinishNow() } }
    }

    func transcribe(id: Int, language: String, wav: Data, vocabulary: [String]) async throws -> Response {
        let start = ContinuousClock.now
        guard running == nil else { throw Failure(code: "busy", message: "Another recognition is running") }
        let audio = try samples(fromWAV: wav)
        running = id
        cancelled = false
        defer { running = nil; runningSession = nil }

        var ready: Task<Session, Error>?
        if prepared?.language == language {
            ready = prepared?.session
            prepared = nil
        } else {
            release()
        }
        var response = Response(id: id, text: "", audio_ms: audio.count / 2 * 1000 / sampleRate)
        response.prepared = ready != nil
        do {
            let session: Session
            if let ready { session = try await ready.value } else { session = try await Session(language: language, vocabulary: vocabulary) }
            runningSession = session
            if cancelled { await session.analyzer.cancelAndFinishNow() }
            if !cancelled && !audio.isEmpty {
                response.text = try await session.recognize(audio, vocabulary: vocabulary)
            }
        } catch {
            if !cancelled { throw error }
        }
        if cancelled { throw Failure(code: "cancelled", message: "Recognition cancelled") }
        response.processing_ms = milliseconds(since: start)
        return response
    }

    func cancel(_ target: Int) async {
        guard running == target else { return }
        cancelled = true
        await runningSession?.analyzer.cancelAndFinishNow()
    }
}

// MARK: - Main

func reply(to id: Int, _ work: @escaping @Sendable () async throws -> Response) {
    Task {
        do {
            send(try await work())
        } catch let failure as Failure {
            send(Response(id: id, error: failure.code, message: failure.message))
        } catch {
            log("request \(id): \(error)")
            send(Response(id: id, error: "recognition_failed", message: "Recognition failed"))
        }
    }
}

func readRequests(engine: Engine, defaultLanguage: String) {
    var input = Input()
    while let line = input.line() {
        guard let request = try? JSONDecoder().decode(Request.self, from: line) else {
            // The length of what follows is unknown, so the link cannot be trusted any more.
            log("invalid request")
            exit(1)
        }
        let id = request.id, language = request.language ?? defaultLanguage
        let vocabulary = request.vocabulary ?? []
        switch request.op {
        case "prepare":
            reply(to: id) {
                let start = ContinuousClock.now
                try await engine.prepare(language, vocabulary: vocabulary)
                return Response(id: id, processing_ms: milliseconds(since: start))
            }
        case "transcribe":
            guard let wav = input.read(request.bytes ?? 0) else { exit(0) }
            reply(to: id) { try await engine.transcribe(id: id, language: language, wav: wav, vocabulary: vocabulary) }
        case "cancel":
            let target = request.target ?? -1
            reply(to: id) {
                await engine.cancel(target)
                return Response(id: id)
            }
        default:
            send(Response(id: id, error: "unknown_operation", message: "Unknown operation \(request.op)"))
        }
    }
    exit(0)
}

let defaultLanguage = CommandLine.arguments.count > 1 ? CommandLine.arguments[1] : "es-CL"
let releaseSeconds = ProcessInfo.processInfo.environment["STT_RELEASE_SECONDS"].flatMap(Int.init) ?? 60
let engine = Engine(releaseAfter: .seconds(releaseSeconds))

Task.detached {
    let start = ContinuousClock.now
    do {
        try await engine.prepare(defaultLanguage, vocabulary: [])
        send(Response(event: "ready", processing_ms: milliseconds(since: start)))
    } catch let failure as Failure {
        send(Response(event: "not_ready", error: failure.code, message: failure.message))
    } catch {
        log("startup: \(error)")
        send(Response(event: "not_ready", error: "recognition_failed", message: "The model did not load"))
    }
}

let reader = Thread { readRequests(engine: engine, defaultLanguage: defaultLanguage) }
reader.start()
dispatchMain()
