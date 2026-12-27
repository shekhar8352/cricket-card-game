package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// The account tests go through the real routes with a real Postgres. Like the
// match service tests they run only when CRICKET_TEST_DATABASE_URL names a
// *_test database on this machine. Both packages migrate it, so run them with
// go test -p 1.

var (
	dbOnce  sync.Once
	dbStore *store.Store
	dbErr   error
)

func testServer(t *testing.T) *Server {
	t.Helper()
	raw := os.Getenv("CRICKET_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set CRICKET_TEST_DATABASE_URL to a local *_test database to run account tests")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("CRICKET_TEST_DATABASE_URL: %v", err)
	}
	if h := u.Hostname(); h != "localhost" && h != "127.0.0.1" && h != "::1" {
		t.Fatalf("CRICKET_TEST_DATABASE_URL must point at this machine, not %q", h)
	}
	if !strings.HasSuffix(strings.TrimPrefix(u.Path, "/"), "_test") {
		t.Fatalf("CRICKET_TEST_DATABASE_URL must name a database ending in _test")
	}
	ctx := context.Background()
	dbOnce.Do(func() {
		if dbStore, dbErr = store.Connect(ctx, raw); dbErr != nil {
			return
		}
		migs, _ := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
		sort.Strings(migs)
		for _, mig := range migs {
			if dbErr = dbStore.Migrate(ctx, mig); dbErr != nil {
				return
			}
		}
		dbErr = dbStore.Seed(ctx)
	})
	if dbErr != nil {
		t.Fatalf("test database: %v", dbErr)
	}
	return New(dbStore, nil, nil, "test-secret")
}

type reply struct {
	Status       int
	Body         string
	Token        string `json:"token"`
	RecoveryCode string `json:"recoveryCode"`
	HasCode      *bool  `json:"hasRecoveryCode"`
}

func send(t *testing.T, s *Server, method, path, token string, body any) reply {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	out := reply{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	out.Status, out.Body = w.Code, w.Body.String()
	return out
}

type fields = map[string]string

func want(t *testing.T, what string, r reply, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("%s: got %d (%s), want %d", what, r.Status, strings.TrimSpace(r.Body), status)
	}
}

func signUp(t *testing.T, s *Server) (name string, r reply) {
	t.Helper()
	name = "t_" + uuid.NewString()[:12]
	r = send(t, s, "POST", "/auth/register", "", fields{"username": name, "password": "first-pass"})
	want(t, "sign up", r, 201)
	return name, r
}

func signIn(t *testing.T, s *Server, name, pass string) reply {
	t.Helper()
	return send(t, s, "POST", "/auth/login", "", fields{"username": name, "password": pass})
}

var codeShape = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}(-[A-HJ-NP-Z2-9]{4}){3}$`)

func TestSignUpGivesARecoveryCode(t *testing.T) {
	s := testServer(t)
	name, r := signUp(t, s)
	if !codeShape.MatchString(r.RecoveryCode) {
		t.Fatalf("recovery code %q has the wrong shape", r.RecoveryCode)
	}
	if _, other := signUp(t, s); other.RecoveryCode == r.RecoveryCode {
		t.Fatal("two players got the same code")
	}
	// Only a scrambled copy is kept.
	var row string
	if err := s.Store.Pool.QueryRow(context.Background(), `SELECT row_to_json(u)::text FROM users u WHERE username=$1`, name).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, r.RecoveryCode) || strings.Contains(row, strings.ReplaceAll(r.RecoveryCode, "-", "")) {
		t.Fatal("the code is stored in plain sight")
	}
}

func TestRecoverSetsANewPassword(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)

	r := send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": "second-pass"})
	want(t, "recover", r, 200)
	want(t, "the new sign-in", send(t, s, "GET", "/me", r.Token, nil), 200)
	want(t, "a device signed in before", send(t, s, "GET", "/me", up.Token, nil), 401)
	want(t, "the old password", signIn(t, s, name, "first-pass"), 401)
	want(t, "the new password", signIn(t, s, name, "second-pass"), 200)

	if !codeShape.MatchString(r.RecoveryCode) || r.RecoveryCode == up.RecoveryCode {
		t.Fatalf("recovering gave the code %q, want a fresh one", r.RecoveryCode)
	}
	want(t, "the used code", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": "third-pass"}), 401)
	want(t, "the fresh code", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": r.RecoveryCode, "password": "third-pass"}), 200)
}

func TestRecoverForgivesHowTheCodeIsTyped(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	typed := "  " + strings.ToLower(strings.ReplaceAll(up.RecoveryCode, "-", " ")) + " "
	want(t, "recover", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": typed, "password": "second-pass"}), 200)
}

func TestRecoverRefuses(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	_, other := signUp(t, s)
	noCode, _ := signUp(t, s)
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET recovery_hash=NULL WHERE username=$1`, noCode); err != nil {
		t.Fatal(err)
	}

	unknown := send(t, s, "POST", "/auth/recover", "", fields{"username": "t_nobody_" + uuid.NewString(), "code": up.RecoveryCode, "password": "second-pass"})
	want(t, "an unknown player", unknown, 401)
	for what, body := range map[string]fields{
		"another player's code":    {"username": name, "code": other.RecoveryCode, "password": "second-pass"},
		"no code typed":            {"username": name, "code": "", "password": "second-pass"},
		"a player without a code":  {"username": noCode, "code": up.RecoveryCode, "password": "second-pass"},
		"nothing for no code held": {"username": noCode, "code": "", "password": "second-pass"},
	} {
		r := send(t, s, "POST", "/auth/recover", "", body)
		want(t, what, r, 401)
		if r.Body != unknown.Body {
			t.Fatalf("%s says %q but an unknown player gets %q", what, r.Body, unknown.Body)
		}
	}
	for what, pass := range map[string]string{"a short password": "abc", "a password over 72 bytes": strings.Repeat("x", 73)} {
		want(t, what, send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": pass}), 400)
	}
	want(t, "the old password after refusals", signIn(t, s, name, "first-pass"), 200)
	want(t, "the code after refusals", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": "second-pass"}), 200)
}

func TestRecoveryCodeWorksOnceAtTheSameMoment(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	var wg sync.WaitGroup
	got := make([]int, 6)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": "second-pass"}).Status
		}()
	}
	wg.Wait()
	ok := 0
	for _, st := range got {
		if st == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("one code worked %d times: %v", ok, got)
	}
}

