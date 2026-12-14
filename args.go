package main

import (
	gitpkg "github.com/blindly/spec/internal/git"
)

// splitArgs splits a command line into argv using POSIX-shell quoting rules
// only: single quotes are literal, double quotes keep spaces and allow \" and
// \\ escapes, and a backslash outside quotes escapes the next character.
// No expansion, globbing, pipes, or redirects — nothing runs through a shell.
func splitArgs(s string) ([]string, error) {
	return gitpkg.SplitArgs(s)
}
