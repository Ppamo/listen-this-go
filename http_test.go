package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeEngine answers with what its functions return.
type fakeEngine struct {
	notReady   bool
	prepare    func(ctx context.Context, language string, vocabulary []string) error
	transcribe func(ctx context.Context, language string, vocabulary []string) (string, error)
}

func (e *fakeEngine) Ready() bool { return !e.notReady }

func (e *fakeEngine) Prepare(ctx context.Context, language string, vocabulary []string) error {
	return e.prepare(ctx, language, vocabulary)
}

func (e *fakeEngine) Transcribe(ctx context.Context, language string, vocabulary []string, wav []byte) (string, error) {
	return e.transcribe(ctx, language, vocabulary)
}

func answering(text string, err error) *fakeEngine {
	return &fakeEngine{transcribe: func(context.Context, string, []string) (string, error) { return text, err }}
}

// silentWAV is a valid recording. Its fields can be changed at their offsets.
func silentWAV(duration time.Duration) []byte {
	size := int(duration * bytesPerSecond / time.Second)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+size))
	b.WriteString("WAVEfmt ")
	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(sampleRate), uint32(bytesPerSecond), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, field)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(size))
	b.Write(make([]byte, size))
	return b.Bytes()
}

func post(handler http.Handler, url, contentType string, body []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest("POST", url, bytes.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

const transcribeURL = "/v1/transcribe?language=es-CL"

func TestTranscribe(t *testing.T) {
	directory := t.TempDir()
	os.WriteFile(filepath.Join(directory, "es.txt"), []byte("Docker\n\n máquina virtual \r\n"), 0o600)
	var language string
	var vocabulary []string
	engine := &fakeEngine{transcribe: func(_ context.Context, l string, v []string) (string, error) {
		language, vocabulary = l, v
		return "hola", nil
	}}
	response := post(newHandler(engine, vocabularyDir(directory)), transcribeURL, "audio/wav", silentWAV(1500*time.Millisecond))

	var result transcription
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != 200 {
		t.Fatalf("status %d, %v", response.Code, err)
	}
	if result.Text != "hola" || result.Language != "es-CL" || result.AudioMS != 1500 {
		t.Errorf("got %+v", result)
	}
	if language != "es-CL" || !slices.Equal(vocabulary, []string{"Docker", "máquina virtual"}) {
		t.Errorf("the engine got %q, %q", language, vocabulary)
	}
}

func TestTranscribeErrors(t *testing.T) {
	good := silentWAV(time.Second)
	changed := func(offset int, value byte) []byte {
		wav := slices.Clone(good)
		wav[offset] = value
		return wav
	}
	for name, test := range map[string]struct {
		url, contentType string
		body             []byte
		engineErr        error
		status           int
		code             string
	}{
		"no language":       {"/v1/transcribe", "audio/wav", good, nil, 400, "missing_language"},
		"path as language":  {"/v1/transcribe?language=../../etc", "audio/wav", good, nil, 400, "invalid_language"},
		"not audio":         {transcribeURL, "text/plain", good, nil, 415, "unsupported_audio"},
		"empty":             {transcribeURL, "audio/wav", nil, nil, 400, "invalid_audio"},
		"not a WAV":         {transcribeURL, "audio/wav", []byte("something else"), nil, 400, "invalid_audio"},
		"no data":           {transcribeURL, "audio/wav", good[:36], nil, 400, "invalid_audio"},
		"stereo":            {transcribeURL, "audio/wav", changed(22, 2), nil, 415, "unsupported_audio"},
		"8 bits":            {transcribeURL, "audio/wav", changed(34, 8), nil, 415, "unsupported_audio"},
		"other rate":        {transcribeURL, "audio/wav", changed(24, 0), nil, 415, "unsupported_audio"},
		"too long":          {transcribeURL, "audio/wav", silentWAV(maxRecording + time.Second), nil, 413, "too_large"},
		"too big":           {transcribeURL, "audio/wav", make([]byte, maxBody+1), nil, 413, "too_large"},
		"unknown language":  {transcribeURL, "audio/wav", good, &apiError{"unsupported_language", ""}, 422, "unsupported_language"},
		"no model":          {transcribeURL, "audio/wav", good, &apiError{"model_missing", ""}, 503, "model_missing"},
		"no recognizer":     {transcribeURL, "audio/wav", good, errUnavailable, 503, "recognizer_unavailable"},
		"recognition error": {transcribeURL, "audio/wav", good, &apiError{"recognition_failed", ""}, 500, "recognition_failed"},
		"unexpected error":  {transcribeURL, "audio/wav", good, errors.New("private detail"), 500, "recognition_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			response := post(newHandler(answering("", test.engineErr), ""), test.url, test.contentType, test.body)
			var got apiError
			json.Unmarshal(response.Body.Bytes(), &got)
			if response.Code != test.status || got.Code != test.code {
				t.Errorf("got %d %s, want %d %s", response.Code, response.Body, test.status, test.code)
			}
			if strings.Contains(response.Body.String(), "private") {
				t.Error("the response shows an internal error")
			}
		})
	}
}

func TestLongestRecordingFits(t *testing.T) {
	if response := post(newHandler(answering("ok", nil), ""), transcribeURL, "audio/wav", silentWAV(maxRecording)); response.Code != 200 {
		t.Errorf("got %d %s", response.Code, response.Body)
	}
}

func TestQueue(t *testing.T) {
	running, release := make(chan struct{}, 2), make(chan struct{})
	s := newServer(&fakeEngine{transcribe: func(context.Context, string, []string) (string, error) {
		running <- struct{}{}
		<-release
		return "", nil
	}}, "")
	statuses := make(chan int, 2)
	send := func() { statuses <- post(s.handler(), transcribeURL, "audio/wav", silentWAV(time.Second)).Code }

	go send()
	<-running
	go send()
	for len(s.admitted) < 2 {
		time.Sleep(time.Millisecond)
	}
	third := post(s.handler(), transcribeURL, "audio/wav", silentWAV(time.Second))
	if third.Code != 429 || third.Header().Get("Retry-After") == "" {
		t.Errorf("third: %d, Retry-After %q", third.Code, third.Header().Get("Retry-After"))
	}
	if len(running) != 0 {
		t.Error("two transcriptions ran at the same time")
	}
	close(release)
	for range 2 {
		if status := <-statuses; status != 200 {
			t.Errorf("got %d", status)
		}
	}
	if len(s.admitted) != 0 || len(s.turn) != 0 {
		t.Error("the queue was not emptied")
	}
}

func TestDeadline(t *testing.T) {
	s := newServer(&fakeEngine{transcribe: func(ctx context.Context, _ string, _ []string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}, "")
	s.deadline = 20 * time.Millisecond
	if response := post(s.handler(), transcribeURL, "audio/wav", silentWAV(time.Second)); response.Code != 504 {
		t.Errorf("got %d", response.Code)
	}
}

func TestClientDisconnects(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(newHandler(&fakeEngine{transcribe: func(ctx context.Context, _ string, _ []string) (string, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return "", ctx.Err()
	}}, ""))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	request, _ := http.NewRequestWithContext(ctx, "POST", server.URL+transcribeURL, bytes.NewReader(silentWAV(time.Second)))
	request.Header.Set("Content-Type", "audio/wav")
	go http.DefaultClient.Do(request)
	<-started
	cancel()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Error("the recognition was not cancelled")
	}
}

// The server's read timeout must not end a recognition that is still in time.
func TestReadTimeoutOnlyCoversTheBody(t *testing.T) {
	server := httptest.NewUnstartedServer(newHandler(&fakeEngine{transcribe: func(ctx context.Context, _ string, _ []string) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
			return "ok", nil
		}
	}}, ""))
	server.Config.ReadTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	response, err := http.Post(server.URL+transcribeURL, "audio/wav", bytes.NewReader(silentWAV(time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Errorf("got %d", response.StatusCode)
	}
}

func TestPrepare(t *testing.T) {
	calls, release := make(chan string, 2), make(chan struct{})
	handler := newHandler(&fakeEngine{prepare: func(_ context.Context, language string, _ []string) error {
		calls <- language
		<-release
		return errUnavailable // must not reach the client
	}}, "")
	defer close(release)
	for range 2 { // the second one arrives while the first is in progress
		if response := post(handler, "/v1/prepare?language=es-CL", "", nil); response.Code != 202 {
			t.Errorf("got %d", response.Code)
		}
	}
	if got := <-calls; got != "es-CL" {
		t.Errorf("prepared %q", got)
	}
	if response := post(handler, "/v1/prepare", "", nil); response.Code != 400 {
		t.Errorf("without a language: %d", response.Code)
	}
}

func TestHealthAndPage(t *testing.T) {
	get := func(e engine, path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		newHandler(e, "").ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		return response
	}
	if got := get(&fakeEngine{}, "/health").Code; got != 200 {
		t.Errorf("ready: %d", got)
	}
	if got := get(&fakeEngine{notReady: true}, "/health").Code; got != 503 {
		t.Errorf("not ready: %d", got)
	}
	if page := get(&fakeEngine{}, "/"); page.Code != 200 || !strings.Contains(page.Body.String(), "Listen-This") {
		t.Errorf("page: %d", page.Code)
	}
}

func TestLogsHaveNoText(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	post(newHandler(answering("a private question", nil), ""), transcribeURL, "audio/wav", silentWAV(time.Second))
	if !strings.Contains(logs.String(), "es-CL") || strings.Contains(logs.String(), "private") {
		t.Errorf("log: %s", &logs)
	}
}

func TestExtensibleWAV(t *testing.T) {
	plain := silentWAV(time.Second)
	wav := slices.Clone(plain[:12])
	wav = append(wav, "fmt \x28\x00\x00\x00\xfe\xff"...)
	wav = append(wav, plain[22:36]...)
	wav = append(wav, 22, 0, 16, 0, 4, 0, 0, 0, 1, 0) // extension, up to the real format
	wav = append(wav, make([]byte, 14)...)
	wav = append(wav, "junk\x03\x00\x00\x00abc\x00"...) // odd sizes are padded
	wav = append(wav, plain[36:]...)
	if duration, err := wavDuration(wav); err != nil || duration != time.Second {
		t.Errorf("got %s, %v", duration, err)
	}
}
