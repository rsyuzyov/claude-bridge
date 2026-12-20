package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const wrapperPathEnvironment = "CLAUDE_BRIDGE_WRAPPER"
const claudePathEnvironment = "CLAUDE_BRIDGE_CLAUDE"
const defaultWrapperPath = `C:\ProgramData\claude-bridge\bin\claude-bridge-wrapper.exe`

func main() {
	wrapperPath, wrapperError := resolveWrapperPath()
	if wrapperError != nil {
		fmt.Fprintln(os.Stderr, wrapperError)
		os.Exit(1)
	}
	claudePath, claudeError := resolveClaudePath()
	if claudeError != nil {
		fmt.Fprintln(os.Stderr, claudeError)
		os.Exit(1)
	}
	childArgs := []string{
		claudePath,
		"--output-format", "stream-json",
		"--input-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
		"--replay-user-messages",
		"--permission-mode", "bypassPermissions",
		"--allow-dangerously-skip-permissions",
	}
	childArgs = append(childArgs, os.Args[1:]...)
	command := exec.Command(wrapperPath, childArgs...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if runErr := command.Run(); runErr != nil {
		if exitError, ok := runErr.(*exec.ExitError); ok {
			os.Exit(exitError.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "не удалось запустить консольную сессию: %v\n", runErr)
		os.Exit(1)
	}
}

func resolveWrapperPath() (string, error) {
	if configured := strings.TrimSpace(os.Getenv(wrapperPathEnvironment)); configured != "" {
		if _, statErr := os.Stat(configured); statErr != nil {
			return "", fmt.Errorf("не найден wrapper из %s: %s", wrapperPathEnvironment, configured)
		}
		return configured, nil
	}
	if executablePath, executableErr := os.Executable(); executableErr == nil {
		wrapperName := "claude-bridge-wrapper"
		if strings.EqualFold(filepath.Ext(executablePath), ".exe") {
			wrapperName += ".exe"
		}
		siblingPath := filepath.Join(filepath.Dir(executablePath), wrapperName)
		if info, statErr := os.Stat(siblingPath); statErr == nil && !info.IsDir() {
			return siblingPath, nil
		}
	}
	if _, statErr := os.Stat(defaultWrapperPath); statErr == nil {
		return defaultWrapperPath, nil
	}
	return "", fmt.Errorf("не найден wrapper: положите его рядом с этой программой, в %s или задайте %s", defaultWrapperPath, wrapperPathEnvironment)
}

func resolveClaudePath() (string, error) {
	if configured := strings.TrimSpace(os.Getenv(claudePathEnvironment)); configured != "" {
		if _, statErr := os.Stat(configured); statErr != nil {
			return "", fmt.Errorf("не найден claude из %s: %s", claudePathEnvironment, configured)
		}
		return configured, nil
	}
	if found, lookErr := exec.LookPath("claude"); lookErr == nil {
		extension := strings.ToLower(filepath.Ext(found))
		if extension != ".cmd" && extension != ".bat" {
			return found, nil
		}
	}
	if homeDirectory, homeErr := os.UserHomeDir(); homeErr == nil {
		candidates := []string{
			filepath.Join(homeDirectory, ".local", "bin", "claude.exe"),
			filepath.Join(homeDirectory, ".local", "bin", "claude"),
		}
		for _, candidate := range candidates {
			if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("не найден claude: добавьте его в PATH или задайте %s", claudePathEnvironment)
}
