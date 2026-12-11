package feishu

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fake(t *testing.T, tokenCode int, appCode int, creator string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tenant_access_token/internal"):
			if tokenCode != 0 {
				w.Write([]byte(`{"code":10003,"msg":"invalid param"}`))
				return
			}
			w.Write([]byte(`{"code":0,"tenant_access_token":"t-1"}`))
		case strings.Contains(r.URL.Path, "/applications/"):
			if r.Header.Get("Authorization") != "Bearer t-1" {
				t.Errorf("没带 tenant token：%q", r.Header.Get("Authorization"))
			}
			if appCode != 0 {
				w.Write([]byte(`{"code":99991663,"msg":"no permission"}`))
				return
			}
			w.Write([]byte(`{"code":0,"data":{"app":{"app_name":"验收应用","creator_id":"` + creator + `"}}}`))
		default:
			t.Errorf("意外的请求：%s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL)
}

// 成功路径：拿到 creator_id 与应用名。
func TestAppOwnerSuccess(t *testing.T) {
	c := fake(t, 0, 0, "ou_real_owner")
	id, name, err := c.AppOwner("cli_1", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if id != "ou_real_owner" || name != "验收应用" {
		t.Fatalf("拿到 %q / %q", id, name)
	}
}

// 飞书拒绝时必须把原话带回来 —— 调用方要能用它说清"取不到"。
func TestAppOwnerSurfacesFeishuMessage(t *testing.T) {
	c := fake(t, 10003, 0, "")
	if _, _, err := c.AppOwner("cli_1", "bad"); err == nil || !strings.Contains(err.Error(), "invalid param") {
		t.Fatalf("该带回飞书原话，拿到 %v", err)
	}
	c2 := fake(t, 0, 99991663, "")
	if _, _, err := c2.AppOwner("cli_1", "s"); err == nil || !strings.Contains(err.Error(), "no permission") {
		t.Fatalf("应用信息被拒也该带回原话，拿到 %v", err)
	}
}

// 缺凭据不猜、不发请求。
func TestAppOwnerRequiresCredentials(t *testing.T) {
	c := New("")
	if _, _, err := c.AppOwner("", "s"); err == nil {
		t.Fatal("缺 app_id 该报错")
	}
	if _, _, err := c.AppOwner("cli", ""); err == nil {
		t.Fatal("缺 secret 该报错")
	}
}
