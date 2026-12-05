package nas

import (
	"mygo-music/internal/music"
	"net/http"
	"rsc.io/qr"
	"time"
)

type signIn struct {
	cancelSource func()
	ID           string             `json:"id"`
	Status       string             `json:"status"`
	Prompt       music.SignInPrompt `json:"prompt"`
	Account      *music.Account     `json:"account,omitempty"`
	Error        string             `json:"error,omitempty"`
	Web          *webChallenge      `json:"web,omitempty"`
}

func (s *Server) signInAPI(w http.ResponseWriter, r *http.Request, u *user, route string) {
	id := r.URL.Query().Get("source")
	if r.Method == "GET" && (route == "api/signin" || route == "api/signin-qr") {
		u.promptMu.Lock()
		pending := u.prompts[id]
		var result signIn
		if pending != nil {
			result = *pending
		}
		u.promptMu.Unlock()
		if wanted := r.URL.Query().Get("id"); wanted != "" && wanted != result.ID {
			problem(w, 409, "sign-in attempt replaced")
			return
		}
		if route == "api/signin-qr" {
			if result.Prompt.QR == "" {
				http.NotFound(w, r)
				return
			}
			code, err := qr.Encode(result.Prompt.QR, qr.M)
			if err != nil {
				problem(w, 400, "QR payload too large")
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(code.PNG())
			return
		}
		reply(w, result)
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "method not allowed")
		return
	}
	var req struct {
		Source string `json:"source"`
		ID     string `json:"id,omitempty"`
		Cancel bool   `json:"cancel"`
	}
	if decode(w, r, &req) != nil {
		problem(w, 400, "invalid sign-in request")
		return
	}
	id = req.Source
	if req.Cancel {
		u.promptMu.Lock()
		if req.ID != "" && (u.prompts[id] == nil || u.prompts[id].ID != req.ID) {
			u.promptMu.Unlock()
			reply(w, map[string]bool{"ok": true, "canceled": false})
			return
		}
		var stop func()
		if active := u.prompts[id]; active != nil {
			if active.Web != nil {
				active.Web.cancel()
			}
			stop = active.cancelSource
		}
		u.prompts[id] = &signIn{ID: randomID(), Status: "canceled"}
		u.promptMu.Unlock()
		if stop != nil {
			stop()
		}
		reply(w, map[string]bool{"ok": true})
		return
	}
	u.mu.RLock()
	src, err := s.validateSource(u, id)
	if err != nil {
		u.mu.RUnlock()
		problem(w, 404, "source unavailable")
		return
	}
	if !src.Can("signIn") {
		u.mu.RUnlock()
		problem(w, 422, "source has no sign-in capability")
		return
	}
	epoch := randomID()
	u.promptMu.Lock()
	if previous := u.prompts[id]; previous != nil && previous.Status == "pending" {
		u.promptMu.Unlock()
		u.mu.RUnlock()
		problem(w, 409, "sign-in already in progress")
		return
	}
	if err := u.rotateCatalog(id); err != nil {
		u.promptMu.Unlock()
		u.mu.RUnlock()
		s.sourceError(w, err)
		return
	}
	attempt := &signIn{ID: epoch, Status: "pending"}
	if c, ok := src.(music.SignInCanceler); ok {
		attempt.cancelSource = c.CancelSignIn
	}
	u.prompts[id] = attempt
	u.promptMu.Unlock()
	if p, ok := src.(music.Prompter); ok {
		p.OnSignInPrompt(func(prompt music.SignInPrompt) {
			u.promptMu.Lock()
			defer u.promptMu.Unlock()
			if active := u.prompts[id]; active != nil && active.ID == epoch && active.Status == "pending" {
				active.Prompt = prompt
			}
		})
	}
	// Hold the read lease until completion: plugin upgrade cannot retire a live VM.
	go func() {
		defer u.mu.RUnlock()
		account, err := src.SignIn()
		if rotateErr := u.rotateCatalog(id); rotateErr != nil {
			err = rotateErr
		}
		u.promptMu.Lock()
		defer u.promptMu.Unlock()
		if active := u.prompts[id]; active != nil && active.ID == epoch && active.Status == "pending" {
			if err != nil {
				active.Status = "error"
				active.Error = err.Error()
			} else {
				s.forgetPrepared(u, id)
				active.Status = "complete"
				active.Account = account
			}
		}
	}()
	w.Header().Set("Retry-After", time.Second.String())
	reply(w, map[string]string{"id": epoch, "status": "pending"})
}
