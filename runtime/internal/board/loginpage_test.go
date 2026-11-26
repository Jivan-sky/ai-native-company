package board

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginScreensBeforeAuthentication(t *testing.T) {
	s := &Server{Accounts: true, Vault: t.TempDir()}
	login := httptest.NewRecorder()
	s.Handler().ServeHTTP(login, httptest.NewRequest("GET", "/login", nil))
	if login.Code != http.StatusOK {
		t.Fatalf("anonymous login page: HTTP %d", login.Code)
	}
	for _, text := range []string{`for="name"`, `for="pw"`, `aria-live="polite"`} {
		if !strings.Contains(login.Body.String(), text) {
			t.Errorf("login controls missing %s", text)
		}
	}

	notice := httptest.NewRecorder()
	s.loginNotice(notice, http.StatusForbidden, "A & B", "请联系 A & B")
	if notice.Code != http.StatusForbidden {
		t.Fatalf("notice status: %d", notice.Code)
	}
	for _, text := range []string{`name="viewport"`, "A &amp; B", `href="/login"`} {
		if !strings.Contains(notice.Body.String(), text) {
			t.Errorf("notice missing %q", text)
		}
	}
}
