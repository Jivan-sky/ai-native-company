// ego-browser nodejs < dev/ui-guardian.mjs; set globalThis.ANC_TEST_BOARD for another local port.
const base = globalThis.ANC_TEST_BOARD || "http://127.0.0.1:8787";
const task = await taskSpace("ANC 吉祥物交互回归");
const page = task.page("p1");
const check = (condition, message) => { if (!condition) throw Error(message); };
await page.cdp("Page.addScriptToEvaluateOnNewDocument", {source:`
  const getItem = Storage.prototype.getItem, setItem = Storage.prototype.setItem;
  Storage.prototype.getItem = function(k) {
    if (this === localStorage && k === "anc.chat.pos") return getItem.call(sessionStorage,k) || '{"x":9999,"y":9999}';
    return getItem.call(this,k);
  };
  Storage.prototype.setItem = function(k,v) {
    if (this === localStorage && k === "anc.chat.pos") return setItem.call(sessionStorage,k,v);
    return setItem.call(this,k,v);
  };
  const fetchBoard = window.fetch.bind(window);
  window.fetch = function(input, init) {
    const path = new URL(input.url || String(input), location.href).pathname;
    if (path === "/api/chat/session") return Promise.resolve(Response.json({token:"local-fixture",model:"fixture"}));
    if (path === "/api/chat") return new Promise(resolve => {
      window.finishGuardianReply = () => resolve(new Response('event: delta\\ndata: {"text":"回归回复"}\\n\\nevent: done\\ndata: {}\\n\\n', {headers:{"Content-Type":"text/event-stream"}}));
    });
    return fetchBoard(input,init);
  };
`});
try {
  await page.cdp("Emulation.setEmulatedMedia",{features:[{name:"prefers-reduced-motion",value:"no-preference"}]});
  await page.goto(base + "/#/overview");
  await page.waitForSelector("#anc-chat", {state:"visible"});
  const position = await page.evaluate(() => {
    const b = document.getElementById("anc-chat").getBoundingClientRect();
    return {x:b.left, y:b.top, fits:b.left >= 0 && b.top >= 0 && b.right <= innerWidth && b.bottom <= innerHeight,
      named:document.getElementById("anc-chat").getAttribute("aria-label")?.includes("我的刀盾")};
  });
  check(position.fits && position.named, "旧位置应夹回窗口内，助手应带有姓名");
  check(await page.evaluate(() => getComputedStyle(document.querySelector(".chat-launcher img")).animationName === "none"), "空闲时宠物应静止");
  const face = "#anc-chat .guardian-pose";
  const bounds = await page.evaluate((selector) => document.querySelector(selector).getBoundingClientRect().toJSON(), face);
  // 双侧停稳之后的朝向应相反，脚下的按钮始终留在原处。
  for (const fraction of [.18, .82]) {
    await page.mouse.move(bounds.left + bounds.width * fraction, bounds.top + bounds.height * .5);
    await page.waitForFunction(({selector, sign}) => {
      const css = getComputedStyle(document.querySelector(selector)).transform;
      return css !== "none" && new DOMMatrixReadOnly(css).m31 * sign > .035;
    }, {selector:face, sign:fraction < .5 ? -1 : 1}, {timeout:2000});
  }
  check(await page.evaluate((x) => Math.abs(document.querySelector("#anc-chat").getBoundingClientRect().left - x) < 1,position.x),
    "跟随指针应只转动角色，不应移动入口");
  await page.focus("#anc-chat");
  await page.keyboard.press("Enter");
  await page.waitForSelector("#anc-chat-panel.open", {state:"visible"});
  check(await page.evaluate(() => document.activeElement.classList.contains("chat-input")), "键盘打开时焦点应进入输入框");
  await page.fill(".chat-input","尚未发送的草稿");
  await page.focus(".guardian-pet-button");
  await page.keyboard.press("Space");
  check(await page.evaluate(() => {
    const panel = document.querySelector(".chat-panel.open");
    return panel?.querySelector(".guardian-pet-hint").textContent === "蹭蹭你的手" &&
      panel.querySelector(".guardian-eye").getAnimations().some(a => a.effect.getTiming().iterations === 1) &&
      panel.querySelector(".chat-input").value === "尚未发送的草稿" &&
      !panel.querySelector(".chat-msg") && document.activeElement?.classList.contains("guardian-pet-button");
  }), "键盘抚摸应留在助手内并保存未发送的草稿");
  await page.fill(".chat-input","状态回归");
  await page.keyboard.press("Enter");
  await page.waitForFunction(() => typeof window.finishGuardianReply === "function");
  check(await page.evaluate(() => document.querySelector('.chat-panel [aria-busy="true"]') !== null || document.querySelector('.chat-panel').getAttribute("aria-busy") === "true"), "请求等待中应能读到真实忙碌状态");
  check(await page.evaluate(() => getComputedStyle(document.querySelector(".chat-launcher img")).animationIterationCount === "infinite"), "请求期间启用工作动效");
  await page.cdp("Emulation.setEmulatedMedia",{features:[{name:"prefers-reduced-motion",value:"reduce"}]});
  check(await page.evaluate(() => getComputedStyle(document.querySelector(".chat-launcher img")).animationName === "none"), "工作动效应尊重减少动态效果");
  await page.click(".guardian-pet-button");
  check(await page.evaluate(() => !!document.querySelector("#anc-chat.busy") &&
    document.querySelector(".guardian-pet-hint").textContent === "蹭蹭你的手" &&
    document.querySelector(".guardian-pet-button .guardian-sprite").getAnimations({subtree:true}).length === 0),
    "减少动态时抚摸给出文字回应，消息继续处理");
  await page.evaluate(() => window.finishGuardianReply());
  await page.waitForFunction(() => document.querySelector(".chat-msg.agent .chat-text")?.textContent === "回归回复" && !document.querySelector(".chat-launcher.busy"));
  await page.keyboard.press("Escape");
  check(await page.evaluate(() => !document.querySelector(".chat-panel.open") && document.activeElement?.id === "anc-chat"), "退出后焦点应回到吉祥物");
  await page.mouse.move(position.x + 12, position.y + 12);
  await page.mouse.down();
  await page.mouse.move(position.x - 50, position.y - 42, {steps:6});
  await page.mouse.up();
  const moved = await page.evaluate(() => ({open:!!document.querySelector(".chat-panel.open"),x:document.querySelector("#anc-chat").getBoundingClientRect().left}));
  check(!moved.open && moved.x < position.x - 30, "拖拽不应误开面板");
  await page.reload();
  await page.waitForSelector("#anc-chat", {state:"visible"});
  check(await page.evaluate((x) => Math.abs(document.querySelector("#anc-chat").getBoundingClientRect().left-x) < 2,moved.x), "拖拽位置应跨刷新保留");

  await page.cdp("Emulation.setDeviceMetricsOverride",{width:375,height:812,deviceScaleFactor:1,mobile:true});
  await page.cdp("Emulation.setTouchEmulationEnabled",{enabled:true,maxTouchPoints:1});
  await page.waitForFunction(() => {
    const r=document.querySelector("#anc-chat").getBoundingClientRect();
    return innerWidth === 375 && r.right<=innerWidth && r.bottom<=innerHeight;
  }, undefined, {timeout:3000});
  const thumb = await page.evaluate(() => {
    const r=document.querySelector("#anc-chat").getBoundingClientRect();
    return {x:r.left+18,y:r.top+18, fits:r.right<=innerWidth && r.bottom<=innerHeight};
  });
  check(thumb.fits, "换为手机窗口时应将旧位置夹回屏幕");
  const touch = (type, points) => page.cdp("Input.dispatchTouchEvent",{type,touchPoints:points});
  await touch("touchStart",[{x:thumb.x,y:thumb.y}]);
  await touch("touchMove",[{x:thumb.x-48,y:thumb.y-36}]);
  await touch("touchEnd",[]);
  check(await page.evaluate((x) => !document.querySelector(".chat-panel.open") && document.querySelector("#anc-chat").getBoundingClientRect().left < x-45,thumb.x), "手机单指拖动不应打开聊天");

  // 减少动作时保留完整画稿；正常情况下眼睑独立闭合，整只狗的位置固定。
  check(await page.evaluate(() => document.querySelector("#anc-chat .guardian-sprite").getAnimations({subtree:true}).length === 0 &&
    getComputedStyle(document.querySelector("#anc-chat img")).clipPath === "none"), "静态模式应保留完整刀盾狗");
  await page.cdp("Emulation.setEmulatedMedia",{features:[{name:"prefers-reduced-motion",value:"no-preference"}]});
  check(await page.evaluate(() => {
    const character = document.querySelector("#anc-chat .guardian-sprite");
    const eye = character.querySelector(".guardian-eye");
    const blink = eye.getAnimations()[0];
    if (!blink) return false;
    const duration = Number(blink.effect.getTiming().duration);
    const position = character.getBoundingClientRect().top;
    blink.pause();
    blink.currentTime = 0;
    const open = getComputedStyle(eye).transform;
    blink.currentTime = duration * .455;
    return getComputedStyle(eye).transform !== open && character.getBoundingClientRect().top === position;
  }), "眨眼帧应改变眼睑，同时守住角色的落点");

} finally {
  await task.finish({keep:[]});
}
console.log("吉祥物键盘、拖拽、旧位置、流式回复和减少动态效果回归通过。");
