package main

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
)

type fakeStream struct {
	*io.PipeReader
	pw   *io.PipeWriter
	once sync.Once
	quit chan struct{}
}

func (f *fakeStream) Write(b []byte) (int, error) { return len(b), nil }
func (f *fakeStream) Close() error {
	f.once.Do(func() { close(f.quit); f.pw.CloseWithError(errors.New("closed")) })
	return nil
}

var reDemoLog = regexp.MustCompile(`; n=['"\\]*([A-Za-z0-9_.-]+)['"\\]*; k=['"\\]*(@[0-9a-f]+)`)

// stream – udawany log kontenera: trochę historii, potem linia co sekundę; zatrzymany kontener ma samą historię
func (d *demo) stream(_, cmd string) (io.ReadWriteCloser, error) {
	m := reDemoLog.FindStringSubmatch(cmd)
	if m == nil {
		return nil, errors.New("nieznane polecenie")
	}
	pr, pw := io.Pipe()
	f := &fakeStream{PipeReader: pr, pw: pw, quit: make(chan struct{})}
	line := func(i int, t time.Time) string {
		p := []string{
			fmt.Sprintf("\x1b[32mINFO\x1b[0m  GET /api/status 200 %d ms", 3+i*7%40),
			fmt.Sprintf("\x1b[32mINFO\x1b[0m  job cleanup finished, removed=%d", i%5),
			"\x1b[33mWARN\x1b[0m  slow query: 812 ms",
			fmt.Sprintf("DEBUG cache hit ratio=0.%d <b>&amp;</b>", 80+i%19),
		}[i*i%4]
		if i%37 == 0 {
			p = "\x1b[1;31mERROR\x1b[0m upstream timed out, retrying"
		}
		return t.UTC().Format(time.RFC3339Nano) + " " + p + "\n"
	}
	go func() {
		now := time.Now()
		for i := 0; i < 200; i++ {
			if _, err := io.WriteString(pw, line(i, now.Add(time.Duration(i-200)*4*time.Second))); err != nil {
				return
			}
		}
		if strings.Contains(m[1], "machine") {
			_, _ = io.WriteString(pw, "\n"+m[2]+" st exited 137\n")
			pw.Close()
			return
		}
		for i := 200; ; i++ {
			select {
			case <-f.quit:
				return
			case <-time.After(time.Second):
			}
			if _, err := io.WriteString(pw, line(i, time.Now())); err != nil {
				return
			}
		}
	}()
	return f, nil
}
