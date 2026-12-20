//go:build oikela_photos_demo

package resident

import (
	"context"
	_ "embed"
	"html/template"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const peoplePath = "/home/people"
const joinPath = "/join"
const picturePath = "/join/photo"
const memberCookie = "oikela_test_member"

type memberAccess struct {
	sync.Mutex
	cookie, subject string
	lease           demoSession
}

func (a *memberAccess) clear() {
	if a.lease.token != "" {
		go a.lease.close()
	}
	a.cookie = ""
	a.subject = ""
	a.lease = demoSession{}
}
func (a *memberAccess) valid(r *http.Request, m memberRecord) bool {
	c, err := r.Cookie(memberCookie)
	return m.State == "active" && a.subject != "" && a.subject == m.Subject && err == nil && a.cookie != "" && equal(c.Value, a.cookie) && time.Now().Before(a.lease.expires)
}
func memberOriginal(ctx context.Context, s demoSession, m memberRecord) ([]byte, error) {
	var data []byte
	if !memberUUID.MatchString(m.Asset) || memberCall(ctx, s.client, "GET", s.upstream.String()+"/api/assets/"+m.Asset+"/original", s.token, nil, &data) != nil || len(data) == 0 || memberDigest(data) != m.Digest {
		return nil, memberUnavailable
	}
	return data, nil
}

//go:embed members.html
var membersHTML string
var peoplePage = template.Must(template.New("people").Parse(membersHTML))

func memberProtection(m memberRecord, v providerView, now time.Time) string {
	h := v.State.HomeProtection
	if v.SaveFailed || h == nil || m.State != "removed" || m.Removed.IsZero() {
		return "pending"
	}
	if h.Status == "running" {
		return "running"
	}
	// The completion date and the next scheduled profile cannot establish
	// what was captured after this member lost access.
	if h.Status != "verified" || !h.hasReceipt() || h.VerifiedAt.After(now) ||
		!h.Window.known(h.VerifiedAt) || !h.Window.Start.After(m.Removed) {
		return "pending"
	}
	switch v.State.verifiedScope(h) {
	case coreWithPhotosArchive, legacyPhotosArchive:
		return "verified"
	default:
		return "pending"
	}
}

type memberPage struct {
	Protection                                string
	Owner, Viewing                            bool
	State, CSRF, Nonce, Code, Error, Revision string
}

func (b *demoBridge) members(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	nonce, err := secret()
	if err != nil {
		http.Error(w, "Try again", 503)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; font-src 'self'; img-src 'self'; script-src 'nonce-"+nonce+"'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.Method != "GET" && r.Method != "POST" || r.URL.Path == picturePath && r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	if r.Method == "POST" {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+b.host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), b.csrf) {
			http.Error(w, "Reopen this page and try again.", 403)
			return
		}
	}
	v := b.p.view("", nil)
	link, err := b.access.record()
	if err != nil || !b.access.isManagedOwner(link) || b.host != b.p.listenerHost || v.State.HomePhotos == nil || v.State.HomePhotos.Status != "ready" || photosReview(v.State.HomePreparation) == "" || v.State.HomePhotos.Review != photosReview(v.State.HomePreparation) {
		http.NotFound(w, r)
		return
	}
	page := memberPage{Owner: r.URL.Path == peoplePath, CSRF: b.csrf, Nonce: nonce}
	if page.Owner && b.access.session(r) != "OIDC" {
		if r.Method == "GET" {
			http.Redirect(w, r, "/home", 303)
		} else {
			http.Error(w, "Sign in as the homeowner first.", 403)
		}
		return
	}
	a := &b.people
	a.Lock()
	defer a.Unlock()
	var m memberRecord
	if readPrivateJSON(b.p.dir, "photos-member.json", &m) != nil || m.State != "" && m.Home != link {
		http.Error(w, "Access is paused. Check the home record.", 503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	if r.URL.Path == picturePath {
		if !a.valid(r, m) {
			http.Error(w, "This photo is private.", 403)
			return
		}
		data, err := memberOriginal(ctx, a.lease, m)
		if err != nil {
			http.Error(w, "Photo unavailable.", 403)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(data)
		return
	}
	status := 200
	if r.Method == "POST" {
		action := r.PostForm.Get("action")
		password := r.PostForm.Get("password")
		if action == "leave" && !page.Owner && a.valid(r, m) {
			a.clear()
			http.Redirect(w, r, joinPath, 303)
			return
		}
		if password == "" || !utf8.ValidString(password) || utf8.RuneCountInString(password) > 128 {
			http.Error(w, "Check your password.", 400)
			return
		}
		if page.Owner {
			if (action != "invite" && action != "remove") || !equal(r.PostForm.Get("revision"), m.Subject) || action == "invite" && m.State != "" && m.State != "removed" || action == "remove" && (m.State == "" || m.State == "removed") {
				http.Error(w, "Reopen People for the latest access details.", 409)
				return
			}
			page.Code, page.Error = b.manageMember(w, r.WithContext(ctx), v, link, &m, action, password)
			if page.Error == "" && action == "remove" {
				if v.State.HomeBackup != nil && v.State.HomeBackup.Phase == "verified" {
					_ = b.p.startScheduledBackup(b.access, true)
				}
				http.Redirect(w, r, peoplePath, http.StatusSeeOther)
				return
			}
		} else {
			if action != "accept" && action != "signin" {
				http.Error(w, "Only the owner can change access.", 403)
				return
			}
			page.Error = b.enterMember(w, r.WithContext(ctx), v, link, &m, action, password)
			if page.Error == "" {
				http.Redirect(w, r, joinPath, 303)
				return
			}
			status = 403
		}
		if page.Error != "" && status == 200 {
			status = 400
		}
	}
	page.State = m.State
	if page.State == "pending" && !time.Now().Before(m.Expires) {
		page.State = "expired"
	}
	if page.Owner {
		page.Revision = m.Subject
		page.Protection = memberProtection(m, v, time.Now())
	} else {
		page.Viewing = a.valid(r, m)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = peoplePage.Execute(w, page)
}

func (b *demoBridge) manageMember(w http.ResponseWriter, r *http.Request, v providerView, link identityLink, m *memberRecord, action, password string) (string, string) {
	ctx := r.Context()
	s, err := b.memberService(ctx, v, link)
	if err != nil || s.login.Authenticate(ctx, link.Subject, "", password) != nil {
		return "", "Couldn’t confirm your owner sign-in. Check your password and try again."
	}
	if b.access.session(r) != "OIDC" {
		return "", "Sign in again from Home."
	}
	if action == "remove" {
		m.State = "blocked"
		m.CodeHash, m.Salt = "", ""
		m.Blocked = time.Now().UTC()
		if m.save(b.p.dir) != nil {
			return "", "Couldn’t save removal. Please try again."
		}
		b.people.clear()
		owner, err := s.session(ctx, "")
		if err != nil {
			return "", "Oikela access is blocked. Retry to finish removing Photos access."
		}
		defer owner.close()
		if s.remove(ctx, b.p.dir, m, owner.token) != nil {
			return "", "Oikela access is blocked. Retry to confirm Photos access is gone."
		}
		return "", ""
	}
	code, err := secret()
	if err != nil {
		return "", "Please retry."
	}
	next := memberRecord{Home: link}
	err = b.access.finishOwnerLogin(w, r, link, false, s.login, "invite-test-member", func(review, authority string, current identityLink) error {
		if current != link || review != "invite-test-member" {
			return memberUnavailable
		}
		owner, err := s.session(ctx, "")
		if err != nil {
			return err
		}
		defer owner.close()
		return s.invite(ctx, b.p.dir, &next, authority, owner.token, code)
	})
	if err != nil {
		_ = readPrivateJSON(b.p.dir, "photos-member.json", m)
		return "", "No invitation was issued. Check Photos and your owner sign-in, then try again."
	}
	*m = next
	return code, ""
}

func (b *demoBridge) enterMember(w http.ResponseWriter, r *http.Request, v providerView, link identityLink, m *memberRecord, action, password string) string {
	ctx := r.Context()
	activation := ""
	if action == "accept" {
		code := strings.TrimSpace(r.PostForm.Get("code"))
		if m.State != "pending" || !time.Now().Before(m.Expires) || len(code) != 64 || !equal(memberDigest([]byte(code)), m.CodeHash) {
			return "This invitation is invalid, expired or already used. Ask the owner for a new one."
		}
		if len(m.Salt) != 64 {
			return "Please ask the owner for a new invitation."
		}
		activation = memberDigest([]byte(m.Salt+code)) + "Aa9!"
	} else if m.State != "active" {
		return "This home isn’t shared with you."
	}
	if m.Subject == "" || m.Subject == link.Subject || !strings.HasPrefix(m.Email, "trial-") {
		return "Access is unavailable."
	}
	s, err := b.memberService(ctx, v, link)
	if err != nil || s.login.Authenticate(ctx, m.Subject, activation, password) != nil {
		return "Couldn’t sign in. Check your member password and try again."
	}
	session, err := s.session(ctx, m.Email)
	if err != nil {
		return "Photos couldn’t sign you in. Please retry with the same password."
	}
	issued := false
	defer func() {
		if !issued {
			session.close()
		}
	}()
	var me struct {
		ID      string
		IsAdmin bool
	}
	if memberCall(ctx, s.app, "GET", s.base+"/api/users/me", session.token, nil, &me) != nil || me.ID != m.User || me.IsAdmin {
		return "Access could not be confirmed."
	}
	if _, err := memberOriginal(ctx, session, *m); err != nil {
		return "The photo is no longer shared or couldn’t be opened."
	}
	key, err := secret()
	if err != nil {
		return "Please retry."
	}
	if action == "accept" {
		if !time.Now().Before(m.Expires) {
			return "Your invitation expired. Ask for a new one."
		}
		m.State = "active"
		m.CodeHash, m.Salt = "", ""
		m.Joined = time.Now().UTC()
		if m.save(b.p.dir) != nil {
			return "Couldn’t finish joining. Retry with the same password."
		}
	}
	b.people.clear()
	b.people.cookie, b.people.subject, b.people.lease = key, m.Subject, session
	issued = true
	http.SetCookie(w, &http.Cookie{Name: memberCookie, Value: key, Path: joinPath, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
	return ""
}
