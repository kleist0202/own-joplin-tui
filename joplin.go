package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client talks to the Joplin Data API (the local Web Clipper service).
type Client struct {
	host  string
	token string
	http  *http.Client
}

// NewClient builds a client from the resolved configuration.
func NewClient(cfg Config) *Client {
	return &Client{
		host:  cfg.Host,
		token: cfg.Token,
		http:  &http.Client{Timeout: 15 * time.Second},
	}
}

// Folder is a Joplin notebook.
type Folder struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	ParentID string `json:"parent_id"`
}

// Note is a Joplin note. Body is only populated by GetNote.
type Note struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	ParentID    string `json:"parent_id"`
	UpdatedTime int64  `json:"updated_time"`
}

// Resource is a Joplin attachment (image, PDF, text file, …) linked to a note.
type Resource struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Mime          string `json:"mime"`
	Filename      string `json:"filename"`
	FileExtension string `json:"file_extension"`
}

type pagedResponse struct {
	Items   json.RawMessage `json:"items"`
	HasMore bool            `json:"has_more"`
}

// buildURL assembles a request URL with the auth token and extra query params.
func (c *Client) buildURL(path string, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	q.Set("token", c.token)
	return fmt.Sprintf("%s%s?%s", c.host, path, q.Encode())
}

func (c *Client) do(ctx context.Context, method, rawurl string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawurl, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connecting to Joplin (is the Web Clipper service running?): %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("joplin API %s %d: %s", method, resp.StatusCode, string(data))
	}
	return data, nil
}

// getAllPages fetches every page of a paginated collection endpoint.
func (c *Client) getAllPages(ctx context.Context, path string, q url.Values, out interface{}) error {
	if q == nil {
		q = url.Values{}
	}
	var raw []json.RawMessage
	page := 1
	for {
		q.Set("page", fmt.Sprintf("%d", page))
		data, err := c.do(ctx, http.MethodGet, c.buildURL(path, q), nil)
		if err != nil {
			return err
		}
		var pr pagedResponse
		if err := json.Unmarshal(data, &pr); err != nil {
			return err
		}
		var items []json.RawMessage
		if err := json.Unmarshal(pr.Items, &items); err != nil {
			return err
		}
		raw = append(raw, items...)
		if !pr.HasMore {
			break
		}
		page++
	}
	// Re-marshal the collected items and decode into the caller's slice type.
	combined, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(combined, out)
}

// Ping verifies the clipper service is reachable.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodGet, c.buildURL("/ping", nil), nil)
	return err
}

// Folders returns all notebooks.
func (c *Client) Folders(ctx context.Context) ([]Folder, error) {
	q := url.Values{}
	q.Set("fields", "id,title,parent_id")
	var folders []Folder
	if err := c.getAllPages(ctx, "/folders", q, &folders); err != nil {
		return nil, err
	}
	return folders, nil
}

