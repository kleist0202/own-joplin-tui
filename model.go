package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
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

	resources []Resource // attachments of the loaded note
	resCursor int        // highlighted attachment index, or -1 for none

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

	// pendingKey holds the first key of a two-key chord ("m" or "d"), or "".
	pendingKey string

	// text-input overlay (creating a notebook or note)
	inputActive bool
	inputKind   inputKind
	inputBuffer string

	// confirmation overlay (deleting a notebook or note)
	confirmActive bool
	confirmKind   deleteKind
	confirmID     string
	confirmName   string

	// search state: when searchMode is set, the Notes pane shows results of
	// searchQuery instead of the selected notebook's notes.
	searchMode  bool
	searchQuery string
}

type inputKind int

const (
	inputNotebook inputKind = iota
	inputNote
	inputSearch
)

type deleteKind int

const (
	deleteNotebook deleteKind = iota
	deleteNote
)

func initialModel(c *Client) model {
	return model{client: c, status: "Loading notebooks…", loading: true, resCursor: -1}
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
type folderCreatedMsg struct{ folder Folder }
type noteCreatedMsg struct{ note Note }
type folderDeletedMsg struct{}
type noteDeletedMsg struct{}
type searchResultsMsg struct {
	query string
	notes []Note
}
type resourcesMsg struct {
	noteID    string
	resources []Resource
}
type resourceDownloadedMsg struct {
	path   string
	isText bool
	err    error
}
type resourceOpenedMsg struct{ err error }
type clipboardCopiedMsg struct{ err error }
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

func (m model) createFolder(title string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		f, err := c.CreateFolder(cx, title)
		if err != nil {
			return errMsg{err}
		}
		return folderCreatedMsg{f}
	}
}

func (m model) createNote(title, parentID string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		n, err := c.CreateNote(cx, title, parentID)
		if err != nil {
			return errMsg{err}
		}
		return noteCreatedMsg{n}
	}
}

func (m model) deleteFolder(id string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		if err := c.DeleteFolder(cx, id); err != nil {
			return errMsg{err}
		}
		return folderDeletedMsg{}
	}
}

func (m model) search(query string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		notes, err := c.Search(cx, query)
		if err != nil {
			return errMsg{err}
		}
		return searchResultsMsg{query: query, notes: notes}
	}
}

func (m model) loadResources(noteID string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		rs, err := c.NoteResources(cx, noteID)
		if err != nil {
			return errMsg{err}
		}
		return resourcesMsg{noteID: noteID, resources: rs}
	}
}

// downloadResource fetches an attachment to a temp file, then reports whether it
// should be opened in $EDITOR (text) or the system opener (everything else).
func (m model) downloadResource(r Resource) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		data, err := c.ResourceFile(cx, r.ID)
		if err != nil {
			return resourceDownloadedMsg{err: err}
		}
		pattern := "joplin-att-*"
		if ext := resourceExt(r); ext != "" {
			pattern += "." + ext
		}
		f, err := os.CreateTemp("", pattern)
		if err != nil {
			return resourceDownloadedMsg{err: err}
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			return resourceDownloadedMsg{err: err}
		}
		f.Close()
		return resourceDownloadedMsg{path: f.Name(), isText: isTextResource(r)}
	}
}

// openInEditor opens path in $EDITOR (a terminal program), removing it afterwards.
func (m model) openInEditor(path string) tea.Cmd {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	cmd := exec.Command(parts[0], append(parts[1:], path)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		os.Remove(path)
		return resourceOpenedMsg{err: err}
	})
}

// openInSystem launches the OS default application for path (e.g. an image
// viewer) detached, leaving the temp file in place for it to read.
func (m model) openInSystem(path string) tea.Cmd {
	return func() tea.Msg {
		cmd := openerCmd(path)
		if cmd == nil {
			return resourceOpenedMsg{err: fmt.Errorf("no system opener for %s", runtime.GOOS)}
		}
		if err := cmd.Start(); err != nil {
			return resourceOpenedMsg{err: err}
		}
		return resourceOpenedMsg{}
	}
}

func openerCmd(path string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path)
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path)
	default:
		return exec.Command("xdg-open", path)
	}
}

// selectedNote returns the note the user is currently acting on: the loaded
// note when previewing, otherwise the one highlighted in the notes list.
func (m model) selectedNote() (Note, bool) {
	if m.focus == panePreview && m.note.ID != "" {
		return m.note, true
	}
	if m.noteCursor >= 0 && m.noteCursor < len(m.notes) {
		return m.notes[m.noteCursor], true
	}
	if m.note.ID != "" {
		return m.note, true
	}
	return Note{}, false
}

// noteLink formats a note as a Joplin internal markdown link: [title](:/id).
func noteLink(n Note) string {
	title := n.Title
	if title == "" {
		title = "(untitled)"
	}
	return fmt.Sprintf("[%s](:/%s)", title, n.ID)
}

// copyToClipboard writes text to the system clipboard via an external tool.
func (m model) copyToClipboard(text string) tea.Cmd {
	return func() tea.Msg {
		cmd, err := clipboardCmd()
		if err != nil {
			return clipboardCopiedMsg{err: err}
		}
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return clipboardCopiedMsg{err: err}
		}
		return clipboardCopiedMsg{}
	}
}

// clipboardCmd picks an available clipboard tool for the current platform.
func clipboardCmd() (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("pbcopy"), nil
	case "windows":
		return exec.Command("clip"), nil
	default:
		for _, c := range [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		} {
			if _, err := exec.LookPath(c[0]); err == nil {
				return exec.Command(c[0], c[1:]...), nil
			}
		}
		return nil, fmt.Errorf("no clipboard tool found (install wl-clipboard, xclip or xsel)")
	}
}

// resourceName is the best human label for an attachment.
func resourceName(r Resource) string {
	if r.Title != "" {
		return r.Title
	}
	if r.Filename != "" {
		return r.Filename
	}
	return r.ID
}

// resourceExt returns the file extension (no dot) from metadata, or "".
func resourceExt(r Resource) string {
	if r.FileExtension != "" {
		return r.FileExtension
	}
	for _, s := range []string{r.Filename, r.Title} {
		if i := strings.LastIndex(s, "."); i >= 0 && i < len(s)-1 {
			return s[i+1:]
		}
	}
	return ""
}

// isTextResource reports whether an attachment is best opened in a text editor.
func isTextResource(r Resource) bool {
	if strings.HasPrefix(r.Mime, "text/") {
		return true
	}
	switch r.Mime {
	case "application/json", "application/xml", "application/x-yaml", "application/javascript":
		return true
	}
	switch strings.ToLower(resourceExt(r)) {
	case "md", "markdown", "txt", "text", "json", "csv", "tsv", "log", "xml",
		"yaml", "yml", "ini", "toml", "conf", "sh", "html", "htm", "js", "ts",
		"go", "py", "c", "cpp", "h", "java", "sql", "rs", "rb":
		return true
	}
	return false
}

func (m model) deleteNote(id string) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		cx, cancel := ctx()
		defer cancel()
		if err := c.DeleteNote(cx, id); err != nil {
			return errMsg{err}
		}
		return noteDeletedMsg{}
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
