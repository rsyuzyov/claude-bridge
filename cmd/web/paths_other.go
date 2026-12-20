//go:build !windows

package main

const mapDir = "/var/lib/claude-bridge/map"
const logDir = "/var/lib/claude-bridge"

var transcriptProjectsGlobs = []string{"/home/*/.claude/projects", "/root/.claude/projects"}
