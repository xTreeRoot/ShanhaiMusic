/** 本地验收登录，不读取 NAS 或桌面账号。 */
document.querySelector("#login").addEventListener("submit", async (event) => {
  event.preventDefault();
  const response = await fetch(new URL("./api/dev-session", document.baseURI), {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", "X-Shanhai-Request": "1" },
    body: JSON.stringify({ token: document.querySelector("#token").value }),
  });
  if (response.ok) location.reload();
  else document.querySelector("#error").textContent = "令牌无效，未创建会话。";
});
