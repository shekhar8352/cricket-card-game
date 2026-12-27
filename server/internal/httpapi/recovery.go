package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// Players have no email on file, so a recovery code is how they get back in
// after forgetting their password. It is shown once and works once.

// codeLetters leaves out I, O, 0 and 1, which are easy to mix up. There are
// exactly 32, so each random byte picks one evenly.
const codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// newRecoveryCode returns a code to show the player, like ABCD-EFGH-JKLM-NPQR,
// and the hash to keep. At 80 random bits it can't be guessed, so a plain
// SHA-256 is enough.
func newRecoveryCode() (code, hash string) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // a predictable code would be worse than a failed request
	}
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeLetters[x%32])
	}
	code = sb.String()
	return code, hashRecoveryCode(code)
}

// hashRecoveryCode ignores case, spaces and dashes, so a code can be typed
// any way.
func hashRecoveryCode(code string) string {
	code = strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, strings.ToUpper(code))
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// newPasswordHash checks a new password and scrambles it. When it can't, it
// has already answered the request.
func newPasswordHash(w http.ResponseWriter, password string) (string, bool) {
	if len(password) < 4 {
		http.Error(w, "Use at least 4 characters for the new password.", 400)
		return "", false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		http.Error(w, "That password is too long.", 400)
		return "", false
	} else if err != nil {
		http.Error(w, "server error", 500)
		return "", false
	}
	return string(hash), true
}

// recover sets a new password for a player who has their recovery code, signs
// them in and gives them a fresh code. Every refusal reads the same, so it
// can't be used to find out who plays or who has a code.
func (s *Server) recover(w http.ResponseWriter, r *http.Request) {
	const refused = "That username and recovery code don't match."
	var body struct {
		Username string `json:"username"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	u, err := s.Store.UserByName(r.Context(), body.Username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "server error", 500)
		return
	}
	given := hashRecoveryCode(body.Code)
	if err != nil || u.RecoveryHash == nil || subtle.ConstantTimeCompare([]byte(given), []byte(*u.RecoveryHash)) != 1 {
		http.Error(w, refused, 401)
		return
	}
	hash, ok := newPasswordHash(w, body.Password)
	if !ok {
		return
	}
	code, codeHash := newRecoveryCode()
	u, err = s.Store.RecoverPassword(r.Context(), u.ID, given, hash, codeHash)
	if errors.Is(err, pgx.ErrNoRows) { // the code was used a moment ago
		http.Error(w, refused, 401)
		return
	} else if err != nil {
		http.Error(w, "server error", 500)
		return
	}
	tok, _ := s.token(u)
	writeJSON(w, 200, map[string]any{"token": tok, "user": publicUser(u), "recoveryCode": code})
}

// changePassword needs the current password. Every other device is signed
// out; this one carries on with the token in the reply.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	if !currentPassword(w, u.PasswordHash, body.Current) {
		return
	}
	hash, ok := newPasswordHash(w, body.Password)
	if !ok {
		return
	}
	u, err := s.Store.ChangePassword(r.Context(), u.ID, u.PasswordHash, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Your password was just changed somewhere else. Sign in again.", 409)
		return
	} else if err != nil {
		http.Error(w, "server error", 500)
		return
	}
	tok, _ := s.token(u)
	writeJSON(w, 200, map[string]any{"token": tok})
}

// createRecoveryCode replaces the player's recovery code. It needs their
// password, so nobody holding their unlocked phone can take the account.
func (s *Server) createRecoveryCode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	if !currentPassword(w, u.PasswordHash, body.Password) {
		return
	}
	code, hash := newRecoveryCode()
	if err := s.Store.SetRecoveryHash(r.Context(), u.ID, hash); err != nil {
		http.Error(w, "server error", 500)
		return
	}
	writeJSON(w, 200, map[string]any{"recoveryCode": code})
}

// firstRecoveryCode gives a new player their code. Signing up still works if
// that fails: the code is empty and the site asks them to make one.
func (s *Server) firstRecoveryCode(r *http.Request, u store.User) string {
	code, hash := newRecoveryCode()
	if err := s.Store.SetRecoveryHash(r.Context(), u.ID, hash); err != nil {
		log.Printf("recovery code for a new player: %v", err)
		return ""
	}
	return code
}

// currentPassword answers 403 when the password is wrong, since the site takes
// a 401 to mean the sign-in has ended.
func currentPassword(w http.ResponseWriter, hash, given string) bool {
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(given)) != nil {
		http.Error(w, "That isn't your current password.", 403)
		return false
	}
	return true
}
