package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case errMsg:
		m.loading = false
		m.err = msg.err
		m.status = "Error"
		return m, nil

	case foldersMsg:
		m.loading = false
		m.err = nil
		m.notebooks = msg.folders
		if m.nbCursor >= len(m.notebooks) {
			m.nbCursor = 0
		}
		m.status = "Ready"
		if len(m.notebooks) > 0 {
			m.loading = true
			m.status = "Loading notes…"
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
		return m, nil

	case notesMsg:
		m.loading = false
		// Ignore stale responses if the user moved on to another notebook.
		if len(m.notebooks) > 0 && m.notebooks[m.nbCursor].ID != msg.folderID {
			return m, nil
		}
		m.notes = msg.notes
		m.noteCursor = 0
		m.note = Note{}
		m.resources = nil
		m.resCursor = -1
		m.previewLine = 0
		m.searchMode = false
		m.searchQuery = ""
		m.status = "Ready"
		return m, nil

	case searchResultsMsg:
		m.loading = false
		m.err = nil
		m.searchMode = true
		m.searchQuery = msg.query
		m.notes = msg.notes
		m.noteCursor = 0
		m.note = Note{}
		m.resources = nil
		m.resCursor = -1
		m.previewLine = 0
		m.focus = paneNotes
		if len(msg.notes) == 0 {
			m.status = "No matches for \"" + msg.query + "\""
		} else {
			m.status = "Ready"
		}
		return m, nil

	case noteLoadedMsg:
		m.loading = false
		m.note = msg.note
		m.previewLine = 0
		m.resources = nil
		m.resCursor = -1
		m.status = "Ready"
		if msg.note.ID != "" {
			return m, m.loadResources(msg.note.ID)
		}
		return m, nil

	case resourcesMsg:
		// Ignore stale responses for a note the user has navigated away from.
		if msg.noteID != m.note.ID {
			return m, nil
		}
		m.resources = msg.resources
		m.resCursor = -1
		if n := len(m.resources); n > 0 {
			m.status = fmt.Sprintf("%d attachment(s) — press n to cycle", n)
		}
		return m, nil

	case resourceDownloadedMsg:
		if msg.err != nil {
			m.loading = false
			m.err = msg.err
			m.status = "Attachment error"
			return m, nil
		}
		if msg.isText {
			return m, m.openInEditor(msg.path)
		}
		return m, m.openInSystem(msg.path)

	case resourceOpenedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			m.status = "Open failed"
			return m, nil
		}
		m.status = "Opened ✓"
		return m, nil

	case clipboardCopiedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.status = "Clipboard error"
			return m, nil
		}
		m.status = "Note link copied ✓"
		return m, nil

	case noteSavedMsg:
		m.loading = false
		m.note = msg.note
		m.status = "Saved ✓"
		// Refresh the note list so the updated_time ordering reflects the change.
		if len(m.notebooks) > 0 {
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
		return m, nil

	case folderCreatedMsg:
		m.loading = false
		m.err = nil
		m.status = "Notebook created ✓"
		return m, m.loadFolders()

	case noteCreatedMsg:
		m.loading = false
		m.err = nil
		m.status = "Note created ✓"
		if len(m.notebooks) > 0 {
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
		return m, nil

	case folderDeletedMsg:
		m.loading = false
		m.err = nil
		m.status = "Notebook deleted ✓"
		m.notes = nil
		m.note = Note{}
		return m, m.loadFolders()

	case noteDeletedMsg:
		m.loading = false
		m.err = nil
		m.status = "Note deleted ✓"
		m.note = Note{}
		m.resources = nil
		m.resCursor = -1
		if len(m.notebooks) > 0 {
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
		return m, nil

	case editFinishedMsg:
		if m.editPath != "" {
			os.Remove(m.editPath)
			m.editPath = ""
		}
		if msg.err != nil {
			m.err = msg.err
			m.status = "Editor error"
			return m, nil
		}
		if !msg.changed {
			m.status = "No changes"
			return m, nil
		}
		m.loading = true
		m.status = "Saving…"
		return m, m.saveNote(msg.noteID, msg.body)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always quits, even from an overlay.
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}

	// Overlays capture all other keys.
	if m.inputActive {
		return m.handleInputKey(msg)
	}
	if m.confirmActive {
		return m.handleConfirmKey(msg)
	}

	// Second key of a two-key chord ("m"/"d" prefix).
	if m.pendingKey != "" {
		prefix := m.pendingKey
		m.pendingKey = ""
		return m.handleChord(prefix, msg.String())
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit

	case "m":
		m.pendingKey = "m"
		m.status = "m… (b: new notebook, n: new note)"
		return m, nil
	case "d":
		m.pendingKey = "d"
		m.status = "d… (b: delete notebook, d: delete note)"
		return m, nil

	case "/":
		m.inputActive = true
		m.inputKind = inputSearch
		m.inputBuffer = ""
		m.status = "Search:"
		return m, nil

	case "y":
		n, ok := m.selectedNote()
		if !ok {
			m.status = "No note selected to link"
			return m, nil
		}
		m.status = "Copying link…"
		return m, m.copyToClipboard(noteLink(n))

	case "n":
		if m.focus == panePreview {
			return m.cycleAttachment(1)
		}
		return m, nil
	case "N":
		if m.focus == panePreview {
			return m.cycleAttachment(-1)
		}
		return m, nil
	case "esc":
		if m.searchMode {
			m.searchMode = false
			m.searchQuery = ""
			m.note = Note{}
			if len(m.notebooks) > 0 {
				m.loading = true
				m.status = "Loading notes…"
				return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
			}
			m.notes = nil
			m.status = "Ready"
		}
		return m, nil

	case "tab", "right", "l":
		m.focus = (m.focus + 1) % 3
		return m, nil
	case "shift+tab", "left", "h":
		m.focus = (m.focus + 2) % 3
		return m, nil

	case "r":
		m.loading = true
		m.status = "Refreshing…"
		return m, m.loadFolders()

	case "e":
		return m, m.editNote()

	case "up", "k":
		return m.moveUp()
	case "down", "j":
		return m.moveDown()

	case "g", "home":
		switch m.focus {
		case paneNotebooks:
			m.nbCursor = 0
		case paneNotes:
			m.noteCursor = 0
		case panePreview:
			m.previewLine = 0
		}
		return m, nil
	case "G", "end":
		switch m.focus {
		case paneNotebooks:
			m.nbCursor = max(0, len(m.notebooks)-1)
		case paneNotes:
			m.noteCursor = max(0, len(m.notes)-1)
		}
		return m, nil

	case "enter":
		return m.activate()
	}
	return m, nil
}

// handleChord resolves the second key of an "m" (make) or "d" (delete) chord.
func (m model) handleChord(prefix, key string) (tea.Model, tea.Cmd) {
	switch prefix + key {
	case "mb": // make notebook
		m.inputActive = true
		m.inputKind = inputNotebook
		m.inputBuffer = ""
		m.status = "New notebook name:"
		return m, nil
	case "mn": // make note
		if len(m.notebooks) == 0 {
			m.status = "Create a notebook first"
			return m, nil
		}
		m.inputActive = true
		m.inputKind = inputNote
		m.inputBuffer = ""
		m.status = "New note title:"
		return m, nil
	case "db": // delete notebook
		if len(m.notebooks) == 0 || m.nbCursor >= len(m.notebooks) {
			m.status = "No notebook to delete"
			return m, nil
		}
		nb := m.notebooks[m.nbCursor]
		m.confirmActive = true
		m.confirmKind = deleteNotebook
		m.confirmID = nb.ID
		m.confirmName = nb.Title
		return m, nil
	case "dd": // delete note
		if len(m.notes) == 0 || m.noteCursor >= len(m.notes) {
			m.status = "No note to delete"
			return m, nil
		}
		nt := m.notes[m.noteCursor]
		name := nt.Title
		if name == "" {
			name = "(untitled)"
		}
		m.confirmActive = true
		m.confirmKind = deleteNote
		m.confirmID = nt.ID
		m.confirmName = name
		return m, nil
	}
	m.status = "Ready"
	return m, nil
}

// handleInputKey drives the title text-input overlay used when creating items.
func (m model) handleInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.inputActive = false
		m.inputBuffer = ""
		m.status = "Cancelled"
		return m, nil
	case tea.KeyEnter:
		title := strings.TrimSpace(m.inputBuffer)
		kind := m.inputKind
		m.inputActive = false
		m.inputBuffer = ""
		if title == "" {
			m.status = "Cancelled (empty name)"
			return m, nil
		}
		m.loading = true
		switch kind {
		case inputNotebook:
			m.status = "Creating notebook…"
			return m, m.createFolder(title)
		case inputNote:
			m.status = "Creating note…"
			return m, m.createNote(title, m.notebooks[m.nbCursor].ID)
		case inputSearch:
			m.status = "Searching…"
			return m, m.search(title)
		}
		return m, nil
	case tea.KeyBackspace:
		if r := []rune(m.inputBuffer); len(r) > 0 {
			m.inputBuffer = string(r[:len(r)-1])
		}
		return m, nil
	case tea.KeySpace:
		m.inputBuffer += " "
		return m, nil
	case tea.KeyRunes:
		m.inputBuffer += string(msg.Runes)
		return m, nil
	}
	return m, nil
}

