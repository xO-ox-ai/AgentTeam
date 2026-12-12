package control

import (
	"net/http"
	"slices"
	"time"

	"agentteam/internal/l10n"
)

type collaborationValidationIssue struct {
	TaskID     string `json:"task_id,omitempty"`
	GateID     string `json:"gate_id,omitempty"`
	Field      string `json:"field"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

func (issue collaborationValidationIssue) Error() string { return issue.Message }

type collaborationValidationIssues []collaborationValidationIssue

func (issues collaborationValidationIssues) Error() string { return issues[0].Message }

func taskValidationIssue(id, field, message, suggestion string) collaborationValidationIssue {
	return collaborationValidationIssue{TaskID: id, Field: field, Message: message, Suggestion: suggestion}
}

func gateValidationIssue(id, field, message, suggestion string) collaborationValidationIssue {
	return collaborationValidationIssue{GateID: id, Field: field, Message: message, Suggestion: suggestion}
}

func collaborationIssuesFromError(err error) collaborationValidationIssues {
	switch value := err.(type) {
	case collaborationValidationIssues:
		return value
	case collaborationValidationIssue:
		return collaborationValidationIssues{value}
	default:
		return collaborationValidationIssues{{Field: "workflow", Message: err.Error()}}
	}
}

func failCollaborationValidation(w http.ResponseWriter, err error) {
	lang := w.Header().Get("Content-Language")
	issues := slices.Clone(collaborationIssuesFromError(err))
	for i := range issues {
		issues[i].Message = l10n.ErrorMessage(lang, issues[i].Message)
		issues[i].Suggestion = l10n.ErrorMessage(lang, issues[i].Suggestion)
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"valid": false, "issues": issues,
		"error": issues[0].Message, "code": "HTTP_400", "http_status": http.StatusBadRequest, "server_time": time.Now().UTC(),
	})
}
