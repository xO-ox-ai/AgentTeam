package control

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (s *Server) renameDevice(w http.ResponseWriter, r *http.Request, session browserSession) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || utf8.RuneCountInString(body.Name) > 80 || strings.IndexFunc(body.Name, unicode.IsControl) >= 0 {
		fail(w, 400, "终端名称须为 1–80 个字符，不能包含控制字符")
		return
	}
	id := r.PathValue("device")
	s.store.mu.Lock()
	d := s.store.data.Devices[id]
	if d == nil || d.Revoked || !s.groupAllowed(session.Group, d.Group) {
		s.store.mu.Unlock()
		fail(w, 404, "终端不存在")
		return
	}
	oldName, oldCustom := d.Name, d.NameCustom
	d.Name, d.NameCustom = body.Name, true
	s.store.dirty = true
	if err := s.store.saveLocked(); err != nil {
		d.Name, d.NameCustom = oldName, oldCustom
		s.store.dirty = true
		s.store.mu.Unlock()
		fail(w, 500, "无法保存终端名称")
		return
	}
	s.store.mu.Unlock()
	s.publish(session.Group, event{Type: "devices", DeviceID: id})
	writeJSON(w, 200, map[string]string{"id": id, "name": body.Name})
}
