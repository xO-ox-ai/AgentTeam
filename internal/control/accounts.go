package control

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type accountRecord struct {
	ID, Salt string
	Digest   []byte
}

var accountName = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{2,63}$")

func (s *Server) refreshIdentity(ctx context.Context, session browserSession) error {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	record, ok := s.store.data.Accounts[session.Email]
	if !ok || record.ID != session.AccountID || s.store.Group("account:"+record.ID) != session.Group {
		return errors.New("账号已失效")
	}
	return ctx.Err()
}

func (s *Server) accountLogin(register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.originOK(r) {
			fail(w, 403, "请求来源不匹配")
			return
		}
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Remember bool   `json:"auto_login"`
		}
		if !decode(w, r, &input) {
			return
		}
		name := strings.ToLower(strings.TrimSpace(input.Username))
		if !accountName.MatchString(name) || len(input.Password) > 1024 || (register && len([]rune(input.Password)) < 12) {
			fail(w, 400, "用户名须为 3–64 位字母、数字或 . _ -，注册密码至少 12 个字符")
			return
		}
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !s.allowLogin(peer, name) {
			fail(w, 429, "尝试过于频繁")
			return
		}
		select {
		case s.passwordWorkers <- struct{}{}:
			defer func() { <-s.passwordWorkers }()
		default:
			fail(w, 429, "服务繁忙，请稍后再试")
			return
		}
		s.store.mu.Lock()
		record, exists := s.store.data.Accounts[name]
		s.store.mu.Unlock()
		if register || !exists {
			record = accountRecord{ID: uuid(), Salt: rand.Text()}
		}
		digest, err := pbkdf2.Key(sha256.New, input.Password, []byte(record.Salt), 600000, 32)
		if err != nil {
			fail(w, 500, "密码处理失败")
			return
		}
		if register {
			record.Digest = digest
			s.store.mu.Lock()
			if _, exists := s.store.data.Accounts[name]; exists {
				s.store.mu.Unlock()
				fail(w, 409, "用户名已注册")
				return
			}
			if s.store.data.Accounts == nil {
				s.store.data.Accounts = map[string]accountRecord{}
			}
			s.store.data.Accounts[name] = record
			s.store.dirty = true
			err = s.store.saveLocked()
			if err != nil {
				delete(s.store.data.Accounts, name)
			}
			s.store.mu.Unlock()
			if err != nil {
				fail(w, 500, "保存失败")
				return
			}
		} else if !hmac.Equal(digest, record.Digest) || !exists {
			fail(w, 401, "用户名或密码错误")
			return
		}
		s.issueSession(w, r, browserSession{Email: name, AccountID: record.ID, Group: s.store.Group("account:" + record.ID), CSRF: randomToken(), Remember: input.Remember, Expires: time.Now().Add(sessionLifetime(input.Remember))})
	}
}
