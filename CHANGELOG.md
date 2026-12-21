# Changelog

This fork continues from v2.3.7 of [AlecAivazis/survey](https://github.com/AlecAivazis/survey), which is no longer maintained.

## 2.4.0

### Added

* **Questions work without a real terminal.** With input from a pipe or file, in Git Bash and other mintty windows on Windows, and with `TERM=dumb`, survey now asks line by line: `Select` and `MultiSelect` print numbered options. Before, this ended in an error, a crash or a program that waited forever ([#148](https://github.com/AlecAivazis/survey/issues/148), [#328](https://github.com/AlecAivazis/survey/issues/328), [#394](https://github.com/AlecAivazis/survey/issues/394), [#457](https://github.com/AlecAivazis/survey/issues/457)).
* `Input.EditDefault` puts the default in the input, where it can be changed ([#196](https://github.com/AlecAivazis/survey/issues/196)).
* Ctrl+W deletes a word, Ctrl+U and Ctrl+X delete to the start ([#86](https://github.com/AlecAivazis/survey/issues/86)).
* `ErrPasswordVisible`: `Password` refuses to ask where the typed text cannot be hidden, which is the case in Git Bash without winpty.
* `Editor` uses `vi` or `nano` when there is no `vim` ([#279](https://github.com/AlecAivazis/survey/issues/279)).
* Builds for Solaris, illumos and AIX, and for OpenBSD versions without `syscall` ([#380](https://github.com/AlecAivazis/survey/issues/380), [#434](https://github.com/AlecAivazis/survey/issues/434)).

### Fixed

* Windows: `Cursor.Up` moved down and `Cursor.Down` moved up, so the question appeared twice after an answer ([#479](https://github.com/AlecAivazis/survey/issues/479)). The same happened on the last line of the console.
* Windows: erasing to the end of a line also erased the start of the next line.
* An answer longer than the terminal is wide erased the lines above the question ([#347](https://github.com/AlecAivazis/survey/issues/347)).
* `Multiline` erased the line above the question and left empty lines behind.
* `MultiSelect` crashed on the up arrow and space, and `Select` on Ctrl+D, when the filter had no results.
* Esc quickly followed by a key, and Alt with a key, ended the question with an error ([#387](https://github.com/AlecAivazis/survey/issues/387)).
* Ctrl with an arrow key typed `5C` or `5D`, F5 typed `~`, and F1 to F4 swallowed the next key. Home and End work in more terminals.
* Answers above 255 could not be written to a `uint`.
* `Editor.Editor` of one question was used for all later questions too, and the editor started while the terminal was still in the mode for single keys.
* A negative `Default` index for `Select` is an error instead of a crash.
