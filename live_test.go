package main

import (
	"context"
	"testing"
	"time"
)

// TestLiveChain exercises the client against a running Joplin server.
// Skips automatically if no token is configured or the server is unreachable.
func TestLiveChain(t *testing.T) {
	cfg, err := LoadConfig()
	if err != nil {
		t.Skipf("no config: %v", err)
	}
	c := NewClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := c.Ping(ctx); err != nil {
		t.Skipf("server unreachable: %v", err)
	}

	folders, err := c.Folders(ctx)
	if err != nil {
		t.Fatalf("Folders: %v", err)
	}
	t.Logf("folders: %d", len(folders))
	if len(folders) == 0 {
		return
	}

	for _, f := range folders {
		notes, err := c.Notes(ctx, f.ID)
		if err != nil {
			t.Fatalf("Notes(%s): %v", f.Title, err)
		}
		t.Logf("notebook %q: %d notes", f.Title, len(notes))
		if len(notes) > 0 {
			n, err := c.GetNote(ctx, notes[0].ID)
			if err != nil {
				t.Fatalf("GetNote: %v", err)
			}
			t.Logf("  first note %q: %d bytes body", n.Title, len(n.Body))
			return
		}
	}
}
