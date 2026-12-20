package main

import (
	"fmt"
	"strings"
)

// buildAnswerFrame повторяет ответ VS Code на AskUserQuestion. Браузер передает
// только requestId и ответы; исходные вопросы и toolUseID берутся из tee-кадра.
func buildAnswerFrame(item feedItem, answers map[string]string) (map[string]any, error) {
	if item.RequestID == "" || item.ToolUseID == "" || len(item.Questions) == 0 {
		return nil, fmt.Errorf("question request is incomplete")
	}
	cleanAnswers := map[string]string{}
	for _, currentQuestion := range item.Questions {
		answer := strings.TrimSpace(answers[currentQuestion.Question])
		if answer == "" {
			return nil, fmt.Errorf("empty answer for %q", currentQuestion.Question)
		}
		cleanAnswers[currentQuestion.Question] = answer
	}
	updatedInput := map[string]any{}
	for key, value := range item.originalInput {
		updatedInput[key] = value
	}
	if len(updatedInput) == 0 {
		updatedInput["questions"] = item.Questions
	}
	updatedInput["answers"] = cleanAnswers
	return map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": item.RequestID,
			"response": map[string]any{
				"behavior":           "allow",
				"updatedInput":       updatedInput,
				"updatedPermissions": []any{},
				"toolUseID":          item.ToolUseID,
			},
		},
	}, nil
}
