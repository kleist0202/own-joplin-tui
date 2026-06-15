package main

import (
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
		m.previewLine = 0
		m.status = "Ready"
		return m, nil

	case noteLoadedMsg:
		m.loading = false
		m.note = msg.note
		m.previewLine = 0
		m.status = "Ready"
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
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit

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
	}
	return m, nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
