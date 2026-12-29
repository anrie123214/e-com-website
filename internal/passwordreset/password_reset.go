package passwordreset

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const passwordResetTokenDuration = 30 * time.Minute

type forgotPasswordPageData struct {
	Email  string
	Error  string
	Notice string
}

type resetPasswordPageData struct {
	Token      string
	Error      string
	Notice     string
	ValidToken bool
}

// PasswordResetHandler owns the demo password reset flow and its HTMX partials.
type PasswordResetHandler struct {
	db   *sql.DB
	tmpl *template.Template
}

func NewPasswordResetHandler(db *sql.DB, tmpl *template.Template) *PasswordResetHandler {
	return &PasswordResetHandler{db: db, tmpl: tmpl}
}

func (h *PasswordResetHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if !isHTMXRequest(r) {
			http.Redirect(w, r, "/login#forgot-password", http.StatusSeeOther)
			return
		}
		h.renderForgotPassword(w, r, forgotPasswordPageData{})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	email := strings.TrimSpace(strings.ToLower(r.FormValue("email")))
	data := forgotPasswordPageData{Email: email}
	if !validEmail(email) {
		data.Error = "Please enter a valid email address."
		h.renderForgotPassword(w, r, data)
		return
	}

	token, found, err := h.createPasswordResetToken(r.Context(), email)
	if err != nil {
		log.Printf("create password reset token: %v", err)
		http.Error(w, "unable to start password reset", http.StatusInternalServerError)
		return
	}
	if !found {
		data.Error = "No active account was found for that email address."
		h.renderForgotPassword(w, r, data)
		return
	}

	h.renderResetPassword(w, r, resetPasswordPageData{
		Token:      token,
		Notice:     "Demo mode: enter a new password below. An email delivery service is not connected.",
		ValidToken: true,
	})
}

func (h *PasswordResetHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if !isHTMXRequest(r) {
			http.Redirect(w, r, "/login#forgot-password", http.StatusSeeOther)
			return
		}
		h.renderResetPassword(w, r, resetPasswordPageData{Token: r.URL.Query().Get("token")})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := strings.TrimSpace(r.FormValue("token"))
	data := resetPasswordPageData{Token: token, ValidToken: token != ""}
	if passwordError := validatePassword(r.FormValue("password"), r.FormValue("password_confirmation")); passwordError != "" {
		data.Error = passwordError
		h.renderResetPassword(w, r, data)
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(r.FormValue("password")), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("hash reset password: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin password reset: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT user_id
		FROM user_auth_tokens
		WHERE token_hash = $1
		  AND purpose = 'PASSWORD_RESET'
		  AND used_at IS NULL
		  AND expires_at > NOW()
		FOR UPDATE`, hashToken(token)).Scan(&userID)
	if err == sql.ErrNoRows {
		data.Error = "This reset link is invalid or has expired."
		data.ValidToken = false
		h.renderResetPassword(w, r, data)
		return
	}
	if err != nil {
		log.Printf("load password reset token: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}

	if _, err := tx.ExecContext(r.Context(), `
		UPDATE users
		SET password_hash = $1, updated_at = NOW()
		WHERE id = $2 AND is_active = TRUE`, string(passwordHash), userID); err != nil {
		log.Printf("update reset password: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE user_auth_tokens
		SET used_at = NOW()
		WHERE token_hash = $1`, hashToken(token)); err != nil {
		log.Printf("consume password reset token: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		log.Printf("revoke sessions after password reset: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit password reset: %v", err)
		http.Error(w, "unable to reset password", http.StatusInternalServerError)
		return
	}

	h.renderResetPassword(w, r, resetPasswordPageData{
		Notice: "Your password has been reset. You can now log in with your new password.",
	})
}

func (h *PasswordResetHandler) createPasswordResetToken(ctx context.Context, email string) (string, bool, error) {
	var userID int64
	err := h.db.QueryRowContext(ctx, `
		SELECT id
		FROM users
		WHERE LOWER(email) = $1 AND is_active = TRUE`, email).Scan(&userID)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	token, err := newResetToken()
	if err != nil {
		return "", false, err
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE user_auth_tokens
		SET used_at = NOW()
		WHERE user_id = $1 AND purpose = 'PASSWORD_RESET' AND used_at IS NULL`, userID); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_auth_tokens (user_id, token_hash, purpose, expires_at)
		VALUES ($1, $2, 'PASSWORD_RESET', NOW() + ($3 * interval '1 second'))`,
		userID, hashToken(token), int64(passwordResetTokenDuration/time.Second)); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return token, true, nil
}

func (h *PasswordResetHandler) renderForgotPassword(w http.ResponseWriter, r *http.Request, data forgotPasswordPageData) {
	if !isHTMXRequest(r) {
		http.Redirect(w, r, "/login#forgot-password", http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusOK)
	if err := h.tmpl.ExecuteTemplate(w, "forgot-password-panel", data); err != nil {
		log.Printf("render forgot password panel: %v", err)
	}
}

func (h *PasswordResetHandler) renderResetPassword(w http.ResponseWriter, r *http.Request, data resetPasswordPageData) {
	if isHTMXRequest(r) {
		w.WriteHeader(http.StatusOK)
		if err := h.tmpl.ExecuteTemplate(w, "reset-password-panel", data); err != nil {
			log.Printf("render reset password panel: %v", err)
		}
		return
	}
	if err := h.tmpl.ExecuteTemplate(w, "reset-password.html", data); err != nil {
		log.Printf("render reset password page: %v", err)
	}
}

func isHTMXRequest(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func validEmail(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > 255 || strings.ContainsAny(value, "\r\n \t") {
		return false
	}
	if strings.Count(value, "@") != 1 {
		return false
	}
	parts := strings.SplitN(value, "@", 2)
	if parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") {
		return false
	}
	return !strings.HasPrefix(parts[1], ".") && !strings.HasSuffix(parts[1], ".") && !strings.Contains(parts[1], "..")
}

func validatePassword(password, confirmation string) string {
	if len([]rune(password)) < 8 {
		return "Your password must be at least 8 characters."
	}
	if len(password) > 72 {
		return "Your password must be 72 bytes or fewer."
	}
	if password != confirmation {
		return "Your passwords do not match."
	}
	return ""
}

func newResetToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
