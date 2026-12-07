package main

import (
	"bytes"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

func configureLogging() {
	color := term.IsTerminal(int(os.Stderr.Fd())) && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == ""
	log.SetFlags(0)
	log.SetOutput(timestampWriter{out: os.Stderr, color: color})
}

type timestampWriter struct {
	out   io.Writer
	color bool
}

const timestampLayout = "2006/01/02 15:04:05.000"

var continuationIndent = strings.Repeat(" ", len(timestampLayout)+1)

func (w timestampWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	stamp := time.Now().Format(timestampLayout)
	if w.color {
		stamp = "\x1b[90m" + stamp + "\x1b[0m"
	}

	var entry bytes.Buffer
	entry.WriteString(stamp)
	entry.WriteByte(' ')
	first := true
	for line := range bytes.Lines(p) {
		if !first && line[0] != '\n' {
			entry.WriteString(continuationIndent)
		}
		entry.Write(line)
		first = false
	}
	_, err := entry.WriteTo(w.out)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}
