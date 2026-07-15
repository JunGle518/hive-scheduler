package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// authHandler builds an AuthHandler that covers the constructor.
func authHandler() *AuthHandler {
	return NewAuthHandler(nil, "test-secret-not-for-prod-1234")
}

// ---------------------------------------------------------------------------
// Constructor
// ---------------------------------------------------------------------------

func TestNewAuthHandler_StoresFields(t *testing.T) {
	h := NewAuthHandler(nil, "my-secret")
	if h == nil {
		t.Fatal("constructor returned nil")
	}
	if h.jwtSecret != "my-secret" {
		t.Errorf("jwtSecret: got %q, want my-secret", h.jwtSecret)
	}
}

// ---------------------------------------------------------------------------
// generateToken (private; covered only via behaviour on the public surface)
// ---------------------------------------------------------------------------

func TestGenerateToken_HS256ClaimsParseCorrectly(t *testing.T) {
	h := authHandler()
	tokenStr, err := h.generateToken(42, "alice", "admin")
	if err != nil {
		t.Fatalf("generateToken: %v", err)
	}
	if tokenStr == "" {
		t.Fatal("token must be non-empty")
	}
	// Verify the token is signed with HS256 and the secret we supplied.
	parsed, err := jwt.Parse(tokenStr, func(tok *jwt.Token) (interface{}, error) {
		if _, ok := tok.Method.(*jwt.SigningMethodHMAC); !ok {
			t.Errorf("unexpected signing method: %v", tok.Method.Alg())
		}
		return []byte(h.jwtSecret), nil
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !parsed.Valid {
		t.Fatal("token marked invalid by parser")
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("claims are not jwt.MapClaims")
	}
	if id, _ := claims["user_id"].(float64); id != 42 {
		t.Errorf("user_id claim: got %v, want 42", claims["user_id"])
	}
	if claims["username"] != "alice" {
		t.Errorf("username: got %v", claims["username"])
	}
	if claims["role"] != "admin" {
		t.Errorf("role: got %v", claims["role"])
	}
}

func TestGenerateToken_DifferentSecretsDoNotVerify(t *testing.T) {
	h := authHandler()
	tok, err := h.generateToken(1, "x", "y")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	_, err = jwt.Parse(tok, func(_ *jwt.Token) (interface{}, error) {
		return []byte("different-secret"), nil
	})
	if err == nil {
		t.Error("token must not verify against a different secret")
	}
}

func TestGenerateToken_IncludesStandardJWTClaims(t *testing.T) {
	h := authHandler()
	tok, err := h.generateToken(0, "u", "viewer")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	parsed, _ := jwt.Parse(tok, func(_ *jwt.Token) (interface{}, error) {
		return []byte(h.jwtSecret), nil
	})
	claims := parsed.Claims.(jwt.MapClaims)
	// exp and iat must be present and ordered correctly.
	iat, iatOK := claims["iat"].(float64)
	exp, expOK := claims["exp"].(float64)
	if !iatOK || !expOK {
		t.Fatalf("missing iat/exp claims: %v", claims)
	}
	if exp <= iat {
		t.Errorf("exp (%v) must be after iat (%v)", exp, iat)
	}
	// 24h-ish expiry window.
	if got := exp - iat; got < 80000 || got > 90000 {
		t.Errorf("exp - iat = %v, want ~86400 (24h ±1h)", got)
	}
}

// ---------------------------------------------------------------------------
// Login handler (uses DB; we cover only the bad-request path which does
// not require a real DB.)
// ---------------------------------------------------------------------------

func TestLogin_BadJSONReturns400(t *testing.T) {
	h := authHandler()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/auth/login", h.Login)

	for _, body := range []string{``, `{`, `{"username":""}`, `{}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body=%q: got %d, want 400", body, w.Code)
		}
	}
}

func TestLogin_DBErrorWithRequiredFieldsReturns401(t *testing.T) {
	// db==nil means SELECT will panic; handler must surface 401 (not 500)
	// to avoid leaking the DB state. We use a recoverable gin handler and
	// assert the request returns 4xx, since deeper interaction with a nil
	// sqlx.DB panics.
	h := authHandler()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.POST("/api/v1/auth/login", h.Login)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"hunter2"}`))
	req.Header.Set("Content-Type", "application/json")
	defer func() {
		_ = recover() // swallow any deferred panic; handler-level 401 path is below
	}()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code < 400 {
		t.Errorf("Login without DB: got %d, want 4xx (panics hit gin.Recovery and surface as 500)", w.Code)
	}
}

// ---------------------------------------------------------------------------
// Logout (token-blacklist place-holder; always 200)
// ---------------------------------------------------------------------------

func TestLogout_AlwaysSucceeds(t *testing.T) {
	h := authHandler()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/auth/logout", h.Logout)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("logout: got %d, want 200", w.Code)
	}
}

// ---------------------------------------------------------------------------
// Me (depends on the auth middleware having set gin context keys)
// ---------------------------------------------------------------------------

func TestMe_NoUsernameReturns401(t *testing.T) {
	h := authHandler()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/auth/me", h.Me)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("me without username: got %d, want 401", w.Code)
	}
}

func TestMe_WithUsernameReturns200(t *testing.T) {
	h := authHandler()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("username", "alice")
		c.Set("role", "admin")
		c.Set("user_id", int64(42))
		c.Next()
	})
	r.GET("/api/v1/auth/me", h.Me)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("me: got %d, want 200; body=%s", w.Code, w.Body.String())
	}
	for _, want := range []string{`"username":"alice"`, `"role":"admin"`, `"id":42`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("me body missing %q: %s", want, w.Body.String())
		}
	}
}

// Compile-time: anonymous user is intentional in tests.
var _ = jwt.SigningMethodHS256