func TestChangePassword(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	// 403, because the site signs you out on a 401.
	want(t, "a wrong current password", send(t, s, "POST", "/me/password", up.Token, fields{"current": "nope", "password": "second-pass"}), 403)
	want(t, "a short new password", send(t, s, "POST", "/me/password", up.Token, fields{"current": "first-pass", "password": "abc"}), 400)
	want(t, "signed out", send(t, s, "POST", "/me/password", "", fields{"current": "first-pass", "password": "second-pass"}), 401)

	r := send(t, s, "POST", "/me/password", up.Token, fields{"current": "first-pass", "password": "second-pass"})
	want(t, "change", r, 200)
	want(t, "this device", send(t, s, "GET", "/me", r.Token, nil), 200)
	want(t, "another device", send(t, s, "GET", "/me", up.Token, nil), 401)
	want(t, "the old password", signIn(t, s, name, "first-pass"), 401)
	in := signIn(t, s, name, "second-pass")
	want(t, "the new password", in, 200)
	want(t, "signing in afterwards", send(t, s, "GET", "/me", in.Token, nil), 200)
	want(t, "the saved code", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": up.RecoveryCode, "password": "third-pass"}), 200)
}

func TestNewRecoveryCode(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET recovery_hash=NULL WHERE username=$1`, name); err != nil {
		t.Fatal(err)
	}
	if me := send(t, s, "GET", "/me", up.Token, nil); me.HasCode == nil || *me.HasCode {
		t.Fatalf("/me doesn't say a code is missing: %s", me.Body)
	}
	want(t, "a wrong password", send(t, s, "POST", "/me/recovery-code", up.Token, fields{"password": "nope"}), 403)
	first := send(t, s, "POST", "/me/recovery-code", up.Token, fields{"password": "first-pass"})
	want(t, "a first code", first, 200)
	if me := send(t, s, "GET", "/me", up.Token, nil); me.HasCode == nil || !*me.HasCode {
		t.Fatalf("/me doesn't say a code is saved: %s", me.Body)
	}
	second := send(t, s, "POST", "/me/recovery-code", up.Token, fields{"password": "first-pass"})
	want(t, "a replacement", second, 200)
	want(t, "the replaced code", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": first.RecoveryCode, "password": "second-pass"}), 401)
	want(t, "the replacement", send(t, s, "POST", "/auth/recover", "", fields{"username": name, "code": second.RecoveryCode, "password": "second-pass"}), 200)
}

// Sign-ins made before this release carry no version. They must keep working,
// until the password changes.
func TestOlderSignInsKeepWorking(t *testing.T) {
	s := testServer(t)
	name, up := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": u.ID.String(), "exp": time.Now().Add(time.Hour).Unix()}).SignedString(s.Secret)
	want(t, "an older sign-in", send(t, s, "GET", "/me", old, nil), 200)
	want(t, "change", send(t, s, "POST", "/me/password", up.Token, fields{"current": "first-pass", "password": "second-pass"}), 200)
	want(t, "an older sign-in after a change", send(t, s, "GET", "/me", old, nil), 401)
}

// Nobody else should learn whether a player has saved a code.
func TestProfilesDontMentionRecovery(t *testing.T) {
	s := testServer(t)
	name, _ := signUp(t, s)
	_, viewer := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	r := send(t, s, "GET", "/users/"+u.ID.String(), viewer.Token, nil)
	want(t, "profile", r, 200)
	if strings.Contains(strings.ToLower(r.Body), "recovery") {
		t.Fatalf("a public profile mentions recovery: %s", r.Body)
	}
}
