package main

import "testing"

func TestSortSessionsByDialogUsesLatestReply(testingT *testing.T) {
	sessions := []sessionMap{
		{Pid: 1, StartedAt: 300, DialogAt: 1_000},
		{Pid: 2, StartedAt: 200, DialogAt: 3_000},
		{Pid: 3, StartedAt: 100, DialogAt: 2_000},
	}

	sortSessionsByDialog(sessions)

	expectedOrder := []int{2, 3, 1}
	for index, expectedPid := range expectedOrder {
		if sessions[index].Pid != expectedPid {
			testingT.Fatalf("unexpected session order: %#v", sessions)
		}
	}
}

func TestSortSessionsByDialogFallsBackToStartTime(testingT *testing.T) {
	sessions := []sessionMap{
		{Pid: 1, StartedAt: 100},
		{Pid: 2, StartedAt: 200},
	}

	sortSessionsByDialog(sessions)

	if sessions[0].Pid != 2 || sessions[1].Pid != 1 {
		testingT.Fatalf("sessions without dialog time must be newest first: %#v", sessions)
	}
}

func TestProjectLabelUsesDirectoryName(testingT *testing.T) {
	cases := []struct {
		workingDirectory string
		expected         string
	}{
		{workingDirectory: `C:\Users\dev\repo\project`, expected: "project"},
		{workingDirectory: `C:\Users\dev\repo\project\`, expected: "project"},
		{workingDirectory: "/home/agent/claude-bridge", expected: "claude-bridge"},
		{workingDirectory: "  ", expected: "Без проекта"},
		{workingDirectory: "", expected: "Без проекта"},
	}
	for _, testCase := range cases {
		actual := projectLabel(testCase.workingDirectory)
		if actual != testCase.expected {
			testingT.Fatalf("projectLabel(%q) = %q, want %q", testCase.workingDirectory, actual, testCase.expected)
		}
	}
}
