// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package derpserver

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"tailscale.com/types/key"
	"tailscale.com/util/set"
)

// SetVerifyClientKeys restricts non-mesh client connections to only the given
// nodekeys. Passing an empty (non-nil or nil) slice denies all non-mesh clients.
//
// It must be called before serving begins.
func (s *Server) SetVerifyClientKeys(keys []key.NodePublic) {
	allowed := make(set.Set[key.NodePublic], len(keys))
	for _, k := range keys {
		allowed.Add(k)
	}
	s.allowedClientKeys = allowed
}

// LoadVerifyClientFile reads allowed client nodekeys from path (one per line;
// blank lines and lines starting with '#' are ignored) and restricts non-mesh
// client connections to those nodekeys.
//
// It must be called before serving begins.
func (s *Server) LoadVerifyClientFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	allowed, err := parseVerifyClientFile(f)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	s.allowedClientKeys = allowed
	return nil
}

func parseVerifyClientFile(r io.Reader) (set.Set[key.NodePublic], error) {
	allowed := make(set.Set[key.NodePublic])
	scanner := bufio.NewScanner(r)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var k key.NodePublic
		if err := k.UnmarshalText([]byte(line)); err != nil {
			return nil, fmt.Errorf("line %d: invalid nodekey %q: %w", lineNum, line, err)
		}
		allowed.Add(k)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return allowed, nil
}
