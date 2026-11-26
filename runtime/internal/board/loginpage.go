package board

// 登录页 / 注册页 / 飞书授权回调页。
//
// 为什么是**服务端直出的一个 HTML**，不进 SPA：未登录时 SPA 拿不到任何数据，
// 强行让它先跑一遍"读投影"的流程只会卡在 loading 上。登录是入口，不是应用内的一页。
//
// 三件东西在这一个文件里：页面（内联模板）、飞书回调、以及"未配置"时的如实说明。

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// The account gate also protects the SPA assets. Both pre-login pages therefore
// carry the same small, self-contained shell and respect the board theme choice.
const authHead = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark">
<script>
  try {
    var preference = localStorage.getItem("anc.theme");
    if (preference === "light" || preference === "dark") document.documentElement.dataset.theme = preference;
  } catch (_) {}
</script>
<style>
  :root {
    color-scheme: light; --bg:#f4f3ef; --panel:#fbfbf7; --field:#fffefa; --ink:#242623;
    --muted:#62655f; --line:#d6d6ce; --edge:#b4b6aa; --accent:#a8441e;
    --button-text:#fffaf4; --hover:#8f3718; --error:#a53136; --ok:#286142;
    --ui:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
  }
  :root[data-theme="dark"] {
    color-scheme:dark; --bg:#20221f; --panel:#292b27; --field:#22241f; --ink:#f0efe8;
    --muted:#b3b6ab; --line:#484b43; --edge:#73776c; --accent:#f39664;
    --button-text:#2b1b11; --hover:#ffa97c; --error:#fa9995; --ok:#92caa4;
  }
  @media (prefers-color-scheme:dark) {
    :root:not([data-theme]) {
      color-scheme:dark; --bg:#20221f; --panel:#292b27; --field:#22241f; --ink:#f0efe8;
      --muted:#b3b6ab; --line:#484b43; --edge:#73776c; --accent:#f39664;
      --button-text:#2b1b11; --hover:#ffa97c; --error:#fa9995; --ok:#92caa4;
    }
  }
  * { box-sizing:border-box; }
  body { margin:0; min-height:100vh; min-height:100dvh; display:grid; place-items:center;
    padding:clamp(16px,5vw,64px); font:14px/1.65 var(--ui); -webkit-font-smoothing:antialiased;
    color:var(--ink); background:var(--bg); }
  main { width:min(100%,428px); min-width:0; border:1px solid var(--line); border-radius:6px;
    background:var(--panel); overflow:hidden; }
  .brand { display:flex; align-items:center; gap:11px; padding:18px clamp(20px,5vw,32px);
    background:#222420; color:#fffaf2; }
  .brand svg { width:35px; height:35px; flex:none; }
  .brand b { display:block; font:720 23px/1 var(--ui); letter-spacing:-.045em; }
  .brand small { display:block; margin-top:4px; color:#c9c9bc; font:10px/1.2 var(--ui); letter-spacing:.03em; }
  .content { padding:clamp(22px,6vw,32px); overflow-wrap:anywhere; }
  h1 { margin:0 0 18px; font:680 clamp(23px,4vw,29px)/1.25 var(--ui); letter-spacing:-.035em; }
  .tabs { display:flex; gap:20px; margin:0 0 18px; border-bottom:1px solid var(--line); }
  button,input,.back { font:inherit; }
  button,.back { cursor:pointer; }
  .tabs button { position:relative; padding:0 1px 7px; color:var(--muted); border:0; background:none; }
  .tabs button.on { color:var(--ink); font-weight:650; }
  .tabs button.on::after { content:""; position:absolute; height:3px; inset:auto 0 -1px; background:var(--accent); }
  label { display:block; margin:12px 0 5px; font-size:13px; font-weight:600; }
  input { width:100%; padding:9px 10px; color:var(--ink); border:1px solid var(--edge); border-radius:3px; background:var(--field); }
  :focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
  .go,.feishu,.back { display:inline-flex; min-height:41px; align-items:center; justify-content:center; padding:8px 14px;
    border:1px solid transparent; border-radius:3px; font-weight:620; text-decoration:none; }
  .go,.feishu { width:100%; }
  .go,.back { margin-top:18px; color:var(--button-text); background:var(--accent); }
  .go:hover,.back:hover { background:var(--hover); }
  .feishu { color:var(--ink); background:var(--field); border-color:var(--edge); }
  .feishu:hover { border-color:var(--ink); }
  button:disabled { opacity:.55; cursor:not-allowed; }
  .sep { display:flex; align-items:center; gap:10px; margin:12px 0; color:var(--muted); font-size:12px; }
  .sep::before,.sep::after { content:""; flex:1; height:1px; background:var(--line); }
  .msg,.hint,.notice { margin:12px 0 0; }
  .msg { font-size:13px; color:var(--error); }
  .msg.ok { color:var(--ok); }
  .msg:empty { margin:0; }
  .hint { color:var(--muted); font-size:12px; }
  .notice { white-space:pre-line; }
  @media(max-width:480px) { input { font-size:16px; } }
</style>`

const authFrame = `</head><body><main>
  <header class="brand">
    <svg viewBox="0 0 40 40" aria-hidden="true"><rect width="40" height="40" rx="8" fill="#f18754"/>
      <path fill="#242623" d="m6 29 10.6-19h7.7L13.7 29zm13 0 6.4-11.5L32 29z"/></svg>
    <div><b>ANC</b><small>AI Native Company</small></div>
  </header>
  <div class="content">`

const loginHTML = authHead + `<title>登录 · ANC</title>` + authFrame + `
  <h1 id="form-title">登录工作区</h1>
  <div class="tabs" role="group" aria-label="账号操作">
    <button id="tab-login" class="on" aria-pressed="true" type="button">登录</button>
    <button id="tab-reg" aria-pressed="false" type="button">注册</button>
  </div>
  <div id="form">
    <label for="name">用户名</label><input id="name" autocomplete="username">
    <label for="pw">密码</label><input id="pw" type="password" autocomplete="current-password">
    <button id="go" class="go" type="button">登录</button>
  </div>
  <div class="sep">或</div>
  <button id="fs" class="feishu" type="button">用飞书登录</button>
  <p id="msg" class="msg" aria-live="polite"></p>
  <p class="hint">密码登录使用本机账号。飞书登录需要管理员配置应用和回调地址。</p>
</div></main>
<script>
(function(){
  var mode = "login";
  var tabLogin = document.getElementById("tab-login"), tabReg = document.getElementById("tab-reg");
  var go = document.getElementById("go"), msg = document.getElementById("msg");
  function setMode(m){
    mode = m;
    tabLogin.className = m === "login" ? "on" : "";
    tabReg.className = m === "reg" ? "on" : "";
    tabLogin.setAttribute("aria-pressed", String(m === "login"));
    tabReg.setAttribute("aria-pressed", String(m === "reg"));
    document.getElementById("form-title").textContent = m === "login" ? "登录工作区" : "注册本机账号";
    document.getElementById("pw").autocomplete = m === "login" ? "current-password" : "new-password";
    go.textContent = m === "login" ? "登录" : "创建账号";
    msg.textContent = ""; msg.className = "msg";
  }
  tabLogin.onclick = function(){ setMode("login"); };
  tabReg.onclick = function(){ setMode("reg"); };
  go.onclick = function(){
    var name = document.getElementById("name").value.trim();
    var pw = document.getElementById("pw").value;
    if (!name || !pw) { msg.textContent = "用户名和密码都要填。"; return; }
    go.disabled = true; msg.textContent = "";
    fetch(mode === "login" ? "/api/auth/login" : "/api/auth/register", {
      method: "POST", headers: {"Content-Type": "application/json"},
      body: JSON.stringify({name: name, password: pw})
    }).then(function(r){ return r.json().then(function(b){ return {s:r.status, b:b}; }); })
      .then(function(x){
        go.disabled = false;
        if (x.s === 200 && x.b.ok) { msg.className = "msg ok"; msg.textContent = "好了，正在进入…"; location.href = "/"; return; }
        msg.textContent = (x.b && x.b.error) || ("没成功（HTTP " + x.s + "）");
      }).catch(function(){ go.disabled = false; msg.textContent = "连不上服务——它还在跑吗？"; });
  };
  document.getElementById("fs").onclick = function(){ location.href = "/auth/feishu/start"; };
  fetch("/api/auth/me").then(function(r){ return r.json(); }).then(function(b){
    if (b && b.enabled === false) {
      msg.textContent = "这个看板没开账号（启动时加 ANC_ACCOUNTS=1），不需要登录。";
      document.getElementById("fs").disabled = true;
      go.disabled = true;
    }
  }).catch(function(){});
})();
</script></body></html>`

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, loginHTML)
}

// feishuUser 是我们从飞书那边需要的全部：一个稳定 id + 一个能对得上的人名。
type feishuUser struct {
	OpenID string
	Name   string
}

// handleFeishuCallback 收 code，换 user_access_token，再取用户信息。
//
// 未配置时给一个**能读的页面**，说清缺哪两个环境变量 —— 不是 500，也不是白屏。
func (s *Server) handleFeishuCallback(w http.ResponseWriter, r *http.Request) {
	appID, secret := os.Getenv("ANC_FEISHU_APP_ID"), os.Getenv("ANC_FEISHU_APP_SECRET")
	redirect := os.Getenv("ANC_FEISHU_REDIRECT")
	if appID == "" || secret == "" || redirect == "" {
		s.loginNotice(w, http.StatusNotImplemented, "飞书 SSO 未配置",
			"需要在启动看板前设好三个环境变量：ANC_FEISHU_APP_ID、ANC_FEISHU_APP_SECRET、ANC_FEISHU_REDIRECT。"+
				"回调地址要登记在飞书开放平台的应用里。没配也能用本机密码登录。")
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		s.loginNotice(w, http.StatusBadRequest, "没有拿到授权码", "从飞书回来时没有 code —— 可能授权页被关掉了，重新来一次。")
		return
	}
	u, err := exchangeFeishu(appID, secret, redirect, code)
	if err != nil {
		s.loginNotice(w, http.StatusBadGateway, "飞书那边没换到身份", err.Error())
		return
	}
	// 映射到组织：**不自动建人**。飞书里有、org 里没有 → 拒绝并说清找谁。
	acct, lerr := OpenAccounts(s.Vault).EnsureFeishu(u.OpenID, u.Name)
	if lerr != nil {
		s.loginNotice(w, http.StatusForbidden, "飞书认出了你，但这个组织里没有你",
			lerr.Error()+"\n\n找管理员在 org 的 members/ 里加上你，再登一次。")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: sess.put(acct.Name, acct.Role),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 12 * 3600})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) loginNotice(w http.ResponseWriter, code int, title, detail string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	htmlTitle := html.EscapeString(title)
	_, _ = io.WriteString(w, authHead+"<title>"+htmlTitle+" · ANC</title>"+authFrame+
		"<h1>"+htmlTitle+"</h1>"+`<p class="notice">`+html.EscapeString(detail)+
		`</p><a class="back" href="/login">回到登录</a></div></main></body></html>`)
}

// exchangeFeishu 走飞书 OIDC：code → user_access_token → 用户信息。
// 两个请求都是标准库；失败时把飞书原话带回来（不吞错误，也不猜）。
func exchangeFeishu(appID, secret, redirect, code string) (feishuUser, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type": "authorization_code", "client_id": appID, "client_secret": secret,
		"code": code, "redirect_uri": redirect,
	})
	req, _ := http.NewRequest("POST", "https://open.feishu.cn/open-apis/authen/v2/oauth/token", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	cl := &http.Client{Timeout: 10 * time.Second}
	res, err := cl.Do(req)
	if err != nil {
		return feishuUser{}, fmt.Errorf("连不上飞书：%w", err)
	}
	defer res.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Code        int    `json:"code"`
		Msg         string `json:"error_description"`
	}
	_ = json.NewDecoder(res.Body).Decode(&tok)
	if tok.AccessToken == "" {
		return feishuUser{}, fmt.Errorf("换 token 失败：%s", firstNonEmpty(tok.Msg, "飞书没有返回 access_token"))
	}
	req2, _ := http.NewRequest("GET", "https://open.feishu.cn/open-apis/authen/v1/user_info", nil)
	req2.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	res2, err := cl.Do(req2)
	if err != nil {
		return feishuUser{}, fmt.Errorf("取用户信息失败：%w", err)
	}
	defer res2.Body.Close()
	var info struct {
		Code int `json:"code"`
		Data struct {
			OpenID string `json:"open_id"`
			Name   string `json:"name"`
		} `json:"data"`
	}
	_ = json.NewDecoder(res2.Body).Decode(&info)
	if info.Data.OpenID == "" {
		return feishuUser{}, fmt.Errorf("飞书没给 open_id（code=%d）", info.Code)
	}
	return feishuUser{OpenID: info.Data.OpenID, Name: info.Data.Name}, nil
}

var _ = url.QueryEscape
