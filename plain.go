package survey

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2/core"
	"github.com/mattn/go-isatty"
	"golang.org/x/term"
)

// ErrPasswordVisible is returned by Password in terminals where the typed text cannot be hidden,
// such as Git Bash on Windows without winpty.
var ErrPasswordVisible = errors.New("this terminal cannot hide a password; on Windows, start the program with winpty or use another terminal")

// plain reports whether questions have to be asked line by line, without moving the cursor and
// without reading single keys. That is the case when the input or output is a pipe or a file, in
// Git Bash and other mintty windows (where programs see a pipe), and with TERM=dumb.
func (r *Renderer) plain() bool {
	if r.stdio.In == nil || r.stdio.Out == nil {
		return false
	}
	return os.Getenv("TERM") == "dumb" ||
		!term.IsTerminal(int(r.stdio.In.Fd())) ||
		!term.IsTerminal(int(r.stdio.Out.Fd()))
}

// printPlain prints a template without colors
func (r *Renderer) printPlain(tmpl string, data interface{}) error {
	_, layoutOut, err := core.RunTemplate(tmpl, data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(r.stdio.Out, layoutOut)
	return err
}

// readPlainLine reads one line. If nobody sees what is typed, the line is also printed.
func (r *Renderer) readPlainLine() (string, error) {
	line, err := readLine(r.stdio.In)
	if err != nil {
		return "", err
	}
	if fd := r.stdio.In.Fd(); !term.IsTerminal(int(fd)) && !isatty.IsCygwinTerminal(fd) {
		if _, err := fmt.Fprintln(r.stdio.Out, line); err != nil {
			return "", err
		}
	}
	return line, nil
}

// readLine reads byte by byte, so that the lines after this one are left for the next question
func readLine(in io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := in.Read(b)
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
			continue
		}
		if err == io.EOF && len(line) > 0 {
			break
		}
		if err != nil {
			return "", err
		}
	}
	// Windows ends lines with \r\n, and PowerShell can put a byte order mark before the first one
	return strings.TrimPrefix(strings.TrimSuffix(string(line), "\r"), "\ufeff"), nil
}

func (i *Input) promptPlain(config *PromptConfig) (interface{}, error) {
	shown := *i
	shown.Suggest = nil // needs the tab key
	shown.EditDefault = false
	for {
		err := i.printPlain(InputQuestionTemplate, InputTemplateData{Input: shown, Config: config, ShowHelp: i.showingHelp})
		if err != nil {
			return "", err
		}
		line, err := i.readPlainLine()
		if err != nil {
			return "", err
		}
		if line == config.HelpInput && i.Help != "" {
			i.showingHelp = true
			continue
		}
		if line == "" {
			line = i.Default
		}
		return line, nil
	}
}

func (c *Confirm) promptPlain(config *PromptConfig) (interface{}, error) {
	showHelp := false
	for {
		err := c.printPlain(ConfirmQuestionTemplate, ConfirmTemplateData{Confirm: *c, Config: config, ShowHelp: showHelp})
		if err != nil {
			return "", err
		}
		line, err := c.readPlainLine()
		if err != nil {
			return "", err
		}
		switch line = strings.TrimSpace(line); {
		case yesRx.MatchString(line):
			return true, nil
		case noRx.MatchString(line):
			return false, nil
		case line == "":
			return c.Default, nil
		case line == config.HelpInput && c.Help != "":
			showHelp = true
		default:
			if err := c.Error(config, fmt.Errorf("%q is not a valid answer, please try again.", line)); err != nil {
				return "", err
			}
		}
	}
}

func (p *Password) promptPlain(config *PromptConfig) (interface{}, error) {
	fd := p.stdio.In.Fd()
	if isatty.IsCygwinTerminal(fd) {
		return "", ErrPasswordVisible
	}
	showHelp := false
	for {
		err := p.printPlain(PasswordQuestionTemplate, PasswordTemplateData{Password: *p, Config: config, ShowHelp: showHelp})
		if err != nil {
			return "", err
		}
		var line string
		if term.IsTerminal(int(fd)) {
			var typed []byte
			typed, err = term.ReadPassword(int(fd))
			line = string(typed)
		} else {
			line, err = readLine(p.stdio.In)
		}
		if err != nil {
			return "", err
		}
		if _, err := fmt.Fprintln(p.stdio.Out); err != nil {
			return "", err
		}
		if line == config.HelpInput && p.Help != "" {
			showHelp = true
			continue
		}
		return line, nil
	}
}

func (i *Multiline) promptPlain(config *PromptConfig) (interface{}, error) {
	err := i.printPlain(MultilineQuestionTemplate, MultilineTemplateData{Multiline: *i, Config: config})
	if err != nil {
		return "", err
	}
	if _, err := fmt.Fprintln(i.stdio.Out); err != nil {
		return "", err
	}
	var lines []string
	for {
		line, err := i.readPlainLine()
		if err == io.EOF && len(lines) > 0 {
			break
		}
		if err != nil {
			return "", err
		}
		if line == "" && len(lines) > 0 && lines[len(lines)-1] == "" {
			break
		}
		lines = append(lines, line)
	}
	val := strings.TrimSpace(strings.Join(lines, "\n"))
	if val == "" {
		val = i.Default
	}
	return val, nil
}

