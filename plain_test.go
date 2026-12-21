package survey

import (
	"errors"
	"io"
	"io/ioutil"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/AlecAivazis/survey/v2/terminal"
)

// piped runs questions with the given input in a pipe, and returns what was printed
func piped(t *testing.T, input string, ask func(opt AskOpt) error) (string, error) {
	t.Helper()
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := ioutil.TempFile("", "survey-out")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(out.Name())
	defer out.Close()

	go func() {
		_, _ = io.WriteString(w, input)
		_ = w.Close()
	}()
	askErr := ask(WithStdio(in, out, out))
	printed, err := ioutil.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(printed), "\x1b") {
		t.Errorf("escape sequences in a file: %q", printed)
	}
	return string(printed), askErr
}

func TestPipedQuestions(t *testing.T) {
	answers := struct {
		Name     string
		Age      uint
		Sure     bool
		Color    string
		Index    int
		Days     []string
		Text     string
		Password string
		City     string
	}{}
	input := strings.Join([]string{
		"Ayşe", "300", "maybe", "y", "BLUE", "2", "1, Wed", "one", "", "two", "", "", "secret", "",
	}, "\r\n") + "\r\n"
	printed, err := piped(t, input, func(opt AskOpt) error {
		return Ask([]*Question{
			{Name: "name", Prompt: &Input{Message: "Name?"}},
			{Name: "age", Prompt: &Input{Message: "Age?"}},
			{Name: "sure", Prompt: &Confirm{Message: "Sure?"}},
			{Name: "color", Prompt: &Select{Message: "Color?", Options: []string{"red", "blue"}}},
			{Name: "index", Prompt: &Select{Message: "Index?", Options: []string{"a", "b"}}},
			{Name: "days", Prompt: &MultiSelect{Message: "Days?", Options: []string{"Mon", "Tue", "Wed"}}},
			{Name: "text", Prompt: &Multiline{Message: "Text?"}},
			{Name: "password", Prompt: &Password{Message: "Password?"}},
			{Name: "city", Prompt: &Input{Message: "City?", Default: "Malatya"}},
		}, &answers, opt)
	})
	if err != nil {
		t.Fatalf("%v\n%s", err, printed)
	}
	if answers.Name != "Ayşe" || answers.Age != 300 || !answers.Sure || answers.Color != "blue" || answers.Index != 1 ||
		!reflect.DeepEqual(answers.Days, []string{"Mon", "Wed"}) || answers.Text != "one\n\ntwo" ||
		answers.Password != "secret" || answers.City != "Malatya" {
		t.Errorf("%+v", answers)
	}
	if strings.Contains(printed, "secret") {
		t.Errorf("the password was printed:\n%s", printed)
	}
	for _, want := range []string{"? Name? Ayşe\n", `"maybe" is not a valid answer`, "  2) blue\n"} {
		if !strings.Contains(printed, want) {
			t.Errorf("%q is missing:\n%s", want, printed)
		}
	}
}

func TestPipedHelpValidationAndDefaults(t *testing.T) {
	var name, choice string
	var none []string
	printed, err := piped(t, "?\n\nBob\n9\n\n0\n", func(opt AskOpt) error {
		if err := AskOne(&Input{Message: "Name?", Help: "Your first name"}, &name, opt, WithValidator(Required)); err != nil {
			return err
		}
		if err := AskOne(&Select{Message: "Pick", Options: []string{"a", "b"}, Default: "b"}, &choice, opt); err != nil {
			return err
		}
		return AskOne(&MultiSelect{Message: "Many", Options: []string{"a", "b"}, Default: []string{"a"}}, &none, opt)
	})
	if err != nil {
		t.Fatalf("%v\n%s", err, printed)
	}
	if name != "Bob" || choice != "b" || len(none) != 0 {
		t.Errorf("%q %q %q", name, choice, none)
	}
	for _, want := range []string{"Your first name", "Value is required", `"9" is not one of the options`} {
		if !strings.Contains(printed, want) {
			t.Errorf("%q is missing:\n%s", want, printed)
		}
	}
}

func TestPipedInputEnds(t *testing.T) {
	for name, prompt := range map[string]Prompt{
		"input":       &Input{Message: "?", Default: "x"},
		"confirm":     &Confirm{Message: "?"},
		"password":    &Password{Message: "?"},
		"select":      &Select{Message: "?", Options: []string{"a"}},
		"multiselect": &MultiSelect{Message: "?", Options: []string{"a"}},
		"multiline":   &Multiline{Message: "?"},
		"editor":      &Editor{Message: "?"},
	} {
		t.Run(name, func(t *testing.T) {
			var answer interface{}
			_, err := piped(t, "", func(opt AskOpt) error { return AskOne(prompt, &answer, opt) })
			if !errors.Is(err, io.EOF) {
				t.Errorf("got %v, want EOF", err)
			}
		})
	}
}

func TestMatchOptions(t *testing.T) {
	options := []string{"10", "1", "Red, dark", "red", "RED"}
	for text, want := range map[string]int{"1": 1, "3": 2, "red": 3, "Red": -1, "RED, DARK": 2, "6": -1, "0": -1, "-1": -1} {
		got, ok := matchOption(options, text)
		if ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: got %d %v, want %d", text, got, ok, want)
		}
	}
	for text, want := range map[string]map[int]bool{
		"0": {}, "2 3": {1: true, 2: true}, "Red, dark": {2: true}, "red,5,": {3: true, 4: true}, "2,x": nil, "9": nil,
	} {
		if got, _ := matchOptions(options, text); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

// Without a terminal this used to crash
func TestReadLineWithoutTerminal(t *testing.T) {
	_, err := piped(t, "", func(opt AskOpt) error {
		options := AskOptions{}
		if err := opt(&options); err != nil {
			return err
		}
		_, err := terminal.NewRuneReader(options.Stdio).ReadLine(0)
		return ignoreEscapes(options.Stdio, err)
	})
	if err == nil {
		t.Error("no error")
	}
}

// ignoreEscapes empties the output, because ReadLine asks the terminal for the cursor there
func ignoreEscapes(stdio terminal.Stdio, err error) error {
	if f, ok := stdio.Out.(*os.File); ok {
		_ = f.Truncate(0)
	}
	return err
}

func TestEditorOfOnePromptIsNotUsedForTheNext(t *testing.T) {
	before := editor
	custom := &Editor{Editor: "my-editor --wait"}
	if got := custom.findEditor(); got != "my-editor --wait" {
		t.Errorf("got %q", got)
	}
	if editor != before {
		t.Errorf("the default changed to %q", editor)
	}
}
