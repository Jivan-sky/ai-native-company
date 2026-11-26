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
    color-scheme:light; --bg:#f5f3eb; --panel:#fffdf6; --field:#faf9f1; --ink:#202d26;
    --muted:#60685e; --line:#d7d7c9; --edge:#aab3a1; --accent:#98451f;
    --key:#26392d; --key-ink:#faf7ee; --key-over:#354c3e; --error:#a53136; --ok:#286142;
    --ui:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
  }
  :root[data-theme="dark"] {
    color-scheme:dark; --bg:#17221d; --panel:#202d26; --field:#1b2820; --ink:#f1efe4;
    --muted:#aebdac; --line:#39483e; --edge:#637566; --accent:#f4a475;
    --key:#e8eadc; --key-ink:#24362a; --key-over:#f9f8ed; --error:#fa9995; --ok:#92caa4;
  }
  @media(prefers-color-scheme:dark) {
    :root:not([data-theme]) {
      color-scheme:dark; --bg:#17221d; --panel:#202d26; --field:#1b2820; --ink:#f1efe4;
      --muted:#aebdac; --line:#39483e; --edge:#637566; --accent:#f4a475;
      --key:#e8eadc; --key-ink:#24362a; --key-over:#f9f8ed; --error:#fa9995; --ok:#92caa4;
    }
  }
  * { box-sizing:border-box; }
  body {
    margin:0; min-height:100vh; min-height:100dvh; display:grid; place-items:center; padding:20px;
    color:var(--ink); background-color:var(--bg);
    background-image:radial-gradient(ellipse at 50% 38%,transparent 24%,#6273600c 100%);
    font:14px/1.65 var(--ui); -webkit-font-smoothing:antialiased;
  }
  main {
    display:grid; grid-template-columns:minmax(138px,.46fr) minmax(0,1fr); width:min(100%,620px);
    min-width:0; overflow:hidden; border:1px solid var(--edge); border-radius:8px;
    background:var(--panel); box-shadow:0 18px 52px -34px #0c201b6b,0 2px 6px #172b2112;
  }
  .brand {
    position:relative; isolation:isolate; overflow:hidden; display:flex; flex-direction:column; align-items:flex-start;
    gap:12px; padding:clamp(22px,3vw,32px); background:linear-gradient(150deg,#34483b,#1d2c24 63%,#17251e);
    color:#faf7ee; border-right:1px solid #485649;
  }
  .brand::before {
    content:""; position:absolute; z-index:-1; inset:0; opacity:.5; pointer-events:none;
    background-image:radial-gradient(#b4c6b077 .65px,transparent .9px); background-size:9px 9px;
    mask-image:linear-gradient(155deg,transparent 24%,black 82%);
  }
  .brand::after {
    content:""; position:absolute; left:28px; right:-26px; bottom:27px; height:46%; min-height:46px;
    pointer-events:none; z-index:-1;
    clip-path:polygon(0 100%,52% 0,79% 0,27% 100%,0 100%,48% 100%,78% 43%,100% 100%);
    background:repeating-linear-gradient(0deg, #a8b7a655 0 1px, transparent 1px 4px);
  }
  .brand svg { width:36px; height:36px; flex:none; }
  .brand b { display:block; font:720 25px/1 var(--ui); letter-spacing:-.045em; }
  .brand small { display:block; margin-top:5px; color:#c9d1bf; font:10px/1.3 var(--ui); letter-spacing:.07em; }
  .content { min-width:0; padding:clamp(23px,4.2vw,42px); overflow-wrap:anywhere; }
  h1 { margin:0 0 17px; font:680 clamp(24px,4vw,31px)/1.22 var(--ui); letter-spacing:-.035em; }
  .tabs { display:flex; gap:20px; margin:0 0 20px; border-bottom:1px solid var(--line); }
  button,input,.back { font:inherit; }
  button,.back { cursor:pointer; }
  .tabs button { position:relative; min-height:33px; padding:0 1px 6px; color:var(--muted); border:0; background:none; }
  .tabs button.on { color:var(--ink); font-weight:650; }
  .tabs button.on::after { content:""; position:absolute; height:2px; inset:auto 0 -1px; background:var(--accent); }
  label { display:block; margin:13px 0 5px; font-size:13px; font-weight:600; }
  input { width:100%; min-height:39px; padding:7px 10px; color:var(--ink); border:1px solid var(--edge); border-radius:4px; background:var(--field); }
  input:hover { border-color:var(--muted); }
  :focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
  .go,.feishu,.back { display:inline-flex; min-height:39px; align-items:center; justify-content:center; gap:9px; padding:7px 15px;
    border:1px solid transparent; border-radius:4px; font-weight:620; text-decoration:none; line-height:1.4; }
  .go,.feishu { width:100%; }
  .go,.back { margin-top:17px; color:var(--key-ink); background:var(--key); }
  .go::after,.back::before { content:""; width:6px; height:6px; border-top:1.5px solid; border-right:1.5px solid; transform:rotate(45deg); }
  .back::before { transform:rotate(-135deg); }
  .go:hover,.back:hover { background:var(--key-over); }
  .feishu { color:var(--ink); background:var(--panel); border-color:var(--edge); }
  .feishu:hover { border-color:var(--ink); background:var(--field); }
  button:disabled { opacity:.55; cursor:not-allowed; }
  .sep { display:flex; align-items:center; gap:10px; margin:10px 0; color:var(--muted); font-size:12px; }
  .sep::before,.sep::after { content:""; flex:1; height:1px; background:var(--line); }
  .msg,.hint,.notice { margin:12px 0 0; }
  .msg { color:var(--error); font-size:13px; }
  .msg.ok { color:var(--ok); }
  .msg:empty { margin:0; }
  .hint { padding-top:12px; border-top:1px solid var(--line); color:var(--muted); font-size:12px; }
  .notice { padding:11px 0 12px 13px; border-left:2px solid var(--accent); color:var(--ink); white-space:pre-line; }
  @media(max-width:530px) {
    main { grid-template-columns:minmax(0,1fr); width:min(100%,405px); }
    .brand { flex-direction:row; align-items:center; padding:16px 23px; border-right:0; }
    .brand::after { inset:7px 13px 0 auto; width:78px; height:auto; }
    .brand svg { width:32px; height:32px; }
    .brand b { font-size:20px; }
    .brand small { margin-top:3px; }
    .content { padding:23px; }
    .tabs button { min-height:38px; }
    input { min-height:42px; font-size:16px; }
    .go,.feishu,.back { min-height:44px; }
  }
  @media(prefers-reduced-motion:no-preference) {
    .go,.feishu,.back { transition:background-color .16s,border-color .16s,transform .12s; }
    .go:active,.feishu:active,.back:active { transform:translateY(1px); }
  }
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
