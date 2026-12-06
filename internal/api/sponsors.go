package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	sponsorsStateKey = "sponsors"
	maxSponsors      = 20
)

// Sponsor is a homepage sponsor entry managed from the admin console.
type Sponsor struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Text      string `json:"text"`
	URL       string `json:"url,omitempty"`
	ImageURL  string `json:"image_url,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Enabled   bool   `json:"enabled"`
}

func (s *Server) loadSponsors(ctx context.Context) ([]Sponsor, error) {
	raw, err := s.store.LoadRuntimeState(ctx, sponsorsStateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return []Sponsor{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return []Sponsor{}, nil
	}
	var list []Sponsor
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Server) sponsorsPublic(w http.ResponseWriter, r *http.Request) {
	list, err := s.loadSponsors(r.Context())
	if err != nil {
		reply(w, 503, map[string]string{"error": "赞助商读取失败"})
		return
	}
	items := make([]Sponsor, 0, len(list))
	now := time.Now()
	for _, sp := range list {
		if sp.Enabled && !sponsorExpired(sp, now) {
			items = append(items, sp)
		}
	}
	reply(w, 200, map[string]any{"items": items})
}

func (s *Server) adminSponsors(w http.ResponseWriter, r *http.Request) {
	if s.adminToken == "" {
		reply(w, 404, map[string]string{"error": "管理员入口未开启"})
		return
	}
	if !s.adminAuthorized(r) {
		reply(w, 401, map[string]string{"error": "需要管理员口令"})
		return
	}
	list, err := s.loadSponsors(r.Context())
	if err != nil {
		reply(w, 503, map[string]string{"error": "赞助商读取失败"})
		return
	}
	reply(w, 200, map[string]any{"items": list})
}

func (s *Server) adminSponsorsSave(w http.ResponseWriter, r *http.Request) {
	if s.adminToken == "" {
		reply(w, 404, map[string]string{"error": "管理员入口未开启"})
		return
	}
	if !s.adminAuthorized(r) {
		reply(w, 401, map[string]string{"error": "需要管理员口令"})
		return
	}
	var body struct {
		Items []Sponsor `json:"items"`
	}
	if !s.readJSON(w, r, &body, false, true) {
		return
	}
	list, err := normalizeSponsors(body.Items)
	if err != nil {
		reply(w, 400, map[string]string{"error": err.Error()})
		return
	}
	raw, err := json.Marshal(list)
	if err != nil {
		reply(w, 500, map[string]string{"error": "赞助商保存失败"})
		return
	}
	if err := s.store.SaveRuntimeState(r.Context(), sponsorsStateKey, raw); err != nil {
		reply(w, 503, map[string]string{"error": "赞助商保存失败，请稍后重试"})
		return
	}
	reply(w, 200, map[string]any{"items": list})
}

func normalizeSponsors(list []Sponsor) ([]Sponsor, error) {
	if len(list) > maxSponsors {
		return nil, fmt.Errorf("最多保存 %d 个赞助商", maxSponsors)
	}
	out := make([]Sponsor, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, sp := range list {
		sp.Name = strings.TrimSpace(sp.Name)
		sp.Text = strings.TrimSpace(sp.Text)
		sp.URL = strings.TrimSpace(sp.URL)
		sp.ImageURL = strings.TrimSpace(sp.ImageURL)
		sp.ExpiresAt = strings.TrimSpace(sp.ExpiresAt)
		if sp.Name == "" {
			return nil, errors.New("赞助商名称不能为空")
		}
		if utf8.RuneCountInString(sp.Name) > 80 {
			return nil, errors.New("赞助商名称最多 80 字")
		}
		if utf8.RuneCountInString(sp.Text) > 300 {
			return nil, errors.New("横幅文字最多 300 字")
		}
		if sp.URL != "" && !validSponsorLink(sp.URL) {
			return nil, errors.New("赞助商链接必须是 http(s) 地址")
		}
		if sp.ImageURL != "" && !validSponsorLink(sp.ImageURL) {
			return nil, errors.New("图片地址必须是 http(s) 地址")
		}
		if sp.ExpiresAt != "" {
			if _, err := time.Parse("2006-01-02", sp.ExpiresAt); err != nil {
				return nil, errors.New("到期日期格式应为 YYYY-MM-DD")
			}
		}
		if !validSponsorID(sp.ID) {
			sp.ID = newSponsorID()
		}
		for {
			if _, exists := seen[sp.ID]; !exists {
				break
			}
			sp.ID = newSponsorID()
		}
		seen[sp.ID] = struct{}{}
		out = append(out, sp)
	}
	return out, nil
}

func validSponsorID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

func newSponsorID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("sp-%d", time.Now().UnixNano())
	}
	return "sp-" + hex.EncodeToString(buf[:])
}

func validSponsorLink(raw string) bool {
	if len(raw) > 2048 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// sponsorExpired reports whether the sponsor's expiry date has fully passed.
// A date-only expiry stays visible through the end of that day in local time.
func sponsorExpired(sp Sponsor, now time.Time) bool {
	if sp.ExpiresAt == "" {
		return false
	}
	expiry, err := time.ParseInLocation("2006-01-02", sp.ExpiresAt, now.Location())
	if err != nil {
		return false
	}
	return !now.Before(expiry.AddDate(0, 0, 1))
}
