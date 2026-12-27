package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

const (
	cancelTimeout = 2 * time.Second // to confirm a cancellation
	closeTimeout  = 2 * time.Second // to end after its input closes
	maxRestart    = 30 * time.Second
)

var errUnavailable = &apiError{"recognizer_unavailable", "The recognizer is not running"}

// recognizer is the engine that runs the Swift program and restarts it when it
// ends. See recognizer/main.swift for the messages.
type recognizer struct {
	path, language string
	closing        chan struct{}
	ended          chan struct{}

	mu      sync.Mutex
	current *process // nil while it is not running
}

type message struct {
	ID         int      `json:"id"`
	Op         string   `json:"op"`
	Language   string   `json:"language,omitempty"`
	Bytes      int      `json:"bytes,omitempty"`
	Vocabulary []string `json:"vocabulary,omitempty"`
	Target     int      `json:"target,omitempty"`
}

type reply struct {
	ID       int    `json:"id"`
	Event    string `json:"event"`
	Text     string `json:"text"`
	Prepared bool   `json:"prepared"`
	Error    string `json:"error"`
	Message  string `json:"message"`
}

func (r reply) err() error {
	if r.Error == "" {
		return nil
	}
	return &apiError{r.Error, r.Message}
}

// startRecognizer fails only if the program cannot be started at all.
func startRecognizer(path, language string) (*recognizer, error) {
	r := &recognizer{path: path, language: language, closing: make(chan struct{}), ended: make(chan struct{})}
	p, err := startProcess(path, language)
	if err != nil {
		return nil, err
	}
	r.current = p
	go r.supervise(p)
	return r, nil
}

func (r *recognizer) supervise(p *process) {
	defer close(r.ended)
	wait := time.Second
	started := time.Now()
	for {
		if p != nil {
			select {
			case <-p.done:
			case <-r.closing:
				p.close()
				return
			}
			r.set(nil)
			if time.Since(started) > time.Minute {
				wait = time.Second
			}
		}
		log.Printf("recognizer: not running, next attempt in %s", wait)
		select {
		case <-time.After(wait):
		case <-r.closing:
			return
		}
		wait = min(2*wait, maxRestart)

		var err error
		started = time.Now()
		if p, err = startProcess(r.path, r.language); err != nil {
			log.Printf("recognizer: %v", err)
			p = nil
			continue
		}
		r.set(p)
	}
}

func (r *recognizer) set(p *process) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.current = p
}

func (r *recognizer) get() *process {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.current
}

func (r *recognizer) close() {
	close(r.closing)
	<-r.ended
}

func (r *recognizer) Ready() bool {
	p := r.get()
	return p != nil && p.isReady()
}

func (r *recognizer) Prepare(ctx context.Context, language string, vocabulary []string) error {
	_, err := r.call(ctx, message{Op: "prepare", Language: language, Vocabulary: vocabulary}, nil)
	return err
}

func (r *recognizer) Transcribe(ctx context.Context, language string, vocabulary []string, wav []byte) (string, error) {
	answer, err := r.call(ctx, message{Op: "transcribe", Language: language, Vocabulary: vocabulary, Bytes: len(wav)}, wav)
	return answer.Text, err
}

func (r *recognizer) call(ctx context.Context, m message, wav []byte) (reply, error) {
	p := r.get()
	if p == nil {
		return reply{}, errUnavailable
	}
	return p.call(ctx, m, wav)
}

// process is one run of the Swift program.
type process struct {
	command *exec.Cmd
	done    chan struct{} // closed when it has ended

	writing sync.Mutex // keeps a message and its audio together
	input   io.WriteCloser

	mu      sync.Mutex
	ready   bool
	lastID  int
	waiting map[int]chan reply
}

func startProcess(path, language string) (*process, error) {
	p := &process{
		command: exec.Command(path, language),
		done:    make(chan struct{}),
		waiting: map[int]chan reply{},
	}
	p.command.Stderr = os.Stderr
	var err error
	if p.input, err = p.command.StdinPipe(); err != nil {
		return nil, err
	}
	output, err := p.command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := p.command.Start(); err != nil {
		return nil, err
	}
	go p.read(output)
	return p, nil
}

func (p *process) read(output io.Reader) {
	lines := bufio.NewReader(output)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			break
		}
		var answer reply
		if err := json.Unmarshal(line, &answer); err != nil {
			log.Print("recognizer: sent something that is not a message")
			break
		}
		p.deliver(answer)
	}
	p.command.Process.Kill() // it may have closed its output without ending
	err := p.command.Wait()
	log.Printf("recognizer: ended (%v)", err)
	close(p.done)
}

func (p *process) deliver(answer reply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch answer.Event {
	case "ready":
		p.ready = true
		log.Print("recognizer: ready")
	case "not_ready":
		log.Printf("recognizer: not ready: %s", answer.Message)
	default:
		if waiting, found := p.waiting[answer.ID]; found {
			delete(p.waiting, answer.ID)
			waiting <- answer // has room for it
		}
	}
}

func (p *process) isReady() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ready
}

// call sends a message and waits for its reply. If ctx ends first, it returns
// only once the work has stopped, so that nothing is left running.
func (p *process) call(ctx context.Context, m message, wav []byte) (reply, error) {
	if err := ctx.Err(); err != nil {
		return reply{}, err
	}
	answers := make(chan reply, 1)
	p.mu.Lock()
	p.lastID++
	m.ID = p.lastID
	p.waiting[m.ID] = answers
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.waiting, m.ID)
	}()

	go p.send(m, wav) // a stuck program would block the write
	select {
	case answer := <-answers:
		return answer, answer.err()
	case <-p.done:
		return reply{}, errUnavailable
	case <-ctx.Done():
	}

	p.mu.Lock()
	p.lastID++
	cancel := message{ID: p.lastID, Op: "cancel", Target: m.ID}
	p.mu.Unlock()
	go p.send(cancel, nil)
	select {
	case <-answers:
	case <-p.done:
	case <-time.After(cancelTimeout):
		log.Print("recognizer: did not cancel in time, restarting it")
		p.command.Process.Kill()
		<-p.done
	}
	return reply{}, ctx.Err()
}

func (p *process) send(m message, wav []byte) {
	line, err := json.Marshal(m)
	if err != nil {
		panic(err) // a message always can be encoded
	}
	p.writing.Lock()
	defer p.writing.Unlock()
	if _, err = p.input.Write(append(line, '\n')); err == nil && len(wav) > 0 {
		_, err = p.input.Write(wav)
	}
	// If the program ended, read finds out and tells whoever is waiting.
	if err != nil && !errors.Is(err, os.ErrClosed) {
		log.Printf("recognizer: %v", err)
	}
}

func (p *process) close() {
	p.input.Close()
	select {
	case <-p.done:
	case <-time.After(closeTimeout):
		p.command.Process.Kill()
		<-p.done
	}
}