// Notes returns the notes within a notebook, most recently updated first.
func (c *Client) Notes(ctx context.Context, folderID string) ([]Note, error) {
	q := url.Values{}
	q.Set("fields", "id,title,parent_id,updated_time")
	q.Set("order_by", "updated_time")
	q.Set("order_dir", "DESC")
	var notes []Note
	if err := c.getAllPages(ctx, "/folders/"+folderID+"/notes", q, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

// NoteResources lists the attachments (resources) linked to a note.
func (c *Client) NoteResources(ctx context.Context, noteID string) ([]Resource, error) {
	q := url.Values{}
	q.Set("fields", "id,title,mime,filename,file_extension")
	var rs []Resource
	if err := c.getAllPages(ctx, "/notes/"+noteID+"/resources", q, &rs); err != nil {
		return nil, err
	}
	return rs, nil
}

// ResourceFile downloads the raw bytes of an attachment.
func (c *Client) ResourceFile(ctx context.Context, id string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, c.buildURL("/resources/"+id+"/file", nil), nil)
}

// Search runs a full-text search and returns matching notes across all notebooks.
func (c *Client) Search(ctx context.Context, query string) ([]Note, error) {
	q := url.Values{}
	q.Set("query", query)
	q.Set("type", "note")
	q.Set("fields", "id,title,parent_id,updated_time")
	var notes []Note
	if err := c.getAllPages(ctx, "/search", q, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

// GetNote fetches a single note including its body.
func (c *Client) GetNote(ctx context.Context, id string) (Note, error) {
	q := url.Values{}
	q.Set("fields", "id,title,body,parent_id,updated_time")
	data, err := c.do(ctx, http.MethodGet, c.buildURL("/notes/"+id, q), nil)
	if err != nil {
		return Note{}, err
	}
	var n Note
	if err := json.Unmarshal(data, &n); err != nil {
		return Note{}, err
	}
	return n, nil
}

// ---- programmatic authorisation ----

type authStartResp struct {
	AuthToken string `json:"auth_token"`
}

type authCheckResp struct {
	Status string `json:"status"`
	Token  string `json:"token"`
}

// StartAuth begins the programmatic auth handshake (POST /auth) and returns the
// short-lived auth_token used to poll for the user's decision.
func (c *Client) StartAuth(ctx context.Context) (string, error) {
	data, err := c.do(ctx, http.MethodPost, c.host+"/auth", nil)
	if err != nil {
		return "", err
	}
	var r authStartResp
	if err := json.Unmarshal(data, &r); err != nil {
		return "", err
	}
	if r.AuthToken == "" {
		return "", fmt.Errorf("joplin returned an empty auth_token")
	}
	return r.AuthToken, nil
}

// AuthStatus is the result of one /auth/check poll.
type AuthStatus struct {
	Status string // "waiting", "accepted" or "rejected"
	Token  string // API token, set only when Status == "accepted"
}

// CheckAuth polls GET /auth/check to learn whether the user accepted the request.
func (c *Client) CheckAuth(ctx context.Context, authToken string) (AuthStatus, error) {
	rawurl := fmt.Sprintf("%s/auth/check?%s", c.host, url.Values{"auth_token": {authToken}}.Encode())
	data, err := c.do(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return AuthStatus{}, err
	}
	var r authCheckResp
	if err := json.Unmarshal(data, &r); err != nil {
		return AuthStatus{}, err
	}
	return AuthStatus{Status: r.Status, Token: r.Token}, nil
}

// UpdateNoteBody writes a new body to an existing note.
func (c *Client) UpdateNoteBody(ctx context.Context, id, body string) error {
	payload, err := json.Marshal(map[string]string{"body": body})
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPut, c.buildURL("/notes/"+id, nil), bytes.NewReader(payload))
	return err
}

// CreateFolder creates a new top-level notebook with the given title.
func (c *Client) CreateFolder(ctx context.Context, title string) (Folder, error) {
	payload, err := json.Marshal(map[string]string{"title": title})
	if err != nil {
		return Folder{}, err
	}
	data, err := c.do(ctx, http.MethodPost, c.buildURL("/folders", nil), bytes.NewReader(payload))
	if err != nil {
		return Folder{}, err
	}
	var f Folder
	if err := json.Unmarshal(data, &f); err != nil {
		return Folder{}, err
	}
	return f, nil
}

// CreateNote creates a new note with the given title inside the notebook parentID.
func (c *Client) CreateNote(ctx context.Context, title, parentID string) (Note, error) {
	payload, err := json.Marshal(map[string]string{"title": title, "parent_id": parentID})
	if err != nil {
		return Note{}, err
	}
	data, err := c.do(ctx, http.MethodPost, c.buildURL("/notes", nil), bytes.NewReader(payload))
	if err != nil {
		return Note{}, err
	}
	var n Note
	if err := json.Unmarshal(data, &n); err != nil {
		return Note{}, err
	}
	return n, nil
}

// DeleteFolder deletes a notebook and the notes it contains.
func (c *Client) DeleteFolder(ctx context.Context, id string) error {
	_, err := c.do(ctx, http.MethodDelete, c.buildURL("/folders/"+id, nil), nil)
	return err
}

// DeleteNote deletes a single note.
func (c *Client) DeleteNote(ctx context.Context, id string) error {
	_, err := c.do(ctx, http.MethodDelete, c.buildURL("/notes/"+id, nil), nil)
	return err
}
