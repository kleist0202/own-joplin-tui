package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type focusPane int

const (
	paneNotebooks focusPane = iota
	paneNotes
	panePreview
)

// model is the root Bubble Tea model.
type model struct {
	client *Client

	notebooks []Folder
	notes     []Note
	note      Note // currently loaded note, with body

	nbCursor    int // selected notebook index
	noteCursor  int // selected note index
	previewLine int // scroll offset within the preview

	focus  focusPane
	width  int
	height int

	loading bool
	status  string
	err     error

	// pending edit state
	editPath     string
	editNoteID   string
	editOrigBody string
}

func initialModel(c *Client) model {
	return model{client: c, status: "Loading notebooks…", loading: true}
}

// ---- messages ----

type errMsg struct{ err error }
type foldersMsg struct{ folders []Folder }
type notesMsg struct {
	folderID string
	notes    []Note
}
type noteLoadedMsg struct{ note Note }
type noteSavedMsg struct{ note Note }
type editFinishedMsg struct {
	noteID  string
	body    string
	changed bool
	err     error
}

// ---- commands ----

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

func (m model) loadFolders() tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		if err := c.Ping(cx); err != nil {
			return errMsg{err}
		}
		folders, err := c.Folders(cx)
		if err != nil {
			return errMsg{err}
		}
		return foldersMsg{folders}
	}
}

func (m model) loadNotes(folderID string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		notes, err := c.Notes(cx, folderID)
		if err != nil {
			return errMsg{err}
		}
		return notesMsg{folderID: folderID, notes: notes}
	}
}

func (m model) loadNote(id string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		n, err := c.GetNote(cx, id)
		if err != nil {
			return errMsg{err}
		}
		return noteLoadedMsg{n}
	}
}

func (m model) saveNote(id, body string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		if err := c.UpdateNoteBody(cx, id, body); err != nil {
			return errMsg{err}
		}
		n, err := c.GetNote(cx, id)
		if err != nil {
			return errMsg{err}
		}
		return noteSavedMsg{n}
	}
}

// editNote writes the note body to a temp file and opens it in $EDITOR.
func (m *model) editNote() tea.Cmd {
	if m.note.ID == "" {
		m.status = "No note selected"
		return nil
	}
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}

	f, err := os.CreateTemp("", "joplin-*.md")
	if err != nil {
		return func() tea.Msg { return errMsg{err} }
	}
	if _, err := f.WriteString(m.note.Body); err != nil {
		f.Close()
		return func() tea.Msg { return errMsg{err} }
	}
	f.Close()

	m.editPath = f.Name()
	m.editNoteID = m.note.ID
	m.editOrigBody = m.note.Body

	// $EDITOR may include arguments, e.g. "code -w".
	parts := strings.Fields(editor)
	cmd := exec.Command(parts[0], append(parts[1:], f.Name())...)

	path := f.Name()
	noteID := m.note.ID
	orig := m.note.Body
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return editFinishedMsg{err: err}
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return editFinishedMsg{err: rerr}
		}
		body := string(data)
		return editFinishedMsg{noteID: noteID, body: body, changed: body != orig}
	})
}

func (m model) Init() tea.Cmd {
	return m.loadFolders()
}
