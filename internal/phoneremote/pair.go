package phoneremote

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// askCode starts a pairing by a code, for a phone that opened the page by
// its address, with no QR code's secret: the computer shows the code,
// which the phone sends back once.
func (s *Server) askCode(w http.ResponseWriter, _ *http.Request, body []byte) {
	var in struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(body, &in) != nil {
		errorJSON(w, http.StatusBadRequest, "name")
		return
	}
	name, ok := cleanName(in.Name)
	if !ok {
		errorJSON(w, http.StatusBadRequest, "name")
		return
	}
	s.mu.Lock()
	now := s.cfg.Now()
	if cp := s.code; cp != nil && !cp.canceled && now.Before(cp.until) || s.asking {
		s.mu.Unlock()
		errorJSON(w, http.StatusConflict, "busy")
		return
	}
	old := s.code
	pairs := s.cfg.Timing.pairing()
	cp := &codePairing{ask: newSecret(), code: newCode(), name: name, until: now.Add(pairs)}
	s.code = cp
	s.mu.Unlock()
	if old != nil && old.hide != nil {
		old.hide()
	}
	hide := s.cfg.Host.ShowCode(name, cp.code, cp.until, func() { s.endCode(cp, true) })
	s.mu.Lock()
	cp.hide = hide
	s.mu.Unlock()
	time.AfterFunc(pairs, func() { s.endCode(cp, false) })
	writeJSON(w, map[string]string{"ask": cp.ask})
}

// endCode ends the pairing by cp's code: canceled on the computer, or run
// out.
func (s *Server) endCode(cp *codePairing, canceled bool) {
	s.mu.Lock()
	if s.code != cp {
		s.mu.Unlock()
		return
	}
	cp.canceled = cp.canceled || canceled
	if !canceled {
		s.code = nil
	}
	hide := cp.hide
	s.mu.Unlock()
	if hide != nil {
		hide()
	}
}

// pair pairs a phone: by the QR code's secret, once the user allows it on
// the computer, or by the code the computer shows, which it tries once.
// A phone paired gets its token, which only its calls' Authorization
// header sends from then on.
func (s *Server) pair(w http.ResponseWriter, r *http.Request, body []byte) {
	var in struct {
		Name   string `json:"name"`
		Secret string `json:"secret"`
		Ask    string `json:"ask"`
		Code   string `json:"code"`
	}
	if json.Unmarshal(body, &in) != nil {
		errorJSON(w, http.StatusBadRequest, "name")
		return
	}
	name, ok := cleanName(in.Name)
	if !ok {
		errorJSON(w, http.StatusBadRequest, "name")
		return
	}
	var err error
	if in.Secret != "" {
		err = s.pairBySecret(r.Context(), in.Secret, name)
	} else {
		name, err = s.pairByCode(in.Ask, in.Code)
	}
	if err != nil {
		status, word := http.StatusForbidden, "expired"
		switch {
		case errors.Is(err, ErrBusy):
			status, word = http.StatusConflict, "busy"
		case errors.Is(err, ErrWrong):
			word = "wrong"
		case errors.Is(err, ErrRefused):
			word = "refused"
		case errors.Is(err, ErrCanceled):
			word = "canceled"
		}
		errorJSON(w, status, word)
		return
	}
	token := newSecret()
	now := s.cfg.Now()
	p := Phone{ID: newSecret()[:16], Name: name, Hash: hashOf(token), Paired: now, Used: now}
	s.mu.Lock()
	s.phones = append(s.phones, p)
	s.mu.Unlock()
	s.told()
	writeJSON(w, map[string]string{"token": token, "id": p.ID, "name": name})
}

// pairBySecret takes the QR code's secret once, and asks the user whether
// the phone may control the computer.
func (s *Server) pairBySecret(ctx context.Context, secret, name string) error {
	s.mu.Lock()
	switch {
	case s.asking:
		s.mu.Unlock()
		return ErrBusy
	case s.secret == "" || !same(secret, s.secret) || !s.cfg.Now().Before(s.secretUntil):
		s.mu.Unlock()
		return ErrExpired
	}
	// It works once: the settings show another.
	s.secret, s.asking = "", true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.asking = false
		s.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timing.pairing())
	defer cancel()
	allowed, err := s.cfg.Host.Ask(ctx, name)
	switch {
	case err != nil:
		return ErrExpired
	case !allowed:
		return ErrRefused
	}
	return nil
}

// pairByCode takes the code the computer shows, once, and returns the
// name the phone gave as it asked for it.
func (s *Server) pairByCode(ask, code string) (string, error) {
	s.mu.Lock()
	cp := s.code
	switch {
	case cp == nil || ask == "" || !same(ask, cp.ask):
		s.mu.Unlock()
		return "", ErrExpired
	case cp.canceled:
		s.code = nil
		s.mu.Unlock()
		return "", ErrCanceled
	case !s.cfg.Now().Before(cp.until):
		s.code = nil
		s.mu.Unlock()
		return "", ErrExpired
	}
	// One try.
	s.code = nil
	hide := cp.hide
	s.mu.Unlock()
	if hide != nil {
		hide()
	}
	if !same(strings.ReplaceAll(code, " ", ""), cp.code) {
		return "", ErrWrong
	}
	return cp.name, nil
}

// cleanName is a phone's name as the settings list it: one line, of
// maxName characters at most, or false for none.
func cleanName(name string) (string, bool) {
	name = strings.Join(strings.Fields(name), " ")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	if name == "" {
		return "", false
	}
	if utf8.RuneCountInString(name) > maxName {
		name = string([]rune(name)[:maxName])
	}
	return name, true
}
