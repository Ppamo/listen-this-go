// Command listen-this-go turns short recordings into text over HTTP.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if err := serve(); err != nil {
		log.Fatal(err)
	}
}

func serve() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	address := setting("STT_ADDRESS", "monet.ppamo:5003")
	language := setting("STT_DEFAULT_LANGUAGE", "es-CL")
	recognizerPath := setting("STT_RECOGNIZER", filepath.Join(filepath.Dir(executable), "recognizer"))
	vocabulary := vocabularyDir(os.Getenv("STT_VOCABULARY"))
	if !validLanguage.MatchString(language) {
		return errors.New("STT_DEFAULT_LANGUAGE must be a language, such as es-CL")
	}

	// Before starting the recognizer, so that a wrong address fails at once.
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	engine, err := startRecognizer(recognizerPath, language)
	if err != nil {
		listener.Close()
		return err
	}
	defer engine.close()

	server := &http.Server{
		Handler:           newHandler(engine, vocabulary),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       totalDeadline,
		IdleTimeout:       2 * time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(timeout)
	}()

	log.Printf("listening on %s", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped // lets the requests in progress finish
	return nil
}

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