// waitPlain waits for the enter key that starts the editor
func (e *Editor) waitPlain(config *PromptConfig) error {
	showHelp := false
	for {
		err := e.printPlain(EditorQuestionTemplate, EditorTemplateData{Editor: *e, Config: config, ShowHelp: showHelp})
		if err != nil {
			return err
		}
		line, err := e.readPlainLine()
		if err != nil {
			return err
		}
		if line != config.HelpInput || e.Help == "" {
			return nil
		}
		showHelp = true
	}
}

func (s *Select) promptPlain(config *PromptConfig) (interface{}, error) {
	list := optionList{&s.Renderer, config, s.Message, s.Help, s.Options, s.Description}
	ask := fmt.Sprintf("Number or text of your choice (%d): ", s.selectedIndex+1)
	for {
		line, err := list.ask(ask)
		if err != nil {
			return "", err
		}
		index, ok := s.selectedIndex, true
		if line != "" {
			index, ok = matchOption(s.Options, line)
		}
		if ok {
			return core.OptionAnswer{Index: index, Value: s.Options[index]}, nil
		}
		if err := s.Error(config, fmt.Errorf("%q is not one of the options", line)); err != nil {
			return "", err
		}
	}
}

func (m *MultiSelect) promptPlain(config *PromptConfig) (interface{}, error) {
	list := optionList{&m.Renderer, config, m.Message, m.Help, m.Options, m.Description}
	var defaults []string
	for i := range m.Options {
		if m.checked[i] {
			defaults = append(defaults, strconv.Itoa(i+1))
		}
	}
	if len(defaults) == 0 {
		defaults = []string{"0"}
	}
	ask := fmt.Sprintf("Your choices, separated by commas, 0 for none (%s): ", strings.Join(defaults, ","))
	for {
		line, err := list.ask(ask)
		if err != nil {
			return "", err
		}
		checked, wrong := m.checked, ""
		if line != "" {
			checked, wrong = matchOptions(m.Options, line)
		}
		if wrong != "" {
			if err := m.Error(config, fmt.Errorf("%q is not one of the options", wrong)); err != nil {
				return "", err
			}
			continue
		}
		answers := []core.OptionAnswer{}
		for i, option := range m.Options {
			if checked[i] {
				answers = append(answers, core.OptionAnswer{Index: i, Value: option})
			}
		}
		return answers, nil
	}
}

// optionList prints numbered options
type optionList struct {
	r           *Renderer
	config      *PromptConfig
	message     string
	help        string
	options     []string
	description func(value string, index int) string
}

func (l optionList) ask(question string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", l.config.Icons.Question.Text, l.message)
	for i, option := range l.options {
		fmt.Fprintf(&b, "  %d) %s", i+1, option)
		if l.description != nil {
			if d := l.description(option, i); d != "" {
				fmt.Fprintf(&b, " - %s", d)
			}
		}
		b.WriteString("\n")
	}
	if l.help != "" {
		fmt.Fprintf(&b, "[%s for help] ", l.config.HelpInput)
	}
	b.WriteString(question)
	if _, err := fmt.Fprint(l.r.stdio.Out, b.String()); err != nil {
		return "", err
	}
	for {
		line, err := l.r.readPlainLine()
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line != l.config.HelpInput || l.help == "" {
			return line, nil
		}
		if _, err := fmt.Fprintf(l.r.stdio.Out, "%s %s\n%s", l.config.Icons.Help.Text, l.help, question); err != nil {
			return "", err
		}
	}
}

// matchOption finds an option by its exact text, its number (from 1) or its text in another case,
// in this order
func matchOption(options []string, text string) (int, bool) {
	for i, option := range options {
		if option == text {
			return i, true
		}
	}
	if n, err := strconv.Atoi(text); err == nil && n >= 1 && n <= len(options) {
		return n - 1, true
	}
	found := -1
	for i, option := range options {
		if strings.EqualFold(option, text) {
			if found >= 0 {
				return 0, false
			}
			found = i
		}
	}
	return found, found >= 0
}

// matchOptions finds several options. If one does not exist, its text is returned.
func matchOptions(options []string, line string) (map[int]bool, string) {
	checked := map[int]bool{}
	// one option, whose text can contain commas
	if i, ok := matchOption(options, line); ok {
		checked[i] = true
		return checked, ""
	}
	if line == "0" {
		return checked, ""
	}
	for _, part := range strings.Split(line, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i, ok := matchOption(options, part); ok {
			checked[i] = true
			continue
		}
		// "1 3" instead of "1,3"
		for _, word := range strings.Fields(part) {
			n, err := strconv.Atoi(word)
			if err != nil || n < 1 || n > len(options) {
				return nil, part
			}
			checked[n-1] = true
		}
	}
	return checked, ""
}
