package cmd

import (
	"fmt"
	"io"
	"os"
	"time"

	"charm.land/huh/v2/spinner"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

func (t applyTerminal) working(label string, work func() error) error {
	output := t.cmd.OutOrStdout()
	if !t.interactive {
		_, err := fmt.Fprintln(output, label)
		if err != nil {
			return err
		}
		return work()
	}

	const clearLine = "\r\x1b[2K"
	dots := spinner.Dots
	width, _, err := term.GetSize(output.(*os.File).Fd())
	if err == nil && width > 0 {
		label = ansi.Truncate(label, max(0, width-3), "")
	}
	draw := func(frame string) error {
		_, err := fmt.Fprintf(output, "%s%s %s", clearLine, frame, label)
		return err
	}
	err = draw(dots.Frames[0])
	if err != nil {
		return err
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(dots.FPS)
		defer ticker.Stop()
		for i := 1; ; i++ {
			select {
			case <-done:
				return
			case <-ticker.C:
				err := draw(dots.Frames[i%len(dots.Frames)])
				if err != nil {
					return
				}
			}
		}
	}()
	defer func() {
		close(done)
		<-stopped
		_, _ = io.WriteString(output, clearLine)
	}()
	return work()
}
