.PHONY: build run test bench

build: build/recognizer build/listen-this

build/listen-this: $(wildcard *.go) index.html go.mod
	go build -o $@ .

run: build
	STT_VOCABULARY=vocabulary build/listen-this

test: build
	go vet ./...
	go test -race ./...

build/recognizer: recognizer/main.swift
	mkdir -p build
	swiftc -O -swift-version 6 $< -o $@

bench: build
	python3 recognizer/bench.py testdata/es?.wav --runs 10 --vocabulary "Docker,Kubernetes" \
		--tts http://monet.ppamo:5002/speech

# make try FILE=question.m4a [LANGUAGE=en-US]
LANGUAGE ?= es-CL
.PHONY: try
try: build
	@test -n "$(FILE)" || { echo "usage: make try FILE=question.m4a [LANGUAGE=en-US]"; exit 1; }
	@python3 recognizer/try.py "$(FILE)" "$(LANGUAGE)"