// handleConfirmKey drives the y/n confirmation overlay used before deleting.
func (m model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		kind := m.confirmKind
		id := m.confirmID
		m.confirmActive = false
		m.loading = true
		switch kind {
		case deleteNotebook:
			m.status = "Deleting notebook…"
			return m, m.deleteFolder(id)
		case deleteNote:
			m.status = "Deleting note…"
			return m, m.deleteNote(id)
		}
		return m, nil
	default:
		m.confirmActive = false
		m.status = "Cancelled"
		return m, nil
	}
}

func (m model) moveUp() (tea.Model, tea.Cmd) {
	switch m.focus {
	case paneNotebooks:
		if m.nbCursor > 0 {
			m.nbCursor--
			m.loading = true
			m.status = "Loading notes…"
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
	case paneNotes:
		if m.noteCursor > 0 {
			m.noteCursor--
		}
	case panePreview:
		if m.previewLine > 0 {
			m.previewLine--
		}
	}
	return m, nil
}

func (m model) moveDown() (tea.Model, tea.Cmd) {
	switch m.focus {
	case paneNotebooks:
		if m.nbCursor < len(m.notebooks)-1 {
			m.nbCursor++
			m.loading = true
			m.status = "Loading notes…"
			return m, m.loadNotes(m.notebooks[m.nbCursor].ID)
		}
	case paneNotes:
		if m.noteCursor < len(m.notes)-1 {
			m.noteCursor++
		}
	case panePreview:
		lines := strings.Count(m.note.Body, "\n")
		if m.previewLine < lines {
			m.previewLine++
		}
	}
	return m, nil
}

// activate handles Enter: drill into the focused pane.
func (m model) activate() (tea.Model, tea.Cmd) {
	switch m.focus {
	case paneNotebooks:
		m.focus = paneNotes
		return m, nil
	case paneNotes:
		if m.noteCursor < len(m.notes) {
			m.focus = panePreview
			m.loading = true
			m.status = "Loading note…"
			return m, m.loadNote(m.notes[m.noteCursor].ID)
		}
	case panePreview:
		if m.resCursor >= 0 && m.resCursor < len(m.resources) {
			m.loading = true
			m.status = "Opening attachment…"
			return m, m.downloadResource(m.resources[m.resCursor])
		}
	}
	return m, nil
}

// cycleAttachment moves the attachment highlight forward (dir=1) or back (dir=-1).
func (m model) cycleAttachment(dir int) (tea.Model, tea.Cmd) {
	n := len(m.resources)
	if n == 0 {
		m.status = "No attachments in this note"
		return m, nil
	}
	switch {
	case m.resCursor < 0 && dir > 0:
		m.resCursor = 0
	case m.resCursor < 0:
		m.resCursor = n - 1
	default:
		m.resCursor = (m.resCursor + dir + n) % n
	}
	r := m.resources[m.resCursor]
	m.status = fmt.Sprintf("📎 %d/%d %s — enter to open", m.resCursor+1, n, resourceName(r))
	return m, nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
