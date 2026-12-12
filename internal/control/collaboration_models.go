package control

import (
	"bytes"

	"encoding/json"
	"errors"
	"fmt"

	"strings"
)

type collaborationModelSelection struct {
	Model      string          `json:"model,omitempty"`
	Effort     string          `json:"effort,omitempty"`
	InstanceID string          `json:"instanceId,omitempty"`
	Options    json.RawMessage `json:"options,omitempty"`
}

type collaborationModelConfig struct {
	Overall *collaborationModelSelection            `json:"overall,omitempty"`
	Roles   map[string]*collaborationModelSelection `json:"roles,omitempty"`
}

func (c *collaborationModelConfig) forRole(role string) *collaborationModelSelection {
	if c == nil {
		return nil
	}
	if selected, ok := c.Roles[role]; ok {
		return selected
	} // An explicit null follows the terminal.
	return c.Overall
}

func (c *collaborationModelConfig) validate(d *Device, profiles map[string]roleProfile) error {
	if err := validateCollaborationModel(d, c.Overall); err != nil {
		return err
	}
	for role, selected := range c.Roles {
		duty, ok := builtinRoles[role]
		if p, found := profiles[role]; found {
			duty.name = p.Name
		} else if !ok {
			return errors.New("模型配置包含未知角色")
		}
		if err := validateCollaborationModel(d, selected); err != nil {
			return fmt.Errorf("%s：%w", duty.name, err)
		}
	}
	return nil
}

func (m *collaborationModelSelection) codex() *modelSelection {
	if m == nil {
		return nil
	}
	return &modelSelection{Model: m.Model, Effort: m.Effort}
}

func validateCollaborationModel(d *Device, m *collaborationModelSelection) error {
	if m == nil {
		return nil
	}
	invalid := errors.New("模型选择与终端不匹配，请重新选择模型或跟随终端")
	options := bytes.TrimSpace(m.Options)
	hasOptions := len(options) != 0 && !bytes.Equal(options, []byte("null"))
	if strings.TrimSpace(m.Model) != m.Model || len(m.Model) > 256 || strings.ContainsAny(m.Model, "\r\n\x00") {
		return invalid
	}
	if m.InstanceID != "" || hasOptions || !m.codex().validForTurn(true) {
		return invalid
	}
	return nil
}
