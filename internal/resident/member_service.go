//go:build oikela_photos_demo

package resident

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"time"

	"oikela/internal/household"
)

// One synthetic seat on the private qualification build. No mailbox, group,
// household role, administrator rights or recovery delegation is implied.
type memberRecord struct {
	Home                                                        identityLink
	Salt                                                        string `json:",omitempty"`
	State, Email, Subject, User, Album, Asset, Digest, CodeHash string
	Invited, Expires, Joined, Blocked, Removed                  time.Time
}

func (m memberRecord) save(dir string) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, memberFile), data)
}
func memberDigest(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

var memberUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var memberUnavailable = errors.New("member operation unavailable")

type memberService struct {
	id        householdIdentity
	auth, app *http.Client
	login     *household.SetupLogin
	base      string
}

func (b *demoBridge) memberService(ctx context.Context, v providerView, link identityLink) (*memberService, error) {
	p := b.p
	job := v.State.Job
	if job == nil {
		return nil, memberUnavailable
	}
	var id householdIdentity
	var cert household.Certificate
	addr, err := netip.ParsePrefix(job.Review.Plan.Address)
	if err != nil || readPrivateJSON(p.dir, householdIdentityFile, &id) != nil || !id.ProvisioningRetired || id.Bootstrap.Activation != "" || id.Address != addr.Addr().String() || id.Domain != v.State.HomePreparation.Plan.Home.Domain || id.Clients.PhotosID == "" || link != (identityLink{Issuer: "https://auth." + id.Domain, ClientID: id.Clients.ControllerID, Subject: id.Clients.Owner}) || readPrivateJSON(p.dir, householdCertificateFile, &cert) != nil || cert.Domain != id.Domain {
		return nil, memberUnavailable
	}
	cl, err := household.IdentityClient(cert, id.Address)
	if err != nil {
		return nil, err
	}
	appHost := "photos." + id.Domain
	app, err := household.ServiceClient(cert, id.Address, appHost)
	if err != nil {
		return nil, err
	}
	pat, err := p.householdServiceToken(ctx, job.Review.Plan, job.HostKey, true)
	if err != nil {
		return nil, err
	}
	return &memberService{id, cl, app, household.NewSetupLogin(cl, id.Domain, pat), "https://" + appHost}, nil
}

type memberFields map[string]any

func memberCall(ctx context.Context, cl *http.Client, method, endpoint, token string, input, out any) error {
	var body io.Reader
	kind := "application/json"
	switch v := input.(type) {
	case memberUpload:
		body = v.data
		kind = v.kind
	case nil:
	default:
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return memberUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", kind)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return memberUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 204 {
		return memberUnavailable
	}
	if out == nil {
		return nil
	}
	if dst, ok := out.(*[]byte); ok {
		*dst, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return err
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

type memberUpload struct {
	data io.Reader
	kind string
}

// Produce a unique sample, so deduplication cannot select a personal original.
func memberPhoto(seed string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			c := color.RGBA{uint8(45 + y/2), uint8(118 + y/3), 201, 255}
			if (x-446)*(x-446)+(y-113)*(y-113) < 49*49 {
				c = color.RGBA{255, 226, 155, 255}
			}
			if y > 260-x/4 || y > 105+x/3 {
				c = color.RGBA{39, 99, 107, 255}
			}
			if y > 165+x/4 || y > 412-x/3 {
				c = color.RGBA{20, 61, 69, 255}
			}
			if y >= 310 {
				c = color.RGBA{30, uint8(70 + seed[(x/10)%len(seed)]/3), 86, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, img, nil) != nil {
		return nil
	}
	return buf.Bytes()
}
func (s *memberService) invite(ctx context.Context, dir string, m *memberRecord, authority, owner, code string) error {
	seed, err := secret()
	if err != nil {
		return err
	}
	m.Salt, err = secret()
	if err != nil {
		return err
	}
	m.Email = "trial-" + seed[:20] + "@" + s.id.Domain
	var person struct{ UserID string }
	// The reserved test identity has no external mailbox or preexisting login.
	if memberCall(ctx, s.auth, "POST", m.Home.Issuer+"/v2/users/human", authority, memberFields{"username": m.Email, "profile": memberFields{"givenName": "Test", "familyName": "Member"}, "email": memberFields{"email": m.Email, "isVerified": true}, "password": memberFields{"password": memberDigest([]byte(m.Salt+code)) + "Aa9!", "changeRequired": true}}, &person) != nil || person.UserID == "" || person.UserID == m.Home.Subject {
		return memberUnavailable
	}
	m.Subject = person.UserID
	appPassword, err := secret()
	if err != nil {
		return err
	}
	api := s.base + "/api"
	var user struct {
		ID, Email string
		IsAdmin   bool
	}
	if memberCall(ctx, s.app, "POST", api+"/admin/users", owner, memberFields{"name": "Test member", "email": m.Email, "password": appPassword + "Aa9!", "shouldChangePassword": false}, &user) != nil || !memberUUID.MatchString(user.ID) || user.Email != m.Email || user.IsAdmin {
		return memberUnavailable
	}
	m.User = user.ID
	data := memberPhoto(seed)
	if len(data) == 0 {
		return memberUnavailable
	}
	m.Digest = memberDigest(data)
	var buf bytes.Buffer
	mp := multipart.NewWriter(&buf)
	now := time.Now().UTC().Format(time.RFC3339)
	for k, v := range map[string]string{"deviceId": "oikela", "deviceAssetId": seed[:20], "fileCreatedAt": now, "fileModifiedAt": now} {
		if mp.WriteField(k, v) != nil {
			return memberUnavailable
		}
	}
	part, err := mp.CreateFormFile("assetData", "Oikela hills.jpg")
	if err != nil {
		return err
	}
	if _, err = part.Write(data); err != nil || mp.Close() != nil {
		return memberUnavailable
	}
	var album struct{ ID string }
	var asset struct{ ID, Status string }
	if memberCall(ctx, s.app, "POST", api+"/assets", owner, memberUpload{&buf, mp.FormDataContentType()}, &asset) != nil || !memberUUID.MatchString(asset.ID) || asset.Status != "created" {
		return memberUnavailable
	}
	m.Asset = asset.ID
	if memberCall(ctx, s.app, "POST", api+"/albums", owner, memberFields{"albumName": "Oikela test • Hills", "assetIds": []string{asset.ID}}, &album) != nil || !memberUUID.MatchString(album.ID) {
		return memberUnavailable
	}
	m.Album = album.ID
	// Persist the exact target before any share. A lost response leaves a
	// removable, locally blocked seat. No code is returned until committed.
	m.State = "preparing"
	if err = m.save(dir); err != nil {
		return err
	}
	if memberCall(ctx, s.app, "PUT", api+"/albums/"+m.Album+"/users", owner, memberFields{"albumUsers": []memberFields{{"userId": m.User, "role": "viewer"}}}, nil) != nil {
		return memberUnavailable
	}
	m.Invited = time.Now().UTC()
	m.Expires = m.Invited.Add(30 * time.Minute)
	m.State = "pending"
	m.CodeHash = memberDigest([]byte(code))
	return m.save(dir)
}
func (s *memberService) remove(ctx context.Context, dir string, m *memberRecord, owner string) error {
	if !memberUUID.MatchString(m.Album) || !memberUUID.MatchString(m.User) {
		return memberUnavailable
	}
	path := s.base + "/api/albums/" + m.Album
	// Reconcile uncertain DELETE results, including a retry after restart.
	for i := 0; i < 2; i++ {
		var album struct {
			ID         string
			AlbumUsers *[]struct {
				User struct{ ID string }
				Role string
			}
		}
		if memberCall(ctx, s.app, "GET", path, owner, nil, &album) != nil || album.ID != m.Album || album.AlbumUsers == nil {
			return memberUnavailable
		}
		present := false
		for _, u := range *album.AlbumUsers {
			if !memberUUID.MatchString(u.User.ID) {
				return memberUnavailable
			}
			if u.User.ID == m.User {
				if u.Role != "viewer" {
					return memberUnavailable
				}
				present = true
			}
		}
		if !present {
			m.State = "removed"
			m.Removed = time.Now().UTC()
			return m.save(dir)
		}
		if i == 0 {
			_ = memberCall(ctx, s.app, "DELETE", path+"/user/"+m.User, owner, nil, nil)
		}
	}
	return memberUnavailable
}
func (s *memberService) session(ctx context.Context, email string) (demoSession, error) {
	var token string
	var err error
	if email == "" {
		token, err = s.login.OpenDemoPhotos(ctx, s.app, s.id.Domain, s.id.Clients.PhotosID)
	} else {
		token, err = s.login.OpenInvitedLibrary(ctx, s.app, s.id.Domain, s.id.Clients.PhotosID, email)
	}
	if err != nil {
		return demoSession{}, err
	}
	upstream, _ := url.Parse(s.base)
	return demoSession{client: s.app, token: token, upstream: upstream, expires: time.Now().Add(30 * time.Minute)}, nil
}

// Compare the private fixture record on both sides of the whole capture,
// including reconciliation when Kopia finds an earlier committed snapshot.
// The archive cannot supply its own expected authorization history.
func memberEvidence(dir string) (func([]byte) error, error) {
	var before json.RawMessage
	if err := readPrivateJSON(dir, memberFile, &before); err != nil {
		return nil, memberUnavailable
	}
	return func(archived []byte) error {
		var current json.RawMessage
		if err := readPrivateJSON(dir, memberFile, &current); err != nil {
			return memberUnavailable
		}
		if !bytes.Equal(before, archived) || !bytes.Equal(current, archived) {
			return errInvalidHouseholdArchive
		}
		return nil
	}, nil
}
