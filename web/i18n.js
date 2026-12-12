export const language = document.documentElement.lang === "zh-CN" ? "zh-CN" : "en";
const response = await fetch("/" + language + "/messages.json");
if (!response.ok) throw new Error("Unable to load language resources");
const messages = await response.json();

export function tr(key) {
  return messages[key] ?? key;
}

const selector = document.getElementById("locale-switch");
selector.value = language;
selector.addEventListener("change", () => {
  document.cookie = "ui_language=" + (selector.value === "zh-CN" ? "zh-CN" : "en") +
    "; Path=/; Max-Age=31536000; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
  location.reload();
});
