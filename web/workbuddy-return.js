// The callback URL contains a one-use code. Drop it before loading any other page.
(async () => {
  const params = new URLSearchParams(location.search);
  history.replaceState(null, "", "/api/workbuddy/callback");
  let outcome = "denied";
  try {
    if (params.getAll("code").length === 1 && params.getAll("state").length === 1 && !params.has("error")) {
      const get = await fetch("/api/session", {cache:"no-store", signal:AbortSignal.timeout(12000)});
      if (!get.ok) throw Error();
      const session = await get.json();
      const result = await fetch("/api/workbuddy/finish", {
        method:"POST", cache:"no-store", signal:AbortSignal.timeout(15000),
        headers:{"Content-Type":"application/json","X-CSRF-Token":session.csrf_token},
        body:JSON.stringify({code:params.get("code"), state:params.get("state")})
      });
      const data = await result.json();
      outcome = result.ok && data.linked ? "linked" : data.problem || "expired";
    }
  } catch { outcome = "expired"; }
  location.replace("/#workbuddy="+encodeURIComponent(outcome));
})();
