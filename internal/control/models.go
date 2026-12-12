package control

import (
	"context"
	"encoding/json"
	"net/http"

	"time"
)

type modelSelection struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

func (m *modelSelection) valid() bool {
	return m.validForTurn(false)
}

func (m *modelSelection) validForTurn(allowEffortOnly bool) bool {
	if m == nil {
		return true
	}
	if len(m.Model) > 256 || m.Model == "" && (!allowEffortOnly || m.Effort == "") {
		return false
	}
	switch m.Effort {
	case "", "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return true
	}
	return false
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request, session browserSession) {
	id := r.PathValue("device")
	d, ok := s.device(session.Group, id)
	if !ok {
		fail(w, 404, "终端不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	a, err := s.getApp(ctx, d)
	if err != nil {
		s.executionFail(w, id, err)
		return
	}
	models := []map[string]any{}
	var currentSelection *modelSelection
	if raw, err := a.call(ctx, "config/read", map[string]any{"includeLayers": false}); err == nil {
		var config struct {
			Config struct {
				Model  string `json:"model"`
				Effort string `json:"model_reasoning_effort"`
			} `json:"config"`
		}
		if json.Unmarshal(raw, &config) == nil && config.Config.Model != "" {
			currentSelection = &modelSelection{Model: config.Config.Model, Effort: config.Config.Effort}
		}
	}
	cursor := ""
	for page := 0; page < 20; page++ {
		params := map[string]any{"limit": 100}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := a.call(ctx, "model/list", params)
		if err != nil {
			s.executionFail(w, id, err)
			return
		}
		var result struct {
			Data []struct {
				ID            string `json:"id"`
				Model         string `json:"model"`
				DisplayName   string `json:"displayName"`
				IsDefault     bool   `json:"isDefault"`
				DefaultEffort string `json:"defaultReasoningEffort"`
				Reasoning     []struct {
					Effort string `json:"reasoningEffort"`
				} `json:"supportedReasoningEfforts"`
			} `json:"data"`
			NextCursor string `json:"nextCursor"`
		}
		if json.Unmarshal(raw, &result) != nil {
			fail(w, 502, "PC 返回的模型列表格式无效")
			return
		}
		for _, m := range result.Data {
			if m.Model == "" {
				m.Model = m.ID
			}
			if m.DisplayName == "" {
				m.DisplayName = m.Model
			}
			if currentSelection == nil && m.IsDefault {
				currentSelection = &modelSelection{Model: m.Model, Effort: m.DefaultEffort}
			}
			reasoning := []map[string]string{}
			for _, effort := range m.Reasoning {
				reasoning = append(reasoning, map[string]string{"id": effort.Effort, "label": effort.Effort})
			}
			models = append(models, map[string]any{"id": m.Model, "label": m.DisplayName, "selection": modelSelection{Model: m.Model}, "reasoning": reasoning})
		}
		if result.NextCursor == "" || result.NextCursor == cursor {
			break
		}
		cursor = result.NextCursor
	}
	if _, ok := s.device(session.Group, id); !ok {
		fail(w, 404, "终端不存在")
		return
	}
	writeJSON(w, 200, map[string]any{"models": models, "currentSelection": currentSelection})
}
