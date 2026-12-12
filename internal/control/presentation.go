package control

import (
	"encoding/json"
	"regexp"
	"strings"
)

var attachmentName = regexp.MustCompile(`(?m)^## ([^\r\n:]+):`)

func cleanUserText(value string) string {
	text := strings.TrimSpace(value)
	if strings.HasPrefix(text, "# Files mentioned by the user:") {
		prefix := text
		if at := strings.Index(text, "## My request:"); at >= 0 {
			prefix = text[:at]
			text = strings.TrimSpace(text[at+len("## My request:"):])
		} else {
			text = ""
		}
		names := []string{}
		for _, m := range attachmentName.FindAllStringSubmatch(prefix, -1) {
			names = append(names, m[1])
		}
		if len(names) > 0 {
			if text != "" {
				text += "\n\n"
			}
			text += "附件：" + strings.Join(names, "、")
		}
	}
	if strings.HasPrefix(text, "<send_user_message_question_reply>") {
		raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "<send_user_message_question_reply>"), "</send_user_message_question_reply>"))
		var replies []struct {
			Answer string `json:"answer"`
		}
		if json.Unmarshal([]byte(raw), &replies) == nil {
			parts := []string{}
			for _, r := range replies {
				parts = append(parts, r.Answer)
			}
			return strings.TrimSpace(strings.Join(parts, "\n"))
		}
	}
	for _, prefix := range []string{"<environment_context>", "<permissions instructions>", "<skills_instructions>", "<app-context>", "<collaboration_mode>", "<multi_agent_role>", "<multi_agent_mode>", "<turn_aborted>", "# AGENTS.md instructions"} {
		if strings.HasPrefix(text, prefix) {
			return ""
		}
	}
	return text
}
func displayMessages(messages []ChatMessage) []ChatMessage {
	out := make([]ChatMessage, 0, len(messages))
	for _, m := range messages {
		if m.Role == "user" {
			m.Text = cleanUserText(m.Text)
		}
		if m.Role == "assistant" {
			text, files := assistantArtifactRefs(m.Text)
			if len(files) != 0 {
				m.Text = text
				m.Attachments = append([]ChatFile(nil), m.Attachments...)
				for _, file := range files {
					m.Attachments = append(m.Attachments, file.ChatFile)
				}
			}
		}
		if m.Role == "tool" {
			m.Text = strings.SplitN(m.Text, "\n", 2)[0]
			r := []rune(m.Text)
			if len(r) > 400 {
				m.Text = string(r[:400]) + "…"
			}
		}
		if strings.TrimSpace(m.Text) != "" || len(m.Images) > 0 || len(m.Attachments) > 0 {
			out = append(out, m)
		}
	}
	return out
}

// Resolve links at view time so previously synchronized conversations get cards too.
func addReportedMessageFiles(m *ChatMessage, cwd string) {
	if m.Role != "assistant" || m.TurnID == "" {
		return
	}
	var refs []nativeMedia
	m.Text, refs = messageOutputRefs(m.Text, cwd)
	if len(refs) == 0 {
		return
	}
	m.Attachments = append([]ChatFile(nil), m.Attachments...)
	for _, ref := range refs {
		ref.OutputTurn = m.TurnID
		m.Attachments = append(m.Attachments, ref.ChatFile)
	}
}

func messageKey(m ChatMessage) string { return m.TurnID + "/" + m.ID }
func mergeNativeMessages(previous []ChatMessage, n nativeThread) []ChatMessage {
	changed := displayMessages(nativeMessages(n))
	if !n.Delta {
		return changed
	}
	byKey := map[string]ChatMessage{}
	for _, m := range displayMessages(previous) {
		byKey[messageKey(m)] = m
	}
	for _, m := range changed {
		byKey[messageKey(m)] = m
	}
	out := make([]ChatMessage, 0, len(n.Keys))
	for _, key := range n.Keys {
		if m, ok := byKey[key]; ok {
			out = append(out, m)
		}
	}
	if len(out) > 5000 {
		out = out[len(out)-5000:]
	}
	return out
}
