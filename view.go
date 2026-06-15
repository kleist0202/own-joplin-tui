package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	colActive   = lipgloss.Color("205") // pink — focused border
	colInactive = lipgloss.Color("240") // grey
	colTitle    = lipgloss.Color("213")
	colSelected = lipgloss.Color("57") // selection background
	colDim      = lipgloss.Color("244")
	colErr      = lipgloss.Color("196")
	colOK       = lipgloss.Color("78")
)

const notebooksWidth = 24
const notesWidth = 32

func (m model) View() string {
	if m.width == 0 {
		return "Initialising…"
	}

	footer := m.renderFooter()
	footerHeight := lipgloss.Height(footer)
	paneHeight := m.height - footerHeight
	if paneHeight < 3 {
		paneHeight = 3
	}

	// Inner content heights/widths (subtract 2 for the border on each side).
	innerH := paneHeight - 2

	// notebooksWidth/notesWidth already include their borders; subtract 2 more
	// for the preview pane's own border.
	previewWidth := m.width - notebooksWidth - notesWidth - 2
	if previewWidth < 10 {
		previewWidth = 10
	}

	nb := m.renderPane(
		"Notebooks",
		m.notebookLines(notebooksWidth-2, innerH),
		notebooksWidth-2, innerH, m.focus == paneNotebooks)

	notes := m.renderPane(
		m.notesTitle(),
		m.noteLines(notesWidth-2, innerH),
		notesWidth-2, innerH, m.focus == paneNotes)

	preview := m.renderPane(
		m.previewTitle(),
		m.previewLines(previewWidth, innerH),
		previewWidth, innerH, m.focus == panePreview)

	row := lipgloss.JoinHorizontal(lipgloss.Top, nb, notes, preview)
	return lipgloss.JoinVertical(lipgloss.Left, row, footer)
}

