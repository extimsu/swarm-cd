package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/m-adawi/swarm-cd/util"
	"golang.org/x/crypto/bcrypt"
)

const (
	authFileName      = ".swarm-cd-auth.json"
	sessionCookie     = "swarmcd_session"
	sessionTTL        = 24 * time.Hour
	generatedUsername = "admin"
)

// authFile keeps the session key, and the generated admin password hash when
// no users are configured, under repos_path.
type authFile struct {
	SessionKey        []byte
	AdminPasswordHash string `json:",omitempty"`
}

var (
	users      map[string]util.UserConfig
	sessionKey []byte
	// a bcrypt hash compared against for unknown users, so they take as long as known ones
	dummyHash []byte
	// ponytail: one global lock and a fixed delay throttle password guessing to
	// about one wrong guess a second; add per-IP lockout if the UI faces the internet
	loginLock    sync.Mutex
	failureDelay = time.Second
)

// setupAuth loads users from the configuration, or generates an admin user
// when none are configured.
func setupAuth(cfg *util.Config) error {
	file := path.Join(cfg.ReposPath, authFileName)
	var stored authFile
	data, err := os.ReadFile(file)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &stored); err != nil {
			return fmt.Errorf("could not parse %s: %w", file, err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("could not read %s: %w", file, err)
	}

	changed := false
	if len(stored.SessionKey) == 0 {
		stored.SessionKey = randomBytes(32)
		changed = true
	}

	users = map[string]util.UserConfig{}
	for name, user := range cfg.Users {
		users[name] = *user
	}
	if len(users) == 0 {
		if stored.AdminPasswordHash == "" {
			password := base64.RawURLEncoding.EncodeToString(randomBytes(16))
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			stored.AdminPasswordHash = string(hash)
			changed = true
			util.Logger.Warn("no users configured, generated an admin user; set users in config.yaml to replace it",
				"username", generatedUsername, "password", password)
		}
		users[generatedUsername] = util.UserConfig{PasswordHash: stored.AdminPasswordHash, Role: util.RoleAdmin}
	}

	if changed {
		data, err := json.Marshal(stored) //nolint:gosec // persisting the session key is the point; the file is 0600
		if err == nil {
			err = os.MkdirAll(cfg.ReposPath, 0o750)
		}
		if err == nil {
			err = os.WriteFile(file, data, 0o600)
		}
		if err != nil {
			return fmt.Errorf("could not write %s: %w", file, err)
		}
	}

	sessionKey = stored.SessionKey
	dummyHash, err = bcrypt.GenerateFromPassword(randomBytes(16), bcrypt.DefaultCost)
	return err
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails, see crypto/rand
	return b
}

// checkPassword returns the user's role if the password is right.
func checkPassword(username, password string) (string, bool) {
	loginLock.Lock()
	defer loginLock.Unlock()
	user, found := users[username]
	hash := []byte(user.PasswordHash)
	if !found {
		hash = dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || !found {
		time.Sleep(failureDelay)
		return "", false
	}
	return user.Role, true
}

// sessionSignature binds a session to the user's password hash, so changing
// the password ends existing sessions.
func sessionSignature(username, expiry string) []byte {
	mac := hmac.New(sha256.New, sessionKey)
	mac.Write([]byte(username + "|" + expiry + "|" + users[username].PasswordHash))
	return mac.Sum(nil)
}

func newSession(username string) string {
	encoded := base64.RawURLEncoding.EncodeToString([]byte(username))
	expiry := strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10)
	signature := base64.RawURLEncoding.EncodeToString(sessionSignature(username, expiry))
	return encoded + "." + expiry + "." + signature
}

// sessionUser returns the user a session cookie belongs to.
func sessionUser(value string) (string, bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return "", false
	}
	username, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, sessionSignature(string(username), parts[1])) {
		return "", false
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > expiry {
		return "", false
	}
	if _, ok := users[string(username)]; !ok {
		return "", false
	}
	return string(username), true
}

// setSessionCookie marks the cookie Secure when the request came over HTTPS.
// Always setting it would make login impossible on plain-HTTP setups.
func setSessionCookie(c *gin.Context, value string, maxAge int) {
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure is set per request, see above
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// authenticate accepts a session cookie or HTTP basic authentication.
func authenticate(c *gin.Context) {
	username, ok := "", false
	if cookie, err := c.Cookie(sessionCookie); err == nil {
		username, ok = sessionUser(cookie)
	}
	if !ok {
		if user, password, hasBasic := c.Request.BasicAuth(); hasBasic {
			_, ok = checkPassword(user, password)
			username = user
		}
	}
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	c.Set("user", username)
	c.Set("role", users[username].Role)
}

func requireAdmin(c *gin.Context) {
	if c.GetString("role") != util.RoleAdmin {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "admin role required"})
	}
}

// requireJSON blocks cross-site form posts: a browser only sends a JSON
// content type cross-site after a CORS preflight, which this server never allows.
func requireJSON(c *gin.Context) {
	if !strings.HasPrefix(c.ContentType(), "application/json") {
		c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{"error": "Content-Type must be application/json"})
	}
}

func login(c *gin.Context) {
	var credentials struct{ Username, Password string }
	if err := c.ShouldBindJSON(&credentials); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	role, ok := checkPassword(credentials.Username, credentials.Password)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid username or password"})
		return
	}
	setSessionCookie(c, newSession(credentials.Username), int(sessionTTL.Seconds()))
	c.JSON(http.StatusOK, gin.H{"Username": credentials.Username, "Role": role})
}

func logout(c *gin.Context) {
	setSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

func me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"Username": c.GetString("user"), "Role": c.GetString("role")})
}
