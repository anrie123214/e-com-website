package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"

	adminpkg "e-com-website/internal/admin"
)

type loginPageData struct {
	Email  string
	Error  string
	Notice string
	Next   string
	Create createAccountPageData
}

type createAccountPageData struct {
	FullName string
	Email    string
	Error    string
}

type authenticatedUser = adminpkg.User

type app struct {
	db           *sql.DB
	tmpl         *template.Template
	cookieSecure bool
}

const (
	sessionDuration  = 24 * time.Hour
	sessionIdleLimit = 30 * time.Minute
)

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return fmt.Errorf("invalid %s entry on line %d", path, lineNumber)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			if value[0] == '"' {
				value, err = strconv.Unquote(value)
				if err != nil {
					return fmt.Errorf("parse %s entry on line %d: %w", path, lineNumber, err)
				}
			} else {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("set %s: %w", key, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func openDatabase() (*sql.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
			getEnv("DB_HOST", "localhost"),
			getEnv("DB_PORT", "5432"),
			getEnv("DB_USER", "postgres"),
			os.Getenv("DB_PASSWORD"),
			getEnv("DB_NAME", "ecom"),
			getEnv("DB_SSLMODE", "disable"),
		)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// Keep the pool bounded so the application does not exhaust PostgreSQL
	// connections as request concurrency grows.
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return db, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		data := loginPageData{Next: safeNextPath(r.URL.Query().Get("next"))}
		if r.URL.Query().Get("created") == "1" {
			data.Notice = "Your account is ready. Log in to continue."
		}
		a.renderLogin(w, data)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		a.renderLogin(w, loginPageData{Error: "Please enter a valid email and password."})
		return
	}
	email := strings.TrimSpace(strings.ToLower(r.FormValue("email")))
	password := r.FormValue("password")
	data := loginPageData{Email: email, Next: safeNextPath(r.FormValue("next"))}
	if email == "" || password == "" {
		data.Error = "Please enter your email and password."
		a.renderLogin(w, data)
		return
	}

	var userID int64
	var passwordHash string
	err := a.db.QueryRowContext(r.Context(), `
		SELECT id, password_hash
		FROM users
		WHERE LOWER(email) = $1 AND is_active = TRUE`, email).Scan(&userID, &passwordHash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		data.Error = "That email or password is incorrect."
		a.renderLogin(w, data)
		return
	}

	token, err := newSessionToken()
	if err != nil {
		log.Printf("create session token: %v", err)
		http.Error(w, "unable to sign in", http.StatusInternalServerError)
		return
	}
	_, err = a.db.ExecContext(r.Context(), `
		INSERT INTO sessions (user_id, token_hash, expires_at, last_seen_at, ip_address, user_agent)
		VALUES ($1, $2, NOW() + ($3 * interval '1 second'), NOW(), NULLIF($4, '')::inet, $5)`,
		userID, hashToken(token), int64(sessionDuration/time.Second), clientIP(r), r.UserAgent())
	if err != nil {
		log.Printf("store session: %v", err)
		http.Error(w, "unable to sign in", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "luma_session",
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(sessionDuration),
		HttpOnly: true,
		Secure:   a.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, data.Next, http.StatusSeeOther)
}

func (a *app) register(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/login#create-account", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		a.renderLoginWithStatus(w, loginPageData{
			Next: safeNextPath(r.FormValue("next")),
			Create: createAccountPageData{
				Error: "Please enter your account details again.",
			},
		}, http.StatusBadRequest)
		return
	}

	data := loginPageData{
		Next: safeNextPath(r.FormValue("next")),
		Create: createAccountPageData{
			FullName: strings.TrimSpace(r.FormValue("full_name")),
			Email:    strings.TrimSpace(strings.ToLower(r.FormValue("email"))),
		},
	}
	password := r.FormValue("password")
	passwordConfirmation := r.FormValue("password_confirmation")

	if !validFullName(data.Create.FullName) {
		data.Create.Error = "Your name must be at least 7 characters and use only letters, spaces, hyphens, or apostrophes."
	} else if !validEmail(data.Create.Email) {
		data.Create.Error = "Please enter a valid email address."
	} else if passwordError := validatePassword(password, passwordConfirmation); passwordError != "" {
		data.Create.Error = passwordError
	}
	if data.Create.Error != "" {
		a.renderLoginWithStatus(w, data, http.StatusBadRequest)
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("hash account password: %v", err)
		http.Error(w, "unable to create account", http.StatusInternalServerError)
		return
	}

	_, err = a.db.ExecContext(r.Context(), `
		INSERT INTO users (email, password_hash, full_name)
		VALUES ($1, $2, $3)`, data.Create.Email, string(passwordHash), data.Create.FullName)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			data.Create.Error = "An account with that email already exists."
			a.renderLoginWithStatus(w, data, http.StatusConflict)
			return
		}
		log.Printf("create account: %v", err)
		http.Error(w, "unable to create account", http.StatusInternalServerError)
		return
	}

	redirect := "/login?created=1&next=" + url.QueryEscape(data.Next) + "#login"
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

