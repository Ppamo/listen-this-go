package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// vocabularyDir has one optional file per language, such as es.txt, with one
// expected term per line. It is empty if there is no vocabulary.
type vocabularyDir string

// terms reads the file every time, so that changes need no restart. The
// language must be valid, because it becomes part of a path.
func (d vocabularyDir) terms(language string) []string {
	if d == "" {
		return nil
	}
	base, _, _ := strings.Cut(language, "-")
	content, err := os.ReadFile(filepath.Join(string(d), strings.ToLower(base)+".txt"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("vocabulary: %v", err)
		}
		return nil
	}
	var terms []string
	for line := range strings.Lines(string(content)) {
		if term := strings.TrimSpace(line); term != "" {
			terms = append(terms, term)
		}
	}
	return terms
}
