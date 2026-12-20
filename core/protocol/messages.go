// Package protocol defines the dependency-free, fixed-layout Taosu binary protocol.
// All integers are big-endian. See docs/core-protocol.md for the wire layout.
package protocol

type Operation uint8

const (
	Authenticate Operation = iota
	Open
	Handle
	Deactivate
	Close
	Poll
	Reload
	Exclude
	RestoreMode
	Discard
	Shutdown
	Commit
	TestKey
)

type Mode uint8

const (
	Wubi Mode = iota
	Pinyin
	English
)

type Key uint8

const (
	Other Key = iota
	Text
	Space
	Tab
	Enter
	Escape
	Backspace
	Up
	Down
	LeftShift
	RightShift
	Left
	Right
	Delete
)

type Request struct {
	Version            uint32
	Sequence, Session  uint64
	Operation          Operation
	Token              string
	Event              *KeyEvent
	Word, Code         string
	Mode, PreviousMode Mode
}
type KeyEvent struct {
	Key                Key
	Text               string
	Shortcut, CapsLock bool
}
type Response struct {
	Version           uint32
	Sequence, Session uint64
	Error             string
	Handled           bool
	Commit            string
	Beep              bool
	View              *View
}
type View struct {
	Mode                           Mode
	Composition, MarkedText        string
	Candidates                     []*Candidate
	Page, Total                    uint64
	Notice                         string
	Busy                           bool
	Phrase                         string
	EditingPhrase, DeletionAllowed bool
	Phase                          uint8
	PersistentMode, PreviousMode   Mode
}
type Candidate struct {
	Text, Hint string
	Selected   bool
}
