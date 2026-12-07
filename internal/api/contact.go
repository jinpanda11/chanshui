package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

const contactStateKey = "site_contact"
const maxContactRunes = 500

type siteContact struct {
	Contact string `json:"contact"`
	Enabled bool   `json:"enabled"`
}

// siteContactState keeps the persisted form backwards-compatible: older rows
// only contain {"contact":"..."} and should stay visible by default.
type siteContactState struct {
	Contact  string `json:"contact"`
	Disabled bool   `json:"disabled,omitempty"`
}

func (s *Server) loadContact(ctx context.Context) (siteContact, error) {
	raw, err := s.store.LoadRuntimeState(ctx, contactStateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return siteContact{Enabled: true}, nil
	}
	if err != nil {
		return siteContact{}, err
	}
	if len(raw) == 0 {
		return siteContact{Enabled: true}, nil
	}
	var value siteContactState
	if err := json.Unmarshal(raw, &value); err != nil {
		return siteContact{}, err
	}
	return siteContact{Contact: value.Contact, Enabled: !value.Disabled}, nil
}

func (s *Server) contactPublic(w http.ResponseWriter, r *http.Request) {
	contact, err := s.loadContact(r.Context())
	if err != nil {
		reply(w, 503, map[string]string{"error": "联系方式读取失败"})
		return
	}
	reply(w, 200, contact)
}

func (s *Server) adminContact(w http.ResponseWriter, r *http.Request) {
	if s.adminToken == "" {
		reply(w, 404, map[string]string{"error": "管理员入口未开启"})
		return
	}
	if !s.adminAuthorized(r) {
		reply(w, 401, map[string]string{"error": "需要管理员口令"})
		return
	}
	contact, err := s.loadContact(r.Context())
	if err != nil {
		reply(w, 503, map[string]string{"error": "联系方式读取失败"})
		return
	}
	reply(w, 200, contact)
}

func (s *Server) adminContactSave(w http.ResponseWriter, r *http.Request) {
	if s.adminToken == "" {
		reply(w, 404, map[string]string{"error": "管理员入口未开启"})
		return
	}
	if !s.adminAuthorized(r) {
		reply(w, 401, map[string]string{"error": "需要管理员口令"})
		return
	}
	var body siteContact
	if !s.readJSON(w, r, &body, false, true) {
		return
	}
	contact := strings.TrimSpace(body.Contact)
	if utf8.RuneCountInString(contact) > maxContactRunes {
		reply(w, 400, map[string]string{"error": "联系站长内容最多 500 字"})
		return
	}
	state := siteContactState{Contact: contact, Disabled: !body.Enabled}
	raw, err := json.Marshal(state)
	if err != nil {
		reply(w, 500, map[string]string{"error": "联系方式保存失败"})
		return
	}
	if err := s.store.SaveRuntimeState(r.Context(), contactStateKey, raw); err != nil {
		reply(w, 503, map[string]string{"error": "联系方式保存失败，请稍后重试"})
		return
	}
	reply(w, 200, siteContact{Contact: contact, Enabled: body.Enabled})
}
