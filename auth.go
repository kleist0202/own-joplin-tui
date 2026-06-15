package main

import (
	"context"
	"fmt"
	"os"
	"time"
)

// authPollInterval is how often we poll /auth/check.
const authPollInterval = 1500 * time.Millisecond

// authTimeout is how long we wait for the user to accept before giving up.
const authTimeout = 2 * time.Minute

// runAuthFlow performs the programmatic clipper authorisation handshake:
// POST /auth, then poll GET /auth/check until the user accepts or rejects.
// On success it returns a Config with the granted token and persists it.
func runAuthFlow(cfg Config) (Config, error) {
	client := NewClient(cfg)

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		return cfg, fmt.Errorf("cannot reach Joplin at %s.\n"+
			"Open Joplin and enable Tools > Options > Web Clipper, then try again.\n\n%w", cfg.Host, err)
	}

	startCtx, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	authToken, err := client.StartAuth(startCtx)
	if err != nil {
		return cfg, fmt.Errorf("requesting authorisation: %w", err)
	}

	fmt.Println("Authorisation request sent to Joplin.")
	fmt.Println("Open the Joplin app and click \"Accept\" to grant access…")

	deadline := time.Now().Add(authTimeout)
	for {
		time.Sleep(authPollInterval)

		checkCtx, cancel3 := context.WithTimeout(context.Background(), 10*time.Second)
		status, err := client.CheckAuth(checkCtx, authToken)
		cancel3()
		if err != nil {
			return cfg, fmt.Errorf("checking authorisation: %w", err)
		}

		switch status.Status {
		case "accepted":
			cfg.Token = status.Token
			if err := SaveConfig(cfg); err != nil {
				// Not fatal: we still have a usable token for this session.
				fmt.Fprintf(os.Stderr, "warning: could not save token to config: %v\n", err)
			} else {
				p, _ := configPath()
				fmt.Printf("Access granted — token saved to %s\n", p)
			}
			return cfg, nil
		case "rejected":
			return cfg, fmt.Errorf("authorisation request was rejected in Joplin")
		case "waiting":
			fmt.Print(".")
		default:
			fmt.Fprintf(os.Stderr, "\nunexpected auth status %q\n", status.Status)
		}

		if time.Now().After(deadline) {
			return cfg, fmt.Errorf("\ntimed out waiting for authorisation after %s", authTimeout)
		}
	}
}
