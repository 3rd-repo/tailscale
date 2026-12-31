// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package derpserver

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tailscale.com/derp"
	"tailscale.com/types/key"
)

func TestParseVerifyClientFile(t *testing.T) {
	k1 := key.NewNode().Public()
	k2 := key.NewNode().Public()

	input := strings.Join([]string{
		"# allowed clients",
		"",
		"  " + k1.String() + "  ",
		"   # indented comment",
		k2.String(),
		"",
	}, "\n")

	got, err := parseVerifyClientFile(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseVerifyClientFile unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if !got.Contains(k1) || !got.Contains(k2) {
		t.Fatalf("parsed set missing expected keys")
	}

	// Empty / comments-only file should return an empty non-nil set (deny all).
	empty, err := parseVerifyClientFile(strings.NewReader("# nothing here\n\n"))
	if err != nil {
		t.Fatalf("parseVerifyClientFile(empty) unexpected error: %v", err)
	}
	if empty == nil {
		t.Fatal("parseVerifyClientFile(empty) returned nil set, want non-nil empty set")
	}
	if len(empty) != 0 {
		t.Fatalf("len(empty) = %d, want 0", len(empty))
	}

	// Invalid nodekey should return an error referencing the line number.
	bad := k1.String() + "\nnot-a-valid-key\n"
	_, err = parseVerifyClientFile(strings.NewReader(bad))
	if err == nil {
		t.Fatal("expected error for invalid nodekey, got nil")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error %q does not mention line 2", err.Error())
	}
}

func TestVerifyClientFile(t *testing.T) {
	kAllowed := key.NewNode().Public()
	kDenied := key.NewNode().Public()
	mk := "1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
	ip := netip.MustParseAddr("192.0.2.1")
	ctx := context.Background()

	s := New(key.NewNode(), t.Logf)
	defer s.Close()
	if err := s.SetMeshKey(mk); err != nil {
		t.Fatalf("SetMeshKey: %v", err)
	}

	// By default (not configured), all clients are allowed.
	if err := s.verifyClient(ctx, kDenied, &derp.ClientInfo{}, ip); err != nil {
		t.Fatalf("default verifyClient rejected client: %v", err)
	}

	// Load allowlist from file.
	p := filepath.Join(t.TempDir(), "allowed.txt")
	if err := os.WriteFile(p, []byte("# allowlist\n"+kAllowed.String()+"\n"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := s.LoadVerifyClientFile(p); err != nil {
		t.Fatalf("LoadVerifyClientFile: %v", err)
	}

	if err := s.verifyClient(ctx, kAllowed, &derp.ClientInfo{}, ip); err != nil {
		t.Fatalf("allowed key rejected: %v", err)
	}
	if err := s.verifyClient(ctx, kDenied, &derp.ClientInfo{}, ip); err == nil {
		t.Fatal("denied key unexpectedly allowed")
	}

	// Trusted mesh peers remain exempt from the allowlist.
	meshKey, err := key.ParseDERPMesh(mk)
	if err != nil {
		t.Fatalf("ParseDERPMesh: %v", err)
	}
	if err := s.verifyClient(ctx, kDenied, &derp.ClientInfo{MeshKey: meshKey}, ip); err != nil {
		t.Fatalf("mesh peer rejected: %v", err)
	}

	// Empty allowlist file denies all non-mesh clients.
	emptyPath := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(emptyPath, []byte("# empty\n"), 0600); err != nil {
		t.Fatalf("WriteFile(empty): %v", err)
	}
	if err := s.LoadVerifyClientFile(emptyPath); err != nil {
		t.Fatalf("LoadVerifyClientFile(empty): %v", err)
	}
	if err := s.verifyClient(ctx, kAllowed, &derp.ClientInfo{}, ip); err == nil {
		t.Fatal("key unexpectedly allowed with empty allowlist")
	}
}
