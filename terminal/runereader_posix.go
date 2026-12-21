//go:build !windows
// +build !windows

// The terminal mode manipulation code is derived heavily from:
// https://github.com/golang/crypto/blob/master/ssh/terminal/util.go:
// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package terminal

import (
	"bufio"
	"bytes"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	normalKeypad      = '['
	applicationKeypad = 'O'
)

type runeReaderState struct {
	term   unix.Termios
	reader *bufio.Reader
	buf    *bytes.Buffer
}

func newRuneReaderState(input FileReader) runeReaderState {
	buf := new(bytes.Buffer)
	return runeReaderState{
		reader: bufio.NewReader(&BufferedReader{
			In:     input,
			Buffer: buf,
		}),
		buf: buf,
	}
}

func (rr *RuneReader) Buffer() *bytes.Buffer {
	return rr.state.buf
}

// For reading runes we just want to disable echo.
func (rr *RuneReader) SetTermMode() error {
	term, err := unix.IoctlGetTermios(int(rr.stdio.In.Fd()), ioctlReadTermios)
	if err != nil {
		return err
	}
	rr.state.term = *term

	newState := rr.state.term
	newState.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG
	// Because we are clearing canonical mode, we need to ensure VMIN & VTIME are
	// set to the values we expect. This combination puts things in standard
	// "blocking read" mode (see termios(3)).
	newState.Cc[unix.VMIN] = 1
	newState.Cc[unix.VTIME] = 0

	return unix.IoctlSetTermios(int(rr.stdio.In.Fd()), ioctlWriteTermios, &newState)
}

func (rr *RuneReader) RestoreTermMode() error {
	return unix.IoctlSetTermios(int(rr.stdio.In.Fd()), ioctlWriteTermios, &rr.state.term)
}

// ReadRune Parse escape sequences such as ESC [ A for arrow keys.
// See https://vt100.net/docs/vt102-ug/appendixc.html
func (rr *RuneReader) ReadRune() (rune, int, error) {
	r, size, err := rr.state.reader.ReadRune()
	if err != nil {
		return r, size, err
	}

	if r != KeyEscape {
		return r, size, err
	}

	if rr.state.reader.Buffered() == 0 {
		// no more characters so must be `Esc` key
		return KeyEscape, 1, nil
	}

	r, size, err = rr.state.reader.ReadRune()
	if err != nil {
		return r, size, err
	}

	// Another key right after Esc, such as j in vim mode. Alt with a key sends the same.
	if r != normalKeypad && r != applicationKeypad {
		return KeyEscape, 1, rr.state.reader.UnreadRune()
	}

	keypad := r

	// ESC [ can have parameters before its last character: ESC [ 3 ~ or ESC [ 1 ; 5 C
	var params strings.Builder
	for {
		r, size, err = rr.state.reader.ReadRune()
		if err != nil {
			return r, size, err
		}
		if keypad != normalKeypad || r < 0x20 || r > 0x3f {
			break
		}
		params.WriteRune(r)
	}

	switch r {
	case 'A': // ESC [ A or ESC O A
		return KeyArrowUp, 1, nil
	case 'B': // ESC [ B or ESC O B
		return KeyArrowDown, 1, nil
	case 'C': // ESC [ C or ESC O C
		return KeyArrowRight, 1, nil
	case 'D': // ESC [ D or ESC O D
		return KeyArrowLeft, 1, nil
	case 'F': // ESC [ F or ESC O F
		return SpecialKeyEnd, 1, nil
	case 'H': // ESC [ H or ESC O H
		return SpecialKeyHome, 1, nil
	case '~':
		switch strings.Split(params.String(), ";")[0] {
		case "1", "7":
			return SpecialKeyHome, 1, nil
		case "3":
			return SpecialKeyDelete, 1, nil
		case "4", "8":
			return SpecialKeyEnd, 1, nil
		}
	case '[': // F1 to F5 in the Linux console: ESC [ [ A
		_, _, err = rr.state.reader.ReadRune()
	}

	return IgnoreKey, 1, err
}
