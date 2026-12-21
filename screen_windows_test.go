package survey

import (
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	allocConsole      = kernel32.NewProc("AllocConsole")
	createBuffer      = kernel32.NewProc("CreateConsoleScreenBuffer")
	bufferInfo        = kernel32.NewProc("GetConsoleScreenBufferInfo")
	readCharacters    = kernel32.NewProc("ReadConsoleOutputCharacterW")
	writeConsoleInput = kernel32.NewProc("WriteConsoleInputW")
)

type keyRecord struct {
	eventType uint16
	_         uint16
	down      int32
	repeat    uint16
	key       uint16
	scan      uint16
	char      uint16
	control   uint32
}

// onConsole runs questions in a real console and returns the lines that are there at the end.
// The keys are typed before the questions start; the console keeps them.
func onConsole(t *testing.T, before string, keys string, ask func(opt AskOpt) error) []string {
	t.Helper()
	_, _, _ = allocConsole.Call() // fails if there is one already

	name, _ := syscall.UTF16PtrFromString("CONIN$")
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatalf("no console: %v", err)
	}
	in := os.NewFile(uintptr(h), "CONIN$")
	defer in.Close()

	buffer, _, err := createBuffer.Call(syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, 0, 1, 0)
	if syscall.Handle(buffer) == syscall.InvalidHandle {
		t.Fatalf("no screen buffer: %v", err)
	}
	out := os.NewFile(buffer, "screen")
	defer out.Close()

	var info struct {
		width, height int16
		rest          [18]byte
	}
	if ok, _, err := bufferInfo.Call(buffer, uintptr(unsafe.Pointer(&info))); ok == 0 {
		t.Fatal(err)
	}

	for _, char := range utf16.Encode([]rune(keys)) {
		record := keyRecord{eventType: 1, down: 1, repeat: 1, char: char}
		var written uint32
		if ok, _, err := writeConsoleInput.Call(uintptr(h), uintptr(unsafe.Pointer(&record)), 1, uintptr(unsafe.Pointer(&written))); ok == 0 {
			t.Fatal(err)
		}
	}
	if before == "fill" {
		before = strings.Repeat("\r\n", int(info.height)-2)
	}
	if _, err := out.WriteString(before + "first line\r\n"); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- ask(WithStdio(in, out, out)) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("still waiting")
	}

	var lines []string
	for y := 0; y < int(info.height); y++ {
		row := make([]uint16, info.width)
		var read uint32
		if ok, _, err := readCharacters.Call(buffer, uintptr(unsafe.Pointer(&row[0])), uintptr(info.width), uintptr(y<<16), uintptr(unsafe.Pointer(&read))); ok == 0 {
			t.Fatal(err)
		}
		if line := strings.TrimRight(string(utf16.Decode(row)), " \x00"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestQuestionsInWindowsConsole(t *testing.T) {
	for _, before := range []string{"", "fill"} {
		t.Run("before="+before, func(t *testing.T) {
			answers := struct {
				Name  string
				Sure  bool
				Color string
			}{}
			got := onConsole(t, before, "Bob\bb\ry\rbl\r", func(opt AskOpt) error {
				return Ask([]*Question{
					{Name: "name", Prompt: &Input{Message: "Name?", Default: "x"}},
					{Name: "sure", Prompt: &Confirm{Message: "Sure?"}},
					{Name: "color", Prompt: &Select{Message: "Color?", Options: []string{"red", "blue"}}},
				}, &answers, opt)
			})
			if answers.Name != "Bob" || !answers.Sure || answers.Color != "blue" {
				t.Errorf("%+v", answers)
			}
			want := []string{"first line", "? Name? Bob", "? Sure? Yes", "? Color? blue"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("in the console:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}
