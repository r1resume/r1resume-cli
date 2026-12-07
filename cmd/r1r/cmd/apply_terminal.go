package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"charm.land/huh/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/r1resume/r1resume-cli/internal/apply"
	"github.com/r1resume/r1resume-cli/internal/terminal"
	"github.com/spf13/cobra"
)

type reviewAction int

const (
	cancelReview reviewAction = iota
	respondToApplication
	submitApplication
)

type reviewDecision struct {
	action   reviewAction
	feedback string
}

type applyTerminal struct {
	cmd         *cobra.Command
	reader      *bufio.Reader
	interactive bool
}

func newApplyTerminal(cmd *cobra.Command) applyTerminal {
	input := cmd.InOrStdin()
	in, inOK := input.(*os.File)
	return applyTerminal{
		cmd:         cmd,
		reader:      bufio.NewReader(input),
		interactive: inOK && terminal.IsOutput(cmd.OutOrStdout()) && term.IsTerminal(in.Fd()),
	}
}

func (t applyTerminal) decision(result *apply.Result) (reviewDecision, error) {
	err := t.cmd.Context().Err()
	if err != nil {
		return reviewDecision{}, err
	}
	if result.Questions != nil {
		question := *result.Questions
		var answer string
		if t.interactive {
			output := t.cmd.OutOrStdout().(*os.File)
			width, _, sizeErr := term.GetSize(output.Fd())
			if sizeErr != nil || width < 1 {
				width = 80
			}
			_, err = fmt.Fprintln(output, renderQuestion(question, width))
			if err != nil {
				return reviewDecision{}, err
			}
			answer, err = t.text("Your answer")
		} else {
			answer, err = t.line("\n" + question + "\nAnswer: ")
		}
		return reviewDecision{action: respondToApplication, feedback: answer}, err
	}

	for _, path := range result.Screenshots {
		_, err := fmt.Fprintln(t.cmd.OutOrStdout(), path)
		if err != nil {
			return reviewDecision{}, err
		}
	}
	if t.interactive {
		return t.reviewForm()
	}
	answer, err := t.line("Submit application? [y/N], or type requested changes:\n> ")
	if err != nil {
		return reviewDecision{}, err
	}
	switch strings.ToLower(answer) {
	case "", "n", "no":
		return reviewDecision{}, nil
	case "y", "yes":
		return reviewDecision{action: submitApplication}, nil
	default:
		return reviewDecision{action: respondToApplication, feedback: answer}, nil
	}
}

func renderQuestion(question string, width int) string {
	renderer, err := glamour.NewTermRenderer(glamour.WithStandardStyle(styles.DarkStyle), glamour.WithWordWrap(width))
	if err != nil {
		return question
	}
	preview, err := renderer.Render(question)
	if err != nil {
		return question
	}
	if os.Getenv("NO_COLOR") != "" {
		preview = ansi.Strip(preview)
	}
	return strings.Trim(preview, "\n")
}

func (t applyTerminal) reviewForm() (reviewDecision, error) {
	var decision reviewDecision
	field := huh.NewSelect[reviewAction]().Title("Submit application?").Options(
		huh.NewOption("Cancel", cancelReview),
		huh.NewOption("Request changes", respondToApplication),
		huh.NewOption("Submit application", submitApplication),
	).Value(&decision.action)
	err := t.form(field)
	if err == nil && decision.action == respondToApplication {
		decision.feedback, err = t.text("Requested changes")
	}
	return decision, err
}

func (t applyTerminal) text(title string) (string, error) {
	var answer string
	field := huh.NewText().Title(title).Lines(4).CharLimit(0).ExternalEditor(false).
		Value(&answer).Validate(func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("enter an answer")
		}
		return nil
	})
	err := t.form(field)
	return strings.TrimSpace(answer), err
}

func (t applyTerminal) form(field huh.Field) error {
	keys := huh.NewDefaultKeyMap()
	keys.Text.NewLine.SetKeys("shift+enter", "ctrl+j")
	keys.Text.NewLine.SetHelp("shift+enter / ctrl+j", "new line")
	ctx := t.cmd.Context()
	form := huh.NewForm(huh.NewGroup(field)).
		WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return huh.ThemeCatppuccin(true) })).
		WithKeyMap(keys)
	if os.Getenv("NO_COLOR") != "" {
		form.WithProgramOptions(tea.WithColorProfile(colorprofile.ASCII))
	}
	err := form.WithInput(t.cmd.InOrStdin()).WithOutput(t.cmd.OutOrStdout()).
		RunWithContext(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, huh.ErrUserAborted) {
		return context.Canceled
	}
	return err
}

func (t applyTerminal) line(prompt string) (string, error) {
	_, err := io.WriteString(t.cmd.OutOrStdout(), prompt)
	if err != nil {
		return "", err
	}
	type lineResult struct {
		text string
		err  error
	}
	answer := make(chan lineResult, 1)
	go func() {
		line, err := t.reader.ReadString('\n')
		answer <- lineResult{strings.TrimSpace(line), err}
	}()
	ctx := t.cmd.Context()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case line := <-answer:
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if line.err != nil {
			return "", line.err
		}
		_, err = fmt.Fprintln(t.cmd.OutOrStdout())
		return line.text, err
	}
}
