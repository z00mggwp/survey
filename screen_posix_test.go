//go:build !windows
// +build !windows

package survey

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	pseudotty "github.com/creack/pty"
	"github.com/hinshun/vt10x"
)

type step struct{ wait, keys string }

// onScreen runs questions in a terminal of 40 columns and returns the lines that are on the
// screen at the end. Each step waits for a text on the screen and then types.
func onScreen(t *testing.T, steps []step, ask func(opt AskOpt) error) []string {
	t.Helper()
	pty, tty, err := pseudotty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer pty.Close()
	if err := pseudotty.Setsize(pty, &pseudotty.Winsize{Rows: 24, Cols: 40}); err != nil {
		t.Fatal(err)
	}
	screen := vt10x.New(vt10x.WithWriter(pty), vt10x.WithSize(40, 24))
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(screen, pty)
	}()

	if _, err := io.WriteString(tty, "first line\n"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- ask(WithStdio(tty, tty, tty)) }()

	for _, s := range steps {
		for i := 0; !strings.Contains(screen.String(), s.wait); i++ {
			if i == 100 {
				t.Fatalf("%q does not appear:\n%s", s.wait, screen.String())
			}
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(150 * time.Millisecond) // until the terminal no longer prints the keys itself
		if _, err := io.WriteString(pty, s.keys); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("still waiting:\n%s", screen.String())
	}
	time.Sleep(100 * time.Millisecond)
	text := screen.String()
	_ = tty.Close()

	var lines []string
	for _, line := range strings.Split(strings.TrimRight(text, " \n"), "\n") {
		lines = append(lines, strings.TrimRight(line, " "))
	}
	return lines
}

func expectLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("on the screen:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLongAnswerKeepsTheLinesAbove(t *testing.T) {
	var answer string
	long := strings.Repeat("x", 100)
	got := onScreen(t, []step{{"Name?", long + "\r"}}, func(opt AskOpt) error {
		return AskOne(&Input{Message: "Name?"}, &answer, opt)
	})
	if answer != long {
		t.Errorf("got %q", answer)
	}
	expectLines(t, got, "first line", "? Name? "+long[:32], long[:40], long[:28])
}

func TestMultilineLeavesNothingBehind(t *testing.T) {
	var answer string
	got := onScreen(t, []step{{"T?", "one\r"}, {"one", "two\r"}, {"two", "\r\r"}}, func(opt AskOpt) error {
		return AskOne(&Multiline{Message: "T?"}, &answer, opt)
	})
	if answer != "one\ntwo" {
		t.Errorf("got %q", answer)
	}
	expectLines(t, got, "first line", "? T?", "one", "two")
}

func TestMultilineDefault(t *testing.T) {
	var answer string
	got := onScreen(t, []step{{"T?", "\r"}, {"T?", "\r"}}, func(opt AskOpt) error {
		return AskOne(&Multiline{Message: "T?", Default: "d"}, &answer, opt)
	})
	if answer != "d" {
		t.Errorf("got %q", answer)
	}
	expectLines(t, got, "first line", "? T?", "d")
}

func TestKeysInInput(t *testing.T) {
	for name, c := range map[string]struct{ keys, want string }{
		"Ctrl+W":            {"hello big world \x17\x17there\r", "hello there"},
		"Ctrl+W in between": {"one two\x1b[D\x17\r", "one o"},
		"Ctrl+U":            {"wrong\x15right\r", "right"},
		"Ctrl+Left":         {"ab\x1b[1;5Dc\r", "acb"},
		"F1":                {"a\x1bOPb\r", "ab"},
		"F5":                {"a\x1b[15~b\r", "ab"},
		"Home and End":      {"b\x1b[1~a\x1b[4~c\r", "abc"},
		"Delete":            {"abc\x1b[H\x1b[3~\r", "bc"},
	} {
		t.Run(name, func(t *testing.T) {
			var answer string
			got := onScreen(t, []step{{"Name?", c.keys}}, func(opt AskOpt) error {
				return AskOne(&Input{Message: "Name?"}, &answer, opt)
			})
			if answer != c.want {
				t.Errorf("got %q, want %q", answer, c.want)
			}
			expectLines(t, got, "first line", "? Name? "+c.want)
		})
	}
}

func TestFilterWithoutResults(t *testing.T) {
	var many []string
	got := onScreen(t, []step{{"Many?", "zzz\x1b[A "}, {"Many?", "\x18 \r"}}, func(opt AskOpt) error {
		return AskOne(&MultiSelect{Message: "Many?", Options: []string{"a", "b"}}, &many, opt)
	})
	if !reflect.DeepEqual(many, []string{"a"}) {
		t.Errorf("got %q", many)
	}
	expectLines(t, got, "first line", "? Many? a")

	var one string
	got = onScreen(t, []step{{"One?", "zzz\x04"}, {"One?", "\x18\r"}}, func(opt AskOpt) error {
		return AskOne(&Select{Message: "One?", Options: []string{"a", "b"}}, &one, opt)
	})
	if one != "a" {
		t.Errorf("got %q", one)
	}
	expectLines(t, got, "first line", "? One? a")
}

func TestKeyRightAfterEscape(t *testing.T) {
	var one string
	onScreen(t, []step{{"One?", "\x1bj\r"}}, func(opt AskOpt) error {
		return AskOne(&Select{Message: "One?", Options: []string{"a", "b"}}, &one, opt)
	})
	if one != "b" {
		t.Errorf("got %q", one)
	}
}

func TestEditDefault(t *testing.T) {
	for keys, want := range map[string]string{"!\r": "hello!", "\r": "hello", "\x15\r": ""} {
		var answer string
		got := onScreen(t, []step{{"hello", keys}}, func(opt AskOpt) error {
			return AskOne(&Input{Message: "Say?", Default: "hello", EditDefault: true}, &answer, opt)
		})
		if answer != want {
			t.Errorf("got %q, want %q", answer, want)
		}
		expectLines(t, got, "first line", strings.TrimRight("? Say? "+want, " "))
	}
}
