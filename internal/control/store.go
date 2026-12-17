package control

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}
type Device struct {
	AssistantCLI string `json:"assistant_cli,omitempty"`
	ID           string `json:"id"`

	IndexedThreads          int       `json:"indexed_threads,omitempty"`
	IndexedActiveThreads    int       `json:"indexed_active_threads,omitempty"`
	LastThreadIndex         time.Time `json:"last_thread_index,omitempty"`
	CollaborationReady      bool      `json:"collaboration_ready,omitempty"`
	CollaborationFullAccess bool      `json:"collaboration_full_access,omitempty"`
	Kind                    string    `json:"kind,omitempty"`
	Revoked                 bool      `json:"revoked,omitempty"`
	Group                   string    `json:"group_id"`
	Name                    string    `json:"name"`
	NameCustom              bool      `json:"name_custom,omitempty"`
	TokenHash               string    `json:"-"`
	StoredTokenHash         string    `json:"token_hash,omitempty"`
	CodexAuto               bool      `json:"codex_auto,omitempty"`
	CodexPath               string    `json:"codex_path"`
	CodexInstallDir         string    `json:"codex_install_dir,omitempty"`
	CodexHome               string    `json:"codex_home,omitempty"`
	Projects                []Project `json:"projects"`
	CreatedAt               time.Time `json:"created_at"`
}
type ChatImage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type ChatFile struct {
	OutputTurn string `json:"output_turn,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	Archive    string `json:"archive,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	MIME       string `json:"mimeType"`
}
type ChatMessage struct {
	Attachments []ChatFile  `json:"attachments,omitempty"`
	Images      []ChatImage `json:"images,omitempty"`
	Historical  bool        `json:"historical,omitempty"`
	CreatedAt   time.Time   `json:"created_at,omitempty"`
	UpdatedAt   time.Time   `json:"updated_at,omitempty"`
	ID          string      `json:"id"`
	Role        string      `json:"role"`
	Text        string      `json:"text"`
	TurnID      string      `json:"turn_id,omitempty"`
}
type Thread struct {
	RoleTools         roleToolSet `json:"role_tools,omitempty"`
	lastUsage         int64
	ExecutionSettings *executionSettings `json:"execution_settings,omitempty"`
	HistoryLoading    bool               `json:"history_loading,omitempty"`
	HistoryError      *historyReadError  `json:"history_error,omitempty"`
	External          bool               `json:"external,omitempty"`
	CWD               string             `json:"cwd,omitempty"`
	LastSyncedAt      time.Time          `json:"last_synced_at,omitempty"`
	ActiveTurnID      string             `json:"active_turn_id,omitempty"`
	Deliveries        []Request          `json:"deliveries,omitempty"`
	ID                string             `json:"id"`
	Group             string             `json:"group_id"`
	DeviceID          string             `json:"device_id"`
	ProjectID         string             `json:"project_id"`
	Title             string             `json:"title"`
	Status            string             `json:"status"`
	Messages          []ChatMessage      `json:"messages"`
	UpdatedAt         time.Time          `json:"updated_at"`
}
type Request struct {
	ObservedTokens  int64     `json:"observed_tokens,omitempty"`
	TurnStatus      string    `json:"turn_status,omitempty"`
	Mode            string    `json:"mode,omitempty"`
	ID              string    `json:"request_id"`
	ClientSentAt    string    `json:"client_sent_at,omitempty"`
	ReceivedAt      time.Time `json:"received_at"`
	ForwardedAt     time.Time `json:"forwarded_at,omitempty"`
	AcceptedAt      time.Time `json:"accepted_at,omitempty"`
	FirstResponseAt time.Time `json:"first_response_at,omitempty"`
	CompletedAt     time.Time `json:"completed_at,omitempty"`
	ErrorCode       string    `json:"error_code,omitempty"`
	ErrorStage      string    `json:"error_stage,omitempty"`
	RPCCode         int       `json:"rpc_code,omitempty"`
	ThreadID        string    `json:"thread_id"`
	TurnID          string    `json:"turn_id,omitempty"`
	Status          string    `json:"status"`
	Error           string    `json:"error,omitempty"`
	PayloadHash     string    `json:"payload_hash"`
}
type diskState struct {
	WorkBuddy                   map[string]string                    `json:"workbuddy,omitempty"`
	Connections                 map[string]map[string]string         `json:"connections,omitempty"`
	OfficeLibraries             map[string][]officeFolio             `json:"office_libraries,omitempty"`
	OfficePools                 map[string]officePool                `json:"office_pools,omitempty"`
	CLIReplies                  map[string]terminalCLIReply          `json:"cli_replies,omitempty"`
	ProjectDecisions            map[string][]projectDecision         `json:"project_decisions,omitempty"`
	AccountRoles                map[string]map[string]roleTemplate   `json:"account_roles,omitempty"`
	Accounts                    map[string]accountRecord             `json:"accounts,omitempty"`
	FixedTeams                  map[string]*fixedTeam                `json:"fixed_teams,omitempty"`
	CatalogPreferences          map[string]map[string]string         `json:"catalog_preferences,omitempty"`
	SelectedTeams               map[string]string                    `json:"selected_teams,omitempty"`
	RoleTemplates               map[string]roleTemplate              `json:"role_templates"`
	CollaborationPools          map[string][]collaborationPoolDevice `json:"collaboration_pools,omitempty"`
	Collaborations              map[string]*collaborationRun         `json:"collaborations,omitempty"`
	DeletedCollaborationCreates map[string]bool                      `json:"deleted_collaboration_creates,omitempty"`
	HistoryRanges               map[string]string                    `json:"history_ranges,omitempty"`
	HistoryHashes               map[string]map[string]string         `json:"history_hashes,omitempty"`
	HiddenThreads               map[string]bool                      `json:"hidden_threads,omitempty"`
	Version                     int                                  `json:"version"`
	Devices                     map[string]*Device                   `json:"devices"`
	Threads                     map[string]*Thread                   `json:"threads"`
	Requests                    map[string]Request                   `json:"requests"`
	Sessions                    map[string]browserSession            `json:"browser_sessions,omitempty"`
}
type Store struct {
	records      *recordStore
	builtinTeams []*fixedTeam
	mu           sync.Mutex
	data         diskState
	root         string
	secret       []byte
	dirty        bool
	persistErr   error
}

func randomToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func uuid() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func hashToken(s string) string             { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func OpenStore(root string) (*Store, error) { return openStore(root, DatabaseConfig{}) }

func openStore(root string, cfg DatabaseConfig) (result *Store, openErr error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	secretPath := filepath.Join(root, "secret")
	secret, err := os.ReadFile(secretPath)
	if errors.Is(err, os.ErrNotExist) {
		for _, name := range []string{"state.json", "state.sqlite3", "storage.id"} {
			if _, statErr := os.Stat(filepath.Join(root, name)); !errors.Is(statErr, os.ErrNotExist) {
				return nil, errors.New("existing data requires its original secret")
			}
		}
		secret = make([]byte, 32)
		if _, err = rand.Read(secret); err != nil {
			return nil, err
		}
		if err = os.WriteFile(secretPath, secret, 0600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(secret) != 32 {
		return nil, errors.New("invalid store secret")
	}
	s := &Store{root: root, secret: secret, data: diskState{Version: 1, Devices: map[string]*Device{}, Threads: map[string]*Thread{}, Requests: map[string]Request{}}}
	defer func() {
		if openErr != nil && s.records != nil {
			s.records.db.Close()
		}
	}()
	raw, err := s.loadRecords(cfg)
	if err != nil {
		return nil, err
	}
	if raw != nil {
		if err = json.Unmarshal(raw, &s.data); err != nil {
			return nil, err
		}
		if s.data.Version != 1 || s.data.Devices == nil || s.data.Threads == nil || s.data.Requests == nil {
			return nil, errors.New("unsupported state file")
		}
	}
	if s.data.HiddenThreads == nil {
		s.data.HiddenThreads = map[string]bool{}
	}
	if s.data.Sessions == nil {
		s.data.Sessions = map[string]browserSession{}
	}
	s.restoreBuiltinRoles(time.Now().UTC())
	for _, catalog := range s.data.AccountRoles {
		for id, seed := range s.data.RoleTemplates {
			if _, exists := catalog[id]; !exists && seed.Builtin {
				catalog[id] = seed
				s.dirty = true
			}
		}
	}
	if err := s.loadBuiltinTeams(); err != nil {
		return nil, err
	}
	for _, d := range s.data.Devices {
		d.TokenHash = d.StoredTokenHash
		d.StoredTokenHash = ""
	}
	for key, t := range s.data.Threads {
		if device := s.data.Devices[t.DeviceID]; device == nil || device.Group != t.Group {
			if len(t.Messages) > 0 || len(s.data.HistoryHashes[key]) > 0 {
				t.Messages = nil
				delete(s.data.HistoryHashes, key)
				s.dirty = true
			}
		}
		if t.Status == "running" || t.Status == "submitting" || t.Status == "approval" {
			t.Status = "unknown"
			s.dirty = true
		}
	}
	for id, r := range s.data.Requests {
		if r.Status == "submitting" {
			r.Status = "unknown"
			s.data.Requests[id] = r
			s.dirty = true
		}
	}
	if s.dirty || s.records.revision == 0 {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	if err = s.markDatabase(); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Store) Group(key string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(key))
	return hex.EncodeToString(m.Sum(nil))
}

func normalizedOwnerEmail(value string) string {
	email := strings.ToLower(strings.TrimSpace(value))
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || domain == "" || len(email) > 320 || strings.Contains(domain, "@") || strings.ContainsFunc(email, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return ""
	}
	return email
}

func (s *Store) emailOwner(email string) string {
	if email = normalizedOwnerEmail(email); email == "" {
		return ""
	}
	return s.Group("email:" + email)
}
func (s *Store) saveLocked() error {
	// Marshal a separate disk view so hashes never leak through HTTP device responses.
	view := diskState{HistoryHashes: s.data.HistoryHashes, Version: 1, Devices: map[string]*Device{}, Threads: s.data.Threads, Requests: s.data.Requests, Sessions: s.data.Sessions, HiddenThreads: s.data.HiddenThreads}
	view.Accounts = s.data.Accounts
	view.Connections = s.data.Connections
	view.FixedTeams, view.SelectedTeams = s.data.FixedTeams, s.data.SelectedTeams
	view.AccountRoles = s.data.AccountRoles
	view.CatalogPreferences = s.data.CatalogPreferences
	view.RoleTemplates = s.data.RoleTemplates
	view.HistoryRanges = s.data.HistoryRanges
	view.CollaborationPools = s.data.CollaborationPools
	view.OfficePools = s.data.OfficePools
	view.OfficeLibraries = s.data.OfficeLibraries
	view.WorkBuddy = s.data.WorkBuddy
	view.Collaborations = s.data.Collaborations
	view.DeletedCollaborationCreates = s.data.DeletedCollaborationCreates
	for id, d := range s.data.Devices {
		copy := *d
		copy.StoredTokenHash = d.TokenHash
		view.Devices[id] = &copy
	}
	if err := s.records.save(view); err != nil {
		return err
	}
	s.dirty = false
	s.persistErr = nil
	return nil
}
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return s.persistErr
	}
	s.persistErr = s.saveLocked()
	return s.persistErr
}