func isHTMXRequest(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func validFullName(value string) bool {
	if value == "" || utf8.RuneCountInString(value) <= 6 || utf8.RuneCountInString(value) > 150 {
		return false
	}

	hasLetter := false
	for _, character := range value {
		switch {
		case unicode.IsLetter(character):
			hasLetter = true
		case unicode.IsMark(character), character == ' ', character == '-', character == '\'', character == '’':
		default:
			return false
		}
	}
	return hasLetter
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
	return !strings.HasPrefix(parts[1], ".") && !strings.HasSuffix(parts[1], ".") &&
		!strings.Contains(parts[1], "..")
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

func (a *app) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := a.currentUser(w, r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *app) requireShopper(next http.HandlerFunc) http.Handler {
	return a.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := r.Context().Value(userContextKey{}).(authenticatedUser)
		if user.IsAdmin {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "/account", http.StatusSeeOther)
			} else {
				http.Error(w, "Admin accounts cannot shop.", http.StatusForbidden)
			}
			return
		}
		next(w, r)
	}))
}

func (a *app) requireAdmin(next http.Handler) http.Handler {
	return a.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		var isAdmin bool
		err := a.db.QueryRowContext(r.Context(), `
			SELECT EXISTS (
				SELECT 1
				FROM user_roles ur
				JOIN roles role ON role.id = ur.role_id
				WHERE ur.user_id = $1 AND role.name = 'ADMIN'
			)`, user.ID).Scan(&isAdmin)
		if err != nil {
			log.Printf("check admin role: %v", err)
			http.Error(w, "unable to verify administrator access", http.StatusInternalServerError)
			return
		}
		if !isAdmin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	}))
}

type userContextKey = adminpkg.UserContextKey

func (a *app) currentUser(w http.ResponseWriter, r *http.Request) (authenticatedUser, bool) {
	cookie, err := r.Cookie("luma_session")
	if err != nil || cookie.Value == "" {
		return authenticatedUser{}, false
	}

	var user authenticatedUser
	var lastSeenAt sql.NullTime
	err = a.db.QueryRowContext(r.Context(), `
		SELECT u.id, u.email, u.full_name, s.last_seen_at,
		       EXISTS (
			       SELECT 1
			       FROM user_roles ur
			       JOIN roles role ON role.id = ur.role_id
			       WHERE ur.user_id = u.id AND role.name = 'ADMIN'
		       )
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > NOW()
		  AND u.is_active = TRUE`, hashToken(cookie.Value)).Scan(&user.ID, &user.Email, &user.FullName, &lastSeenAt, &user.IsAdmin)
	if err != nil {
		if err == sql.ErrNoRows {
			a.clearSessionCookie(w)
		}
		return authenticatedUser{}, false
	}

	if !lastSeenAt.Valid || time.Now().After(lastSeenAt.Time.Add(sessionIdleLimit)) {
		_, _ = a.db.ExecContext(r.Context(), `UPDATE sessions SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`, hashToken(cookie.Value))
		a.clearSessionCookie(w)
		return authenticatedUser{}, false
	}

	_, _ = a.db.ExecContext(r.Context(), `UPDATE sessions SET last_seen_at = NOW() WHERE token_hash = $1`, hashToken(cookie.Value))
	return user, true
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if cookie, err := r.Cookie("luma_session"); err == nil {
		_, _ = a.db.ExecContext(r.Context(), `UPDATE sessions SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`, hashToken(cookie.Value))
	}
	a.clearSessionCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "luma_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *app) renderLogin(w http.ResponseWriter, data loginPageData) {
	status := http.StatusOK
	if data.Error != "" {
		status = http.StatusUnauthorized
	}
	a.renderLoginWithStatus(w, data, status)
}

func (a *app) renderLoginWithStatus(w http.ResponseWriter, data loginPageData, status int) {
	w.WriteHeader(status)
	if err := a.tmpl.ExecuteTemplate(w, "login.html", data); err != nil {
		log.Printf("render login page: %v", err)
	}
}

func safeNextPath(value string) string {
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && !strings.ContainsAny(value, "\r\n") {
		return value
	}
	return "/account"
}

func newSessionToken() (string, error) {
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

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