// renderPane draws a bordered box with a title bar and pre-rendered body lines.
func (m model) renderPane(title string, lines []string, w, h int, focused bool) string {
	borderColor := colInactive
	if focused {
		borderColor = colActive
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(colTitle).Width(w)
	header := titleStyle.Render(truncate(title, w))

	body := strings.Join(lines, "\n")
	content := lipgloss.JoinVertical(lipgloss.Left, header, body)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Width(w).
		Height(h).
		Render(content)
}

func (m model) notebookLines(w, h int) []string {
	rows := h - 1 // title takes one line
	if len(m.notebooks) == 0 {
		return []string{lipgloss.NewStyle().Foreground(colDim).Render("(no notebooks)")}
	}
	start := scrollStart(m.nbCursor, rows, len(m.notebooks))
	var out []string
	for i := start; i < len(m.notebooks) && len(out) < rows; i++ {
		out = append(out, renderItem(m.notebooks[i].Title, w, i == m.nbCursor, m.focus == paneNotebooks))
	}
	return out
}

func (m model) noteLines(w, h int) []string {
	rows := h - 1
	if len(m.notes) == 0 {
		return []string{lipgloss.NewStyle().Foreground(colDim).Render("(no notes)")}
	}
	start := scrollStart(m.noteCursor, rows, len(m.notes))
	var out []string
	for i := start; i < len(m.notes) && len(out) < rows; i++ {
		title := m.notes[i].Title
		if title == "" {
			title = "(untitled)"
		}
		out = append(out, renderItem(title, w, i == m.noteCursor, m.focus == paneNotes))
	}
	return out
}

func (m model) notesTitle() string {
	if m.searchMode {
		return "Search: " + m.searchQuery
	}
	return "Notes"
}

func (m model) previewTitle() string {
	if m.note.ID == "" {
		return "Preview"
	}
	t := m.note.Title
	if t == "" {
		t = "(untitled)"
	}
	return t
}

func (m model) previewLines(w, h int) []string {
	rows := h - 1
	if m.note.ID == "" {
		hint := "Select a note and press Enter.\n\nPress 'e' to edit in $EDITOR."
		return wrapBlock(lipgloss.NewStyle().Foreground(colDim).Render(hint), w, rows)
	}

	// Reserve the bottom of the pane for an attachments section (up to half the
	// pane height) so the note body stays visible above it.
	attRows := 0
	if n := len(m.resources); n > 0 {
		attRows = n + 1 // +1 for the divider
		if cap := rows / 2; attRows > cap {
			attRows = cap
		}
		if attRows < 2 {
			attRows = 0 // not enough room to show anything useful
		}
	}
	attach := m.attachmentLines(w, attRows)
	bodyRows := rows - len(attach)
	if bodyRows < 1 {
		bodyRows = 1
	}

	var wrapped []string
	for _, line := range strings.Split(m.note.Body, "\n") {
		wrapped = append(wrapped, wrapLine(line, w)...)
	}
	if m.previewLine > len(wrapped) {
		m.previewLine = len(wrapped)
	}
	end := m.previewLine + bodyRows
	if end > len(wrapped) {
		end = len(wrapped)
	}
	var visible []string
	if m.previewLine < len(wrapped) {
		visible = append(visible, wrapped[m.previewLine:end]...)
	}
	for len(visible) < bodyRows {
		visible = append(visible, "")
	}
	return append(visible, attach...)
}

// attachmentLines renders the attachments section: a divider followed by a
// windowed, highlightable list of the note's resources.
func (m model) attachmentLines(w, maxRows int) []string {
	if len(m.resources) == 0 || maxRows < 2 {
		return nil
	}
	out := []string{lipgloss.NewStyle().Foreground(colDim).Render(strings.Repeat("─", w))}

	listRows := maxRows - 1
	start := 0
	if m.resCursor >= 0 {
		start = scrollStart(m.resCursor, listRows, len(m.resources))
	}
	for i := start; i < len(m.resources) && len(out)-1 < listRows; i++ {
		r := m.resources[i]
		icon := "📎"
		if strings.HasPrefix(r.Mime, "image/") {
			icon = "🖼"
		}
		text := fmt.Sprintf(" %s %s", icon, resourceName(r))
		st := lipgloss.NewStyle().Width(w)
		if i == m.resCursor {
			st = st.Background(colSelected).Foreground(lipgloss.Color("231")).Bold(true)
		} else {
			st = st.Foreground(colDim)
		}
		out = append(out, st.Render(truncate(text, w)))
	}
	return out
}

func (m model) renderFooter() string {
	// Text-input overlay (creating a notebook/note).
	if m.inputActive {
		label, action := "New notebook: ", "enter save"
		switch m.inputKind {
		case inputNote:
			label = "New note: "
		case inputSearch:
			label, action = "Search: ", "enter search"
		}
		left := lipgloss.NewStyle().Foreground(colTitle).Bold(true).Render(label) +
			m.inputBuffer + "▏"
		return joinFooter(left, action+" · esc cancel", m.width)
	}

	// Confirmation overlay (deleting a notebook/note).
	if m.confirmActive {
		what := "Delete note \"" + m.confirmName + "\"?"
		if m.confirmKind == deleteNotebook {
			what = "Delete notebook \"" + m.confirmName + "\" and all its notes?"
		}
		left := lipgloss.NewStyle().Foreground(colErr).Bold(true).Render(what)
		return joinFooter(left, "y confirm · n cancel", m.width)
	}

	var left string
	switch {
	case m.err != nil:
		left = lipgloss.NewStyle().Foreground(colErr).Render("✗ " + oneLine(m.err.Error()))
	case strings.HasSuffix(m.status, "✓"):
		left = lipgloss.NewStyle().Foreground(colOK).Render(m.status)
	default:
		left = lipgloss.NewStyle().Foreground(colDim).Render(m.status)
	}

	help := "↑↓ move · enter open · / search · n attach · y link · e edit · mb/mn new · db/dd del · r refresh · q quit"
	return joinFooter(left, help, m.width)
}

// joinFooter places styled left text and right-aligned (raw) help on one line,
// falling back to help-only when the terminal is too narrow for both.
func joinFooter(left, help string, width int) string {
	helpStyle := lipgloss.NewStyle().Foreground(colDim)
	gap := width - lipgloss.Width(left) - lipgloss.Width(help)
	if gap < 1 {
		return helpStyle.Width(width).Render(truncate(help, width))
	}
	return left + strings.Repeat(" ", gap) + helpStyle.Render(help)
}

// ---- helpers ----

func renderItem(text string, w int, selected, focused bool) string {
	text = " " + truncate(text, w-1)
	st := lipgloss.NewStyle().Width(w)
	if selected {
		if focused {
			st = st.Background(colSelected).Foreground(lipgloss.Color("231")).Bold(true)
		} else {
			st = st.Foreground(colTitle).Bold(true)
		}
	}
	return st.Render(text)
}

// scrollStart computes the first visible index so the cursor stays in view.
func scrollStart(cursor, rows, total int) int {
	if total <= rows || cursor < rows {
		return 0
	}
	start := cursor - rows + 1
	if start+rows > total {
		start = total - rows
	}
	if start < 0 {
		start = 0
	}
	return start
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}

func oneLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", "")
}

// wrapLine hard-wraps a single logical line to width w.
func wrapLine(s string, w int) []string {
	if w <= 0 {
		return []string{""}
	}
	s = strings.ReplaceAll(s, "\t", "    ")
	r := []rune(s)
	if len(r) == 0 {
		return []string{""}
	}
	var out []string
	for len(r) > w {
		out = append(out, string(r[:w]))
		r = r[w:]
	}
	out = append(out, string(r))
	return out
}

func wrapBlock(s string, w, rows int) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		out = append(out, wrapLine(line, w)...)
	}
	for len(out) < rows {
		out = append(out, "")
	}
	if len(out) > rows {
		out = out[:rows]
	}
	return out
}
