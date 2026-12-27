package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"regexp"
	"time"
)

const (
	maxBody       = 1 << 20
	maxRecording  = 30 * time.Second
	totalDeadline = 15 * time.Second
	maxWaiting    = 1
	retryAfter    = "1" // seconds
)

// testPage lets a person try the service from a browser.
//
//go:embed index.html
var testPage []byte

var validLanguage = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// engine recognizes speech. Its errors are *apiError, or that of the context.
type engine interface {
	// Ready tells whether the default language can be used.
	Ready() bool
	// Prepare gets ready for a recording that will arrive soon.
	Prepare(ctx context.Context, language string, vocabulary []string) error
	// Transcribe returns after the work has stopped, even if ctx ends.
	Transcribe(ctx context.Context, language string, vocabulary []string, wav []byte) (string, error)
}

// apiError is an error that clients can see.
type apiError struct {
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

var statusOf = map[string]int{
	"missing_language":       http.StatusBadRequest,
	"invalid_language":       http.StatusBadRequest,
	"invalid_audio":          http.StatusBadRequest,
	"incomplete_body":        http.StatusBadRequest,
	"too_large":              http.StatusRequestEntityTooLarge,
	"unsupported_audio":      http.StatusUnsupportedMediaType,
	"unsupported_language":   http.StatusUnprocessableEntity,
	"busy":                   http.StatusTooManyRequests,
	"recognizer_unavailable": http.StatusServiceUnavailable,
	"model_missing":          http.StatusServiceUnavailable,
	"deadline_expired":       http.StatusGatewayTimeout,
}

var (
	errBusy     = &apiError{"busy", "Other recordings are being transcribed"}
	errDeadline = &apiError{"deadline_expired", "The transcription took too long"}
	errTooLarge = &apiError{"too_large", "The recording is over the limit of 30 seconds or 1 MiB"}
	errFailed   = &apiError{"recognition_failed", "The recognition failed"}
)

type transcription struct {
	Text         string `json:"text"`
	Language     string `json:"language"`
	AudioMS      int64  `json:"audio_ms"`
	ProcessingMS int64  `json:"processing_ms"`
}

type server struct {
	engine     engine
	vocabulary vocabularyDir
	deadline   time.Duration
	admitted   chan struct{} // the running transcription and those waiting
	turn       chan struct{} // the running one
	preparing  chan struct{}
}

func newHandler(e engine, vocabulary vocabularyDir) http.Handler {
	return newServer(e, vocabulary).handler()
}

func newServer(e engine, vocabulary vocabularyDir) *server {
	return &server{
		engine:     e,
		vocabulary: vocabulary,
		deadline:   totalDeadline,
		admitted:   make(chan struct{}, 1+maxWaiting),
		turn:       make(chan struct{}, 1),
		preparing:  make(chan struct{}, 1),
	}
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(testPage)
	})
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /v1/prepare", s.prepare)
	mux.HandleFunc("POST /v1/transcribe", s.transcribe)
	return mux
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if !s.engine.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

// prepare answers at once. It is only a hint, so its failures are just logged.
func (s *server) prepare(w http.ResponseWriter, r *http.Request) {
	language, err := languageOf(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)

	select {
	case s.preparing <- struct{}{}:
	default:
		return // one is enough: the person records one thing at a time
	}
	go func() {
		defer func() { <-s.preparing }()
		ctx, cancel := context.WithTimeout(context.Background(), s.deadline)
		defer cancel()
		if err := s.engine.Prepare(ctx, language, s.vocabulary.terms(language)); err != nil {
			log.Printf("prepare %s: %s", language, publicError(err).Code)
		}
	}()
}

func (s *server) transcribe(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), s.deadline)
	defer cancel()

	result, err := s.transcription(ctx, w, r)
	elapsed := time.Since(start)
	switch {
	case r.Context().Err() != nil:
		log.Printf("transcribe %q: cancelled by the client after %d ms", result.Language, elapsed.Milliseconds())
	case err != nil:
		public := publicError(err)
		log.Printf("transcribe %q: %s, %d ms of audio in %d ms",
			result.Language, public.Code, result.AudioMS, elapsed.Milliseconds())
		writeError(w, public)
	default:
		result.ProcessingMS = elapsed.Milliseconds()
		log.Printf("transcribe %q: ok, %d ms of audio in %d ms", result.Language, result.AudioMS, result.ProcessingMS)
		writeJSON(w, http.StatusOK, result)
	}
}

// transcription returns what it knows of the result even when it fails, for the log.
func (s *server) transcription(ctx context.Context, w http.ResponseWriter, r *http.Request) (result transcription, err error) {
	if result.Language, err = languageOf(r); err != nil {
		return result, err
	}
	switch kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind {
	case "audio/wav", "audio/wave", "audio/x-wav":
	default:
		return result, &apiError{"unsupported_audio", "The Content-Type must be audio/wav"}
	}
	wav, err := readBody(w, r)
	if err != nil {
		return result, err
	}
	duration, err := wavDuration(wav)
	if err != nil {
		return result, err
	}
	result.AudioMS = duration.Milliseconds()
	if duration > maxRecording {
		return result, errTooLarge
	}

	select {
	case s.admitted <- struct{}{}:
		defer func() { <-s.admitted }()
	default:
		return result, errBusy
	}
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return result, ctx.Err()
	}
	result.Text, err = s.engine.Transcribe(ctx, result.Language, s.vocabulary.terms(result.Language), wav)
	return result, err
}

func languageOf(r *http.Request) (string, error) {
	language := r.URL.Query().Get("language")
	switch {
	case language == "":
		return "", &apiError{"missing_language", "The language is required, such as ?language=es-CL"}
	case !validLanguage.MatchString(language):
		return "", &apiError{"invalid_language", "The language must be a tag such as es-CL"}
	}
	return language, nil
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return nil, errTooLarge
	case errors.Is(err, os.ErrDeadlineExceeded):
		return nil, errDeadline
	case err != nil:
		return nil, &apiError{"incomplete_body", "The recording did not arrive complete"}
	}
	// The server's read timeout would otherwise cancel the recognition.
	http.NewResponseController(w).SetReadDeadline(time.Time{})
	return body, nil
}

func publicError(err error) *apiError {
	var public *apiError
	switch {
	case errors.As(err, &public):
		return public
	case errors.Is(err, context.DeadlineExceeded):
		return errDeadline
	default:
		return errFailed
	}
}

func writeError(w http.ResponseWriter, err error) {
	public := publicError(err)
	status, found := statusOf[public.Code]
	if !found {
		status = http.StatusInternalServerError
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", retryAfter)
	}
	writeJSON(w, status, public)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
