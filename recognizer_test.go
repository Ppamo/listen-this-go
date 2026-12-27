package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// The test program also plays the part of the Swift program. The language of a
// request tells it what to do.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_RECOGNIZER") != "" {
		fakeRecognizer()
		return
	}
	os.Exit(m.Run())
}

func fakeRecognizer() {
	fmt.Println(`{"event":"ready"}`)
	input := bufio.NewReader(os.Stdin)
	held := 0
	for {
		line, err := input.ReadBytes('\n')
		if err != nil {
			return
		}
		var m message
		json.Unmarshal(line, &m)
		audio := make([]byte, m.Bytes)
		io.ReadFull(input, audio)
		switch {
		case m.Op == "cancel":
			if held == m.Target {
				fmt.Printf(`{"id":%d,"error":"cancelled"}`+"\n", held)
			}
			fmt.Printf(`{"id":%d}`+"\n", m.ID)
		case m.Language == "crash":
			os.Exit(1)
		case m.Language == "hold": // until it is cancelled
			held = m.ID
		case m.Language == "stuck": // does not even obey a cancellation
			time.Sleep(time.Hour)
		case m.Language == "error":
			fmt.Printf(`{"id":%d,"error":"model_missing","message":"no"}`+"\n", m.ID)
		default:
			fmt.Printf(`{"id":%d,"text":"%s %d %s"}`+"\n", m.ID, m.Op, len(audio), strings.Join(m.Vocabulary, ","))
		}
	}
}

func startFake(t *testing.T) *recognizer {
	t.Helper()
	os.Setenv("FAKE_RECOGNIZER", "1") // not t.Setenv, which parallel tests cannot use
	r, err := startRecognizer(os.Args[0], "es-CL")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.close)
	waitReady(t, r)
	return r
}

func waitReady(t *testing.T, r *recognizer) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !r.Ready(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the recognizer is not ready")
		}
	}
}

func checkWorks(t *testing.T, r *recognizer) {
	t.Helper()
	text, err := r.Transcribe(context.Background(), "es-CL", []string{"a", "b"}, []byte("line\nbreak"))
	if err != nil || text != "transcribe 10 a,b" {
		t.Errorf("got %q, %v", text, err)
	}
}

func TestRecognizer(t *testing.T) {
	r := startFake(t)
	checkWorks(t, r)
	if err := r.Prepare(context.Background(), "es-CL", nil); err != nil {
		t.Error(err)
	}
	var failure *apiError
	if _, err := r.Transcribe(context.Background(), "error", nil, nil); !errors.As(err, &failure) || failure.Code != "model_missing" {
		t.Errorf("got %v", err)
	}
}

func TestRecognizerCancels(t *testing.T) {
	r := startFake(t)
	before := r.get()
	for range 20 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		if _, err := r.Transcribe(ctx, "hold", nil, []byte("x")); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
		cancel()
	}
	checkWorks(t, r)
	if r.get() != before {
		t.Error("it was restarted")
	}
	if n := len(before.waiting); n != 0 {
		t.Errorf("%d requests are still waiting", n)
	}
}

func TestRecognizerRestarts(t *testing.T) {
	for _, language := range []string{"crash", "stuck"} {
		t.Run(language, func(t *testing.T) {
			t.Parallel()
			r := startFake(t)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if _, err := r.Transcribe(ctx, language, nil, make([]byte, maxBody)); err == nil {
				t.Error("no error")
			}
			for r.get() != nil {
				time.Sleep(time.Millisecond)
			}
			if _, err := r.Transcribe(context.Background(), "es-CL", nil, nil); err != errUnavailable {
				t.Errorf("while it is down: %v", err)
			}
			waitReady(t, r)
			checkWorks(t, r)
		})
	}
}

// TestAppleSpeech uses the real program and the models of this Mac.
func TestAppleSpeech(t *testing.T) {
	const path = "build/recognizer"
	if _, err := os.Stat(path); err != nil {
		t.Skip("run make build first")
	}
	r, err := startRecognizer(path, "es-CL")
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	waitReady(t, r)
	for _, test := range []struct{ language, file, want string }{
		{"es-CL", "testdata/es1.wav", "la última idea del texto"},
		{"en-US", "testdata/en1.wav", "a practical example"},
	} {
		wav, err := os.ReadFile(test.file)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Prepare(context.Background(), test.language, nil); err != nil {
			t.Fatal(err)
		}
		if text, err := r.Transcribe(context.Background(), test.language, nil, wav); err != nil || !strings.Contains(text, test.want) {
			t.Errorf("%s: got %q, %v", test.file, text, err)
		}
	}
}
