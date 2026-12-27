// i-mux on a phone (D104, D110): pairs from the QR code's fragment, then
// talks to imux with every message sealed (AES-256-GCM, the key from the QR
// code, the device's id as additional data). No inline code: the page's CSP
// allows only these files. The desktop is never changed by what the phone
// shows: it reads the agents and a pane's screen, and types into it.
import { gcm } from "./noble-aes.js";
import { choices } from "./choices.js";

// Never inside another page's frame (D136): its taps would be someone else's.
if (window.top !== window.self) throw new Error("i-mux does not run in a frame");

const TR = (navigator.language || "").toLowerCase().startsWith("tr");
const T = {
  pair_title: TR ? "Bu cihazı bağla" : "Connect this device",
  step1: TR ? "Bilgisayarda i-mux'un kenar panelindeki <b>Remote</b>'a tıklayın." : "On your computer, click <b>Remote</b> on i-mux's sidebar.",
  step2: TR ? "<b>Cihaz bağla</b>'yı seçin: bir QR kod ve linki çıkar." : "Choose <b>Connect a device</b>: a QR code and its link show.",
  step3: TR ? "QR kodu telefonun kamerasıyla okutun ya da linki bu tarayıcıda açın." : "Scan it with a phone's camera, or open its link in this browser.",
  read_only: TR ? "Bu cihaz sadece izliyor." : "This device only watches.",
  choose_agent: TR ? "Soldan bir agent seçin." : "Choose an agent on the left.",
  typing: TR ? "Klavye bu pane'de · bırakmak için iki kez Esc" : "Typing into the pane · Esc twice to stop",
  type_here: TR ? "Yazmak için ekrana tıklayın" : "Click the screen to type into it",
  no_agents: TR ? "Açık agent yok." : "No agents are running.",
  no_agents_hint: TR ? "Bilgisayarda bir agent başlatınca burada görünür." : "Start an agent on your computer and it shows here.",
  working: TR ? "çalışıyor" : "working",
  blocked: TR ? "seni bekliyor" : "needs you",
  idle: TR ? "boşta" : "idle",
  needs_you: TR ? "Seni bekleyenler" : "Needs you",
  waits: TR ? "%s seni bekliyor" : "%s needs you",
  now: TR ? "şimdi" : "now",
  min: TR ? "dk" : "m",
  hour: TR ? "sa" : "h",
  day: TR ? "g" : "d",
  earlier: TR ? "Önceki satırlar" : "Earlier lines",
  earlier_msgs: TR ? "Tüm konuşma" : "Whole conversation",
  conversation: TR ? "Konuşma" : "Conversation",
  no_conversation: TR ? "Bu ajanın konuşması bulunamadı." : "No conversation found for this agent.",
  conv_omitted: TR ? "Daha önceki %s mesaj gösterilmiyor" : "%s earlier messages not shown",
  screen_lines: TR ? "Ekranın önceki satırları" : "The screen's earlier lines",
  you: TR ? "Sen" : "You",
  refresh: TR ? "Yenile" : "Refresh",
  computers: TR ? "Bilgisayarlar" : "Computers",
  off_confirm: TR ? "%s için telefon erişimi kapatılsın mı?\n\nTelefondan yeniden açamazsın: bilgisayarda Phone → o ya da imux phone on ile açılır." : "Turn phone access to %s off?\n\nThe phone cannot turn it on again: on the computer, Phone → o, or imux phone on.",
  off_done: TR ? "Telefon erişimi kapalı. Bilgisayarda Phone → o ya da imux phone on ile aç, sonra bu sayfayı yenile." : "Phone access is off. Turn it on on the computer (Phone → o, or imux phone on), then reload this page.",
  computer_n: TR ? "Bilgisayar %s" : "Computer %s",
  computer_away: TR ? "Bu bilgisayar şu an relay'e bağlı değil; kapalı ya da uykuda olabilir.\n\nArtık kullanmıyorsan ya da yeniden eşleştirdiysen bu telefondan kaldırılsın mı?" : "That computer is not connected to the relay now; it may be off or asleep.\n\nRemove it from this phone? Do so if you no longer use it, or paired it again.",
  edit: TR ? "Düzenle" : "Edit",
  download: TR ? "İndir" : "Download",
  open_file: TR ? "Aç" : "Open",
  downloading: TR ? "İndiriliyor…" : "Downloading…",
  too_large: TR ? "Dosya telefona indirmek için çok büyük (en fazla 25 MB)" : "The file is too large to download (25 MB at most)",
  save: TR ? "Kaydet" : "Save",
  cancel: TR ? "Vazgeç" : "Cancel",
  saving: TR ? "Kaydediliyor…" : "Saving…",
  saved: TR ? "Kaydedildi" : "Saved",
  save_failed: TR ? "Kaydedilemedi" : "Could not save",
  discard_edits: TR ? "Değişikliklerin kaydedilmedi. Bırakılsın mı?" : "Your edits are not saved. Discard them?",
  file_changed: TR ? "Dosya sen açtıktan sonra değişti" : "The file changed since you opened it",
  reload_file: TR ? "Yeniden yükle (değişikliklerim gitsin)" : "Reload (drop my edits)",
  overwrite: TR ? "Yine de üzerine yaz" : "Overwrite anyway",
  paired_failed: TR ? "Eşleştirme olmadı: " : "Pairing failed: ",
  paired_failed_where: TR ? "QR kodunda bilgisayarın adresi yok; bilgisayarda yeni bir QR kod açın." : "the QR code has no computer's address; show a new QR code on the computer.",
  forgotten: TR ? "Bu telefon artık eşli değil. Yeniden eşleştirin." : "This phone is not paired any more. Pair it again.",
  offline: TR ? "Bağlantı yok, yeniden deneniyor…" : "Offline, trying again…",
  send_offline: TR ? "Gönderilemedi: bağlantı yok" : "Not sent: offline",
  send_readonly: TR ? "Bu telefon sadece izliyor" : "This phone only watches",
  send_gone: TR ? "Bu agent artık yok" : "This agent is gone",
  send_failed: TR ? "Gönderilemedi" : "Not sent",
  too_long: TR ? "Mesaj çok uzun: en fazla 16.000 bayt (Türkçe harfler 2 sayılır). Bölüp gönder." : "The message is too long: 16,000 bytes at most. Send it in parts.",
  prompt_add: TR ? "Önce kutuya yazın, sonra + ile kaydedin" : "Type it in the box first, then + saves it",
  prompt_saved: TR ? "Kaydedildi" : "Saved",
  prompt_remove: TR ? "“%s” silinsin mi?" : "Remove “%s”?",
  fit: TR ? "Ekrana sığdırıldı" : "Fit to the screen",
  tip_ios: TR ? "Uygulama gibi açmak için: Paylaş → <b>Ana Ekrana Ekle</b>." : "To open it like an app: Share → <b>Add to Home Screen</b>.",
  tip_other: TR ? "Uygulama gibi açmak için: tarayıcı menüsü → <b>Uygulamayı yükle</b> (ya da Ana ekrana ekle)." : "To open it like an app: the browser's menu → <b>Install app</b> (or Add to Home screen).",
  ok: TR ? "Tamam" : "OK",
  message: TR ? "Mesaj" : "Message",
  continue_in: TR ? "Şununla devam et" : "Continue in",
  rename: TR ? "Yeniden adlandır" : "Rename",
  rename_prompt: TR ? "Yeni ad" : "New name",
  close: TR ? "Kapat" : "Close",
  close_confirm: TR ? "“%s” kapatılsın mı? Agent durur." : "Close “%s”? The agent stops.",
  new_agent: TR ? "Yeni agent" : "New agent",
  doing: TR ? "Yapılıyor…" : "Working on it…",
  done: TR ? "Tamam" : "Done",
  act_failed: TR ? "Olmadı" : "That did not work",
  keys_open: TR ? "⌨  Tuşlar ve mesaj" : "⌨  Keys and message",
  wrapped: TR ? "Okunur yazı: satırlar ekrana göre" : "Readable: lines wrap to the screen",
  menu: TR ? "i-mux" : "i-mux",
  notifications: TR ? "Bildirimler" : "Notifications",
  notif_when: TR ? "Biri seni beklediğinde" : "When an agent needs you",
  done_too: TR ? "İş bitince de bildir" : "Also when an agent finishes",
  lock: TR ? "Face ID / parmak izi kilidi" : "Face ID / fingerprint lock",
  approve_note: TR ? "İzin sorularına i-mux kendisi evet der" : "i-mux answers permission prompts with yes",
  notif_done: TR ? "Bildirimler açıldı" : "Notifications on",
  notif_stopped: TR ? "Bildirimler kapandı" : "Notifications off",
  notif_denied: TR ? "Bildirime izin verilmedi (telefonun ayarlarından açılır)" : "Notifications are blocked (allow them in the phone's settings)",
  need_https: TR ? "Bildirim ve kilit için uygulamayı relay'in https adresinden açın" : "Open the app from the relay's https address for notifications and the lock",
  need_home: TR ? "iPhone'da önce Paylaş → Ana Ekrana Ekle, sonra oradan açın" : "On an iPhone, Share → Add to Home Screen first, then open it from there",
  lock_done: TR ? "Kilitlendi: açarken Face ID / parmak izi sorulacak" : "Locked: opening asks for Face ID / fingerprint",
  lock_removed: TR ? "Kilit kaldırıldı" : "Lock removed",
  as_commander: TR ? "🎙️ Commander olarak" : "🎙️ As the Commander",
  commander_lock: TR ? "Önce bu telefonu Face ID / parmak iziyle kilitleyin" : "First lock this phone with Face ID / fingerprint",
  commander_https: TR ? "Uygulamayı relay'in ya da Tailscale'in https adresinden açın" : "Open the app from the relay's or Tailscale's https address",
  ask_signed: TR ? "Evet demek Face ID / parmak izi ister" : "A yes asks for Face ID / fingerprint",
  ask_gone: TR ? "Bu soru artık beklemiyor" : "This question does not wait any more",
  ask_failed: TR ? "Onaylanmadı, hiçbir şey yapılmadı" : "Not approved, nothing was done",
  lock_failed: TR ? "Kilit kurulamadı" : "Could not set the lock",
  locked_title: TR ? "i-mux kilitli" : "i-mux is locked",
  locked_body: TR ? "Bu telefonun Face ID'si, parmak izi ya da şifresiyle açın." : "Unlock it with this phone's Face ID, fingerprint or PIN.",
  unlock: TR ? "Kilidi aç" : "Unlock",
  unlock_failed: TR ? "Açılamadı, tekrar deneyin" : "Not unlocked, try again",
  limits: TR ? "Limitler" : "Limits",
  limits_none: TR ? "Limit bilgisi yok" : "No limits to show",
  st_ok: TR ? "sorun yok" : "ok",
  st_warn: TR ? "limite yaklaşıyor" : "near a limit",
  st_limited: TR ? "limitte" : "limited",
  until: TR ? "şu saate kadar" : "until",
  approve: TR ? "Auto-approve" : "Auto-approve",
  approve_confirm: TR
    ? "Auto-approve açılsın mı?\n\nAgent'ların izin sorularına i-mux kendisi \"evet\" der: dosya değiştirip silebilir, her komutu çalıştırabilirler."
    : "Turn Auto-approve on?\n\ni-mux answers the agents' permission prompts with yes itself: they can change and delete files and run any command.",
  approve_now_on: TR ? "Auto-approve açık" : "Auto-approve is on",
  approve_now_off: TR ? "Auto-approve kapalı" : "Auto-approve is off",
  changes: TR ? "Değişiklikler" : "Changes",
  no_changes: TR ? "Değişiklik yok" : "No changes",
  staged: TR ? "hazır" : "staged",
  cut: TR ? "… (devamı kesildi)" : "… (the rest is cut)",
  photo_sending: TR ? "Fotoğraf gönderiliyor…" : "Sending the photo…",
  photo_sent: TR ? "Fotoğraf eklendi: mesajını yazıp gönder" : "Photo added: write your message and send",
  photo_failed: TR ? "Fotoğraf gönderilemedi" : "Could not send the photo",
  mic_lang_tr: TR ? "🎤 Türkçe" : "🎤 Turkish",
  mic_lang_en: TR ? "🎤 İngilizce" : "🎤 English",
  mic_listening: TR ? "Dinliyorum… bitince sus ya da tekrar dokun" : "Listening… pause or tap again when done",
  mic_denied: TR ? "Mikrofon izni yok: tarayıcının ayarlarından izin ver" : "No microphone: allow it in the browser's settings",
  mic_nothing: TR ? "Bir şey duyulmadı" : "Nothing heard",
  mic_failed: TR ? "Ses yazıya çevrilemedi" : "Could not turn the speech into text",
  no_agent_projects: TR ? "Agent'ı olmayan projeler" : "Projects with no agent",
  terminal: TR ? "Terminal" : "Terminal",
  command: TR ? "Komut" : "Command",
  new_terminal: TR ? "Yeni terminal" : "New terminal",
  env: TR ? "Ortam" : "Environment",
  env_none: TR ? "yok" : "none",
  env_in_use: TR ? "kullanımda" : "in use",
  env_remove: TR ? "Ortamı kaldır" : "Remove the environment",
  env_empty: TR ? "Ortam yok: bilgisayarda i-mux'un 🔑 Env görünümünden ekleyin." : "No environments: add one in i-mux's 🔑 Env view on the computer.",
  env_ask: TR ? "“%a”, 🔑 %e ile yeniden başlatılsın mı? Konuşma devam eder." : "Restart “%a” with 🔑 %e? The conversation continues.",
  env_ask_clear: TR ? "“%a”, 🔑 %e olmadan yeniden başlatılsın mı? Konuşma devam eder." : "Restart “%a” without 🔑 %e? The conversation continues.",
  env_working: TR ? "Şu an çalışıyor: yaptığı iş yarıda kesilir." : "It is working: its current turn stops.",
  env_gone: TR ? "Bu ortam artık yok" : "This environment is gone",
  files: TR ? "Dosyalar" : "Files",
  empty_folder: TR ? "Klasör boş" : "Empty folder",
  binary_file: TR ? "İkili dosya, gösterilmiyor" : "A binary file, not shown",
  git: TR ? "Git" : "Git",
  no_repo: TR ? "Bu proje bir git deposu değil" : "This project is not a git repository",
  pull: TR ? "Pull" : "Pull",
  push: TR ? "Push" : "Push",
  branch: TR ? "Branch" : "Branch",
  commit: TR ? "Commit" : "Commit",
  commit_msg: TR ? "Commit mesajı" : "Commit message",
  n_changes: TR ? "%d değişiklik" : "%d changes",
  commits: TR ? "Son commit'ler" : "Recent commits",
  hint: TR
    ? "<b>Sağa / sola kaydır:</b> diğer agent · <b>Çift dokun:</b> tüm ekran ↔ okunur yazı · <b>Hazır mesaja basılı tut:</b> sil"
    : "<b>Swipe left / right:</b> the next agent · <b>Double tap:</b> whole screen ↔ readable · <b>Hold a quick prompt:</b> remove it",
};
const $ = (s) => document.querySelector(s);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
};
const tap = () => navigator.vibrate && navigator.vibrate(8);

// --- keys and sealing -------------------------------------------------
const enc = new TextEncoder();
const dec = new TextDecoder();
function b64uDecode(s) {
  s = s.replace(/-/g, "+").replace(/_/g, "/");
  while (s.length % 4) s += "=";
  return Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
}
function b64uEncode(b) {
  let s = "";
  for (const x of b) s += String.fromCharCode(x);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
// Where the computer is (D136). A page the computer serves itself (the LAN,
// Tailscale; an older relay's /r/<room>/) calls it beside itself. The app
// from GitHub Pages calls the address it was paired with, through a relay:
// #c= in the address, else the computer used last; each pairing is kept
// under that address, all on this one origin.
const LOCAL = location.pathname === "/" || location.pathname === "/index.html" ||
  /^\/r\/[A-Za-z0-9_-]{22}\/$/.test(location.pathname);
const LAST = "imux-phone-last";
const params = new URLSearchParams(location.hash.slice(1));
// remoteAPI is a computer's address through a relay, or "" for anything
// else: https (plain http on this machine, for tests), a room's path, no more.
// The QR code gives an https relay's short, host/room, to fit a long name.
function remoteAPI(s) {
  const short = /^([A-Za-z0-9.-]+(?::\d+)?)\/([A-Za-z0-9_-]{22})$/.exec(s || "");
  if (short) s = "https://" + short[1] + "/r/" + short[2] + "/";
  try {
    const u = new URL(s);
    const loop = u.protocol === "http:" && /^(localhost|127\.\d+\.\d+\.\d+)$/.test(u.hostname);
    if ((u.protocol !== "https:" && !loop) || u.search || u.hash || u.username || u.password) return "";
    return /^\/r\/[A-Za-z0-9_-]{22}\/$/.test(u.pathname) ? u.origin + u.pathname : "";
  } catch { return ""; }
}
function lastAPI() { try { return localStorage.getItem(LAST); } catch { return null; } }
const API = LOCAL ? "" : remoteAPI(params.get("c")) || remoteAPI(lastAPI()) || "";
const HERE = LOCAL ? location.pathname : API;
// The app's version folder on GitHub Pages (…/app/v0.85.0/), and a computer's:
// a release's, or git describe's after one; Go's own stamp (vX.Y.Z-0.<time>-…)
// names a release that may not be out, so none.
const PAGE_V = (/\/(v\d+\.\d+\.\d+|latest)\/(?:index\.html)?$/.exec(location.pathname) || [])[1] || "";
function appVersion(v) {
  const m = /^v?(\d+\.\d+\.\d+)(?:-\d+-g[0-9a-f]+)?(?:-dirty)?$/.exec(v || "");
  return m ? "v" + m[1] : "";
}
// pageFor is a computer's page on GitHub Pages, in version v's folder.
function pageFor(api, v) {
  const dir = v && PAGE_V && v !== PAGE_V ? "../" + v + "/" : "./";
  return new URL(dir, location.href).href.replace(/#.*$/, "") + "#c=" + encodeURIComponent(api);
}
// cleanURL leaves the address without the pairing's key or a notification's
// agent: only which computer it is.
function cleanURL() {
  history.replaceState(null, "", location.pathname + (API ? "#c=" + encodeURIComponent(API) : ""));
}
// A relay serves each computer under /r/<room>/ of one origin (D115): each
// keeps its own pairing; the LAN's address keeps the original key.
const KEY = LOCAL ? "imux-phone" + (location.pathname === "/" ? "" : ":" + location.pathname) : "imux-phone:" + API;
function saved() {
  try { return JSON.parse(localStorage.getItem(KEY)); } catch { return null; }
}
let me = saved(); // {id, key, computer, many, v}
let hist = null; // the conversation above a full-screen agent's screen (D209): {pane, at, conv, busy}
function keep() { try { localStorage.setItem(KEY, JSON.stringify(me)); } catch {} }
function stored(k) { try { return JSON.parse(localStorage.getItem(k)); } catch { return null; } }

// The computers this phone is paired with on this origin (D130): a relay's
// rooms share it, and each keeps its pairing under its own path; on GitHub
// Pages, every computer on every relay, under its address (D136).
function computers() {
  const out = [];
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i);
      let at;
      if (LOCAL) {
        if (k !== "imux-phone" && !k.startsWith("imux-phone:/")) continue;
        at = k === "imux-phone" ? "/" : k.slice("imux-phone:".length);
      } else {
        if (!k.startsWith("imux-phone:http")) continue;
        at = k.slice("imux-phone:".length);
      }
      const d = stored(k);
      if (!d || !d.id || (!d.key && !d.k)) continue;
      out.push({ path: at, name: d.computer || "", v: d.v || "" });
    }
  } catch {}
  out.sort((a, b) => (a.name || a.path).localeCompare(b.name || b.path));
  out.forEach((c, i) => { if (!c.name) c.name = T.computer_n.replace("%s", i + 1); });
  return out;
}
function computerMenu() {
  const list = computers();
  openSheet(T.computers, [{ items: list.map((c) => ({
    label: c.name, on: c.path === HERE, disabled: c.path === HERE,
    run: () => switchTo(c.path, c.v),
  })) }]);
}
// switchTo opens another computer's page, once the relay says it is there:
// one the relay has not is said to be away, not left for, and may be
// removed from this phone (an old room after the computer paired again).
async function switchTo(path, v) {
  if (!LOCAL) return switchRemote(path, v);
  let r;
  try { r = await fetch(path, { method: "HEAD", cache: "no-store" }); } catch { return toast(T.offline); }
  if (r.status !== 503 && r.status !== 404) { location.href = path; return; }
  if (confirm(T.computer_away)) forgetComputer(path);
}
// switchRemote: on GitHub Pages the computer answers its API to any origin,
// and its relay answers for it when it is away, without that header, which
// a browser then hides: a relay that answers at all but not the computer
// means away (D136).
async function switchRemote(api, v) {
  try { await fetch(new URL(api).origin + "/healthz", { mode: "no-cors", cache: "no-store" }); } catch { return toast(T.offline); }
  let there = false;
  try { await fetch(api + "api/poll?d=x&a=x", { cache: "no-store" }); there = true; } catch {}
  if (!there) { if (confirm(T.computer_away)) forgetComputer(api); return; }
  try { localStorage.setItem(LAST, api); } catch {}
  const u = pageFor(api, v);
  if (u.replace(/#.*$/, "") === location.href.replace(/#.*$/, "")) { location.replace(u); location.reload(); } else location.href = u;
}
// forgetComputer drops another computer's pairing and key from this phone.
function forgetComputer(path) {
  const k = LOCAL ? "imux-phone" + (path === "/" ? "" : ":" + path) : "imux-phone:" + path;
  localStorage.removeItem(k);
  if (SUBTLE) keyStore("readwrite", (s) => s.delete(k)).catch(() => {});
  if (!LOCAL) {
    try { if (lastAPI() === path) localStorage.removeItem(LAST); } catch {}
    if ("serviceWorker" in navigator) {
      navigator.serviceWorker.getRegistration(swScope(path)).then((r) => r && r.unregister()).catch(() => {});
    }
  }
  listTitle();
}
// The list's title: this computer's name, and with others a ▾ to switch.
function listTitle() {
  const many = computers().length > 1;
  setTitle(many ? (me && me.computer || "i-mux") + " ▾" : "i-mux", many ? "" : (me && me.computer) || "");
  $("#top .titles").classList.toggle("picker", many);
}
$("#top .titles").onclick = () => {
  if (watching || views.length || computers().length < 2) return;
  tap();
  computerMenu();
};
// A phone paired with several computers says so with its subscription:
// they then name themselves in what they send (D130).
async function syncMany() {
  const many = computers().length > 1;
  if (!me || !pushOn) return;
  keepAnswers();
  if (me.many === many) return;
  try {
    const reg = await swReg();
    const sub = reg && (await reg.pushManager.getSubscription());
    if (!sub) return;
    const code = await cmd({ op: "push", push: subscription(sub) });
    if (code === 204) { me.many = many; keep(); }
  } catch {}
}
// subscription is what the computer keeps of this browser's push
// subscription: its keys, the language, whether the phone has other
// computers (D130) and whether a finished agent is told (D137).
function subscription(sub) {
  const j = sub.toJSON();
  return { endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth, lang: TR ? "tr" : "en",
    many: computers().length > 1, no_done: !!(me && me.noDone) };
}
// keepAnswers lets this computer's service worker answer a prompt from its
// notification (D137): beside the device key in IndexedDB, the device's id,
// its API's address and the key's name, under the worker's scope. Only for a
// key in WebCrypto: a raw key stays with the page.
async function keepAnswers() {
  if (!SUBTLE || !me || !me.k || !(key instanceof CryptoKey)) return;
  try {
    const reg = await swReg();
    if (!reg) return;
    const api = new URL(API || ".", location.href).href;
    await keyStore("readwrite", (s) => s.put({ id: me.id, api, key: KEY }, "ctx:" + reg.scope));
  } catch {}
}
async function toggleDone() {
  if (!me) return;
  me.noDone = !me.noDone;
  try {
    const reg = await swReg();
    const sub = reg && (await reg.pushManager.getSubscription());
    if (sub && (await cmd({ op: "push", push: subscription(sub) })) === 204) {
      keep();
      return;
    }
  } catch {}
  me.noDone = !me.noDone;
  toast(T.send_failed);
}
// A secure page (https, localhost) keeps the device key in WebCrypto, which
// no code can read it out of, stored in IndexedDB (D132); a plain-HTTP page
// has no WebCrypto and keeps it in localStorage, as does a browser that
// refuses IndexedDB.
const SUBTLE = window.isSecureContext && crypto.subtle ? crypto.subtle : null;
function keyStore(mode, f) {
  return new Promise((ok, fail) => {
    const open = indexedDB.open("imux-phone", 1);
    open.onupgradeneeded = () => open.result.createObjectStore("keys");
    open.onerror = () => fail(open.error);
    open.onsuccess = () => {
      const db = open.result;
      const tx = db.transaction("keys", mode);
      const req = f(tx.objectStore("keys"));
      tx.oncomplete = () => { db.close(); ok(req.result); };
      tx.onerror = tx.onabort = () => { db.close(); fail(tx.error); };
    };
  });
}
let key = null, aad = null; // a CryptoKey, or the raw key's bytes
// A moved pairing's "key" is this word, no key: an older i-mux's page on
// the same relay lists only pairings that have a "key" (D130, D132).
const MOVED = "idb";
const rawKey = (d) => !!d.key && d.key !== MOVED;
// useDevice takes a pairing's key: on a secure page from IndexedDB, where a
// raw key kept before is moved (this page's own only: another computer's
// page may be an older i-mux's, which reads the raw key).
async function useDevice(d) {
  me = d;
  aad = enc.encode(d.id);
  key = null;
  if (SUBTLE) {
    try {
      if (d.k) {
        key = (await keyStore("readonly", (s) => s.get(KEY))) || null;
        d.key = MOVED;
      } else if (rawKey(d)) {
        key = await SUBTLE.importKey("raw", b64uDecode(d.key), "AES-GCM", false, ["encrypt", "decrypt"]);
        await keyStore("readwrite", (s) => s.put(key, KEY));
        d.key = MOVED;
        d.k = 1;
      }
    } catch { key = null; }
  }
  if (!key && !d.k && rawKey(d)) key = b64uDecode(d.key);
  keep();
}
async function seal(obj) {
  obj.ts = Date.now();
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const plain = enc.encode(JSON.stringify(obj));
  const ct = key instanceof Uint8Array ? gcm(key, nonce, aad).encrypt(plain)
    : new Uint8Array(await SUBTLE.encrypt({ name: "AES-GCM", iv: nonce, additionalData: aad }, key, plain));
  const out = new Uint8Array(12 + ct.length);
  out.set(nonce);
  out.set(ct, 12);
  return b64uEncode(out);
}
async function unseal(s) {
  const b = b64uDecode(s);
  const iv = b.subarray(0, 12), ct = b.subarray(12);
  const plain = key instanceof Uint8Array ? gcm(key, iv, aad).decrypt(ct)
    : new Uint8Array(await SUBTLE.decrypt({ name: "AES-GCM", iv, additionalData: aad }, key, ct));
  return JSON.parse(dec.decode(plain));
}

// --- pairing ----------------------------------------------------------
// The QR code's fragment: #p=<token>.<key>, and on GitHub Pages #c= with the
// computer's address (D136). The body goes as text/plain and with no header
// of the app's own, which a browser sends to another origin without asking
// first: any relay forwards it.
async function pairFromFragment() {
  const m = /^([A-Za-z0-9_-]+)\.([A-Za-z0-9_-]+)$/.exec(params.get("p") || "");
  if (!m) return;
  cleanURL(); // the key leaves the address bar
  const name = (navigator.userAgentData && navigator.userAgentData.platform) ||
    (/iPhone|iPad|Android/.exec(navigator.userAgent) || ["Phone"])[0];
  try {
    if (!LOCAL && !API) throw new Error(T.paired_failed_where);
    const r = await fetch(API + "api/pair", {
      method: "POST",
      body: JSON.stringify({ token: m[1], name }),
    });
    if (!r.ok) throw new Error((await r.text()).trim());
    const { id } = await r.json();
    await useDevice({ id, key: m[2] });
    if (!LOCAL) { try { localStorage.setItem(LAST, API); } catch {} }
  } catch (e) {
    const p = $("#pair-error");
    p.textContent = T.paired_failed + e.message;
    p.hidden = false;
  }
}


// --- the desktop's theme (D110) -------------------------------------------
let look = null;
function applyTheme() {
  const root = document.documentElement.style;
  for (let i = root.length - 1; i >= 0; i--) if (root[i].startsWith("--t-")) root.removeProperty(root[i]);
  if (!look) return;
  const light = look.light && matchMedia("(prefers-color-scheme: light)").matches;
  const colors = (light ? look.light : look.colors) || {};
  for (const [k, v] of Object.entries(colors)) root.setProperty("--t-" + k, v);
  const bg = colors.sidebar_bg || colors.panel_bg;
  if (bg) document.querySelector('meta[name="theme-color"]').content = bg;
  if (colors.accent) root.setProperty("--on-accent", luma(colors.accent) > 0.55 ? "#0b0e13" : "#ffffff");
  const term = colors.sidebar_bg || colors.panel_bg;
  if (term && luma(term) > 0.6) { root.setProperty("--term-bg", term); root.setProperty("--term-fg", colors.text || "#24292f"); }
  else { root.removeProperty("--term-bg"); root.removeProperty("--term-fg"); }
}
function luma(hex) {
  const n = parseInt(hex.slice(1), 16);
  return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
}
matchMedia("(prefers-color-scheme: light)").addEventListener("change", applyTheme);

// --- the stream ---------------------------------------------------------
// The stream (Server-Sent Events) first; where a proxy holds it (a
// Cloudflare tunnel does: it opens and brings nothing), polls (D115).
let es = null, retry = null, hold = null, readOnly = false;
let switchedOff = false; // phone access turned off from here (D133)
let polling = false, pollGen = 0;
let projects = [], watching = null, lines = 0;
let clis = [], manage = false; // the installed CLIs; whether the server acts (D116)
// D117, D118: notifications, the lock, and what else the server offers.
let vapid = "", pushOn = false, hasLock = false, locked = false;
let approveOn = null, canChanges = false, canLimits = false, canFolders = false, canConv = false, canEnvs = false;
let canCommand = false; // a Commander, once this phone is locked (D229)
// The views over the list or a pane (changes, a diff, files, a file, git):
// each a step back (D118, D119).
const views = [];
let pendingOpen = null; // an agent a notification asked to open
const states = new Map(); // pane → its last state, to see one start waiting
function setStatus(on) {
  const d = $("#status");
  d.className = "dot " + (on ? "on" : "off");
  d.title = on ? "" : T.offline;
  $("#offline").hidden = on || !me;
}
function handle(m) {
  if (m.t === "hello") {
    hasLock = !!m.lock;
    if (m.locked) { showLocked(); return; }
    const wasLocked = locked;
    locked = false;
    readOnly = !!m.read_only;
    manage = Array.isArray(m.clis);
    clis = m.clis || [];
    vapid = m.vapid || "";
    pushOn = !!m.push;
    if (m.computer && me && me.computer !== m.computer) { me.computer = m.computer; keep(); }
    if (!LOCAL && m.version) {
      // The app of the computer's version (D136): its API is that app's.
      const want = appVersion(m.version);
      if (want && me && me.v !== want) { me.v = want; keep(); }
      if (want && PAGE_V && want !== PAGE_V) toVersion(want);
      if (pushOn && "serviceWorker" in navigator) swReady().catch(() => {}); // a tap opens this page
    }
    syncMany();
    approveOn = typeof m.approve === "boolean" ? m.approve : null;
    canChanges = !!m.changes;
    canLimits = !!m.limits;
    canFolders = !!m.folders;
    canConv = !!m.conversation;
    canEnvs = !!m.envs; // an environment from the phone (D194)
    canCommand = !!m.commander;
    look = m.theme || null;
    applyTheme();
    if (views.length) return;
    if (watching) { watch(); showPane(); } else if (wasLocked) renderList();
  } else if (m.t === "agents") {
    projects = m.projects || [];
    noticeWaiting();
    if (locked) return;
    if (pendingOpen && openPending()) return;
    if (views.length) return;
    if (watching) { updatePaneTitle(); renderAsk(); if (wide()) renderList(true); } else renderList();
  } else if (m.t === "screen" && watching && m.pane === watching.pane) {
    renderScreen(m.screen);
  }
}
let connGen = 0;
// toVersion goes to the app of the computer's version once GitHub Pages has
// it (a release publishes it within minutes); until then this one goes on.
let movingTo = "";
async function toVersion(v) {
  if (movingTo) return;
  movingTo = v;
  try {
    const r = await fetch("../" + v + "/app.js", { method: "HEAD", cache: "no-store" });
    if (r.ok) { location.replace(pageFor(API, v)); return; }
  } catch {}
  movingTo = "";
}
async function connect() {
  if (switchedOff) return; // until the page is opened again (D133)
  clearTimeout(retry);
  clearTimeout(hold);
  $("#status").hidden = false;
  if (polling) return startPolling();
  if (es) { es.close(); es = null; }
  const gen = ++connGen; // a newer connect wins over this one
  let a;
  try { a = await seal({ op: "events" }); } catch { return; }
  if (gen !== connGen || polling || !me) return;
  let heard = false;
  const u = API + "api/events?d=" + encodeURIComponent(me.id) + "&a=" + encodeURIComponent(a);
  es = new EventSource(u);
  es.onopen = () => {
    setStatus(true);
    clearTimeout(hold);
    hold = setTimeout(() => {
      if (heard) return;
      es.close();
      es = null;
      polling = true; // for as long as the page is open
      startPolling();
    }, 4000);
  };
  let order = Promise.resolve(); // messages handled in the order they came
  es.onmessage = (e) => {
    heard = true;
    order = order.then(async () => {
      let m;
      try { m = await unseal(e.data); } catch { return; }
      handle(m);
    });
  };
  es.onerror = async () => {
    clearTimeout(hold);
    setStatus(false);
    es.close();
    // A forgotten phone: the server refuses it; anything else, try again.
    try {
      const r = await fetch(API + "api/events?d=" + encodeURIComponent(me.id) + "&a=x");
      if (r.status === 401 && !(await r.text()).includes("refused")) return forgotten();
    } catch {}
    retry = setTimeout(connect, 2000);
  };
}
function startPolling() {
  const gen = ++pollGen; // a new loop ends the one before it
  let first = true;
  const next = async () => {
    if (gen !== pollGen || !me) return;
    try {
      const r = await fetch(API + "api/poll?d=" + encodeURIComponent(me.id) + "&a=" + encodeURIComponent(await seal({ op: "poll", first })));
      if (gen !== pollGen) return;
      if (r.status === 401 && !(await r.text()).includes("refused")) return forgotten();
      if (!r.ok) throw new Error(r.status);
      const { m } = await r.json();
      first = false;
      setStatus(true);
      for (const s of m || []) {
        try { handle(await unseal(s)); } catch {}
      }
      next();
    } catch {
      if (gen !== pollGen) return;
      setStatus(false);
      first = true;
      retry = setTimeout(next, 2000);
    }
  };
  next();
}
function forgotten() {
  localStorage.removeItem(KEY);
  if (!LOCAL) { try { if (lastAPI() === API) localStorage.removeItem(LAST); } catch {} }
  me = null;
  key = null;
  if (SUBTLE) keyStore("readwrite", (s) => s.delete(KEY)).catch(() => {});
  showPair(T.forgotten);
}
async function cmd(obj) {
  try {
    const r = await fetch(API + "api/cmd", {
      method: "POST",
      body: JSON.stringify({ d: me.id, m: await seal(obj) }),
    });
    return r.status;
  } catch { return 0; }
}
function watch() { return cmd({ op: "watch", pane: watching.pane, lines }); }

// --- agents ---------------------------------------------------------------
const MARK = { claude: "Cl", antigravity: "Ag", copilot: "Cp", codex: "Cx", opencode: "Oc", shell: ">_" };
const CLI = { claude: "Claude", antigravity: "Antigravity", copilot: "Copilot", codex: "Codex", opencode: "OpenCode" };
function label(a) {
  if (a.commander) return "🎙️ " + (a.name || "Commander"); // D224
  return a.name || (a.cli === "shell" ? T.terminal : CLI[a.cli] || a.cli);
}
function stateOf(a) { return a.state === "working" || a.state === "blocked" ? a.state : "idle"; }
function ago(since) {
  if (!since) return "";
  const s = Math.max(0, Date.now() / 1000 - since);
  if (s < 60) return T.now;
  if (s < 3600) return Math.floor(s / 60) + T.min;
  if (s < 86400) return Math.floor(s / 3600) + T.hour;
  return Math.floor(s / 86400) + T.day;
}
function stateText(a) {
  const env = a.env ? " · 🔑 " + a.env : ""; // the environment it runs with (D194)
  if (a.cli === "shell") return (a.cmd || T.terminal) + env;
  const t = ago(a.since);
  return T[stateOf(a)] + (t ? " · " + t : "") + env;
}
// agents is every agent; all is them and the terminals (D119), as agents
// with cli "shell".
function agents() {
  const out = [];
  for (const p of projects) for (const a of p.agents) out.push({ p, a });
  return out;
}
function shellsOf(p) {
  return (p.shells || []).map((x) => ({ pane: x.pane, cli: "shell", name: x.name, cmd: x.cmd, env: x.env, state: "idle" }));
}
function all() {
  const out = [];
  for (const p of projects) {
    for (const a of p.agents) out.push({ p, a });
    for (const a of shellsOf(p)) out.push({ p, a });
  }
  return out;
}
function find(pane) { return all().find((x) => x.a.pane === pane); }

// An agent that starts waiting for you while you look elsewhere: a banner,
// a buzz, and the count in the title.
let bannerPane = null;
function noticeWaiting() {
  let waiting = 0;
  for (const { p, a } of agents()) {
    const st = stateOf(a);
    if (st === "blocked") waiting++;
    const was = states.get(a.pane);
    states.set(a.pane, st);
    if (st === "blocked" && was && was !== "blocked" && (!watching || watching.pane !== a.pane || document.hidden)) {
      bannerPane = a.pane;
      const b = $("#banner");
      b.textContent = T.waits.replace("%s", label(a) + " · " + p.name);
      b.hidden = false;
      navigator.vibrate && navigator.vibrate([60, 60, 60]);
    }
  }
  if (bannerPane && !(find(bannerPane) && stateOf(find(bannerPane).a) === "blocked")) hideBanner();
  document.title = waiting ? `(${waiting}) i-mux` : "i-mux";
}
function hideBanner() { bannerPane = null; $("#banner").hidden = true; }
$("#banner").onclick = () => {
  const x = bannerPane && find(bannerPane);
  hideBanner();
  if (x) openAgent(x.p, x.a);
};

// --- views --------------------------------------------------------------
function only(id) {
  // A computer's wide window shows the list beside the screen (D157).
  const both = wide() && (id === "#list" || id === "#pane");
  for (const s of ["#pair", "#list", "#pane", "#locked", "#changes"]) $(s).hidden = !(s === id || both && (s === "#list" || s === "#pane"));
  if (id !== "#pane") setTyping(false);
  $("#more").hidden = $("#power").hidden = true;
  $("#controls").hidden = $("#watching").hidden = true;
}
function setTitle(title, sub) {
  $("#title").textContent = title;
  const s = $("#subtitle");
  s.textContent = sub || "";
  s.hidden = !sub;
}
function showPair(err) {
  only("#pair");
  $("#status").hidden = true; // nothing to be connected to yet
  $("#back").hidden = true;
  setTitle("i-mux");
  if (err) { const p = $("#pair-error"); p.textContent = err; p.hidden = false; }
}
function canManage() { return manage && !readOnly; }
function agentRow(p, a, withProject) {
  const st = stateOf(a);
  const line = el("div", "agent-line");
  const row = el("button", "agent st-" + st + (watching && watching.pane === a.pane ? " current" : ""));
  const mark = el("span", "mark " + a.cli, MARK[a.cli] || (a.cli || "?").slice(0, 2));
  const body = el("span", "body");
  const name = el("span", "name", label(a));
  if (a.name) name.append(el("small", "", a.cli === "shell" ? T.terminal : CLI[a.cli] || a.cli));
  else if (withProject) name.append(el("small", "", p.name));
  body.append(name, el("span", "sub", stateText(a)));
  row.append(mark, body);
  row.onclick = () => { tap(); openAgent(p, a); };
  line.append(row);
  if (canManage() || canChanges) {
    const more = el("button", "row-more", "⋯");
    more.setAttribute("aria-label", T.rename + ", " + T.close);
    more.onclick = () => { tap(); agentMenu(p, a); };
    line.append(more);
  } else line.append(el("span", "chev", "›"));
  return line;
}
function renderList(side) {
  const list = $("#list");
  if (!side) {
    only("#list");
    $("#back").hidden = true;
    $("#more").hidden = false; // the app's menu (D118)
    $("#power").hidden = readOnly || switchedOff; // phone access off (D133)
    listTitle();
    $("#pane").dataset.empty = T.choose_agent;
    $("#pane").classList.toggle("idle", !watching);
  }
  const scroll = list.scrollTop;
  list.replaceChildren();
  const everyone = agents();
  if (!all().length && !(canManage() && clis.length && projects.some((p) => p.pane))) {
    const e = el("div", "empty");
    e.append(el("span", "big", "⌁"), el("div", "", T.no_agents), el("small", "", T.no_agents_hint));
    list.append(e);
    return;
  }
  const count = { blocked: 0, working: 0, idle: 0 };
  for (const { a } of everyone) count[stateOf(a)]++;
  const sum = el("div", "summary");
  for (const st of ["blocked", "working", "idle"]) {
    if (!count[st]) continue;
    const c = el("span", "chip " + st);
    c.append(el("i"), el("b", "", String(count[st])), document.createTextNode(T[st]));
    sum.append(c);
  }
  list.append(sum);
  if (showTip()) list.prepend(tip());
  const waiting = everyone.filter(({ a }) => stateOf(a) === "blocked");
  if (waiting.length) {
    const g = el("div", "group attention");
    g.append(el("h3", "", T.needs_you));
    for (const { p, a } of waiting) g.append(agentRow(p, a, true));
    list.append(g);
  }
  for (const p of projects) {
    if (!p.agents.length && !shellsOf(p).length) continue;
    const box = el("div", "project");
    const h = el("div", "phead");
    // The project's name opens its menu: files, git, a new agent (D119).
    const pn = el("button", "pname", p.name);
    pn.onclick = () => { tap(); projectMenu(p); };
    h.append(pn);
    if (p.branch) h.append(el("span", "branch", "⎇ " + p.branch));
    h.append(el("span", "count", String(p.agents.length)));
    if (canFolders && p.session) {
      const files = el("button", "pfiles", T.files);
      files.onclick = () => { tap(); openFiles(p); };
      h.append(files);
    }
    if (canManage() && clis.length) {
      const add = el("button", "padd", "+");
      add.setAttribute("aria-label", T.new_agent);
      add.onclick = () => { tap(); newAgentMenu(p); };
      h.append(add);
    }
    box.append(h);
    // One that needs you is listed once, above (D116).
    for (const a of p.agents) if (stateOf(a) !== "blocked") box.append(agentRow(p, a, false));
    for (const a of shellsOf(p)) box.append(agentRow(p, a, false));
    list.append(box);
  }
  // Projects with no agent, with + to start one (D118).
  const empty = projects.filter((p) => !p.agents.length && !shellsOf(p).length && p.pane);
  if (empty.length && (canManage() || canFolders)) {
    const g = el("div", "group quiet");
    g.append(el("h3", "", T.no_agent_projects));
    for (const p of empty) {
      const row = el("div", "agent-line empty-project");
      const name = el("button", "pname", p.name);
      name.onclick = () => { tap(); projectMenu(p); };
      if (p.branch) name.append(el("small", "", "⎇ " + p.branch));
      row.append(name);
      if (canManage() && clis.length) {
        const add = el("button", "padd", "+");
        add.setAttribute("aria-label", T.new_agent);
        add.onclick = () => { tap(); newAgentMenu(p); };
        row.append(add);
      }
      g.append(row);
    }
    list.append(g);
  }
  list.scrollTop = scroll;
}
function openAgent(p, a) {
  if (bannerPane === a.pane) hideBanner();
  const first = !watching;
  watching = { pane: a.pane };
  hist = null;
  $("#history").replaceChildren();
  $("#history").hidden = true;
  lines = 0;
  lastText = drawn = "";
  expanded = false;
  $("#screen").replaceChildren();
  $("#choices").hidden = true;
  compact(false);
  stick = true;
  watch();
  showPane();
  if (first) history.pushState({ pane: a.pane }, "");
}
function showPane() {
  only("#pane");
  $("#pane").classList.remove("idle");
  if (wide()) renderList(true); // the list beside it, this agent marked (D157)
  $("#back").hidden = false;
  $("#more").hidden = !(canManage() || canChanges || canFolders);
  renderAsk();
  const x = watching && find(watching.pane);
  const shell = !!(x && x.a.cli === "shell");
  // Earlier lines: the screen's scrollback (D110). On the alternate screen
  // there is none and a swipe scrolls the program (D209): renderScreen hides
  // the button; the whole conversation is in ⋯ (D126).
  $("#earlier").textContent = T.earlier;
  $("#attach").hidden = shell; // photos go to agents
  $("#prompts").hidden = shell; // so do the quick prompts
  text.placeholder = shell ? T.command : T.message;
  showHint();
  $("#earlier").hidden = lines >= 500;
  $("#controls").hidden = readOnly;
  $("#watching").hidden = !readOnly;
  updatePaneTitle();
}
function updatePaneTitle() {
  const x = watching && find(watching.pane);
  if (!x) { setTitle("i-mux", ""); return; }
  const list = all();
  const at = list.findIndex((y) => y.a.pane === watching.pane);
  setTitle(label(x.a), x.p.name + " · " + stateText(x.a) + (list.length > 1 ? " · " + (at + 1) + "/" + list.length : ""));
}
function leave() {
  watching = null;
  lines = 0;
  drawn = "";
  $("#screen").replaceChildren();
  renderList();
}
$("#back").onclick = () => history.back();
$("#more").onclick = () => {
  tap();
  if (views.length) return;
  if (!watching) return appMenu();
  const x = find(watching.pane);
  if (x) agentMenu(x.p, x.a);
};
addEventListener("popstate", () => {
  const top = views[views.length - 1];
  if (top && unsaved(top) && !confirm(T.discard_edits)) {
    history.pushState({ view: views.length }, "");
    return;
  }
  if (views.length) {
    views.pop();
    if (views.length) return renderView();
    return watching ? showPane() : renderList();
  }
  if (watching) leave();
});
setInterval(() => {
  if (document.hidden || !projects.length || locked || views.length) return;
  if (watching) { updatePaneTitle(); if (wide()) renderList(true); } else renderList();
}, 30000);

// --- the screen: SGR colours into spans (no inline styles in HTML; the
// CSSOM is allowed by the CSP) --------------------------------------------
const BASE = ["#484f58", "#ff7b72", "#3fb950", "#d29922", "#58a6ff", "#bc8cff", "#39c5cf", "#b1bac4",
  "#6e7681", "#ffa198", "#56d364", "#e3b341", "#79c0ff", "#d2a8ff", "#56d4dd", "#ffffff"];
function c256(n) {
  if (n < 16) return BASE[n];
  if (n < 232) { n -= 16; const l = [0, 95, 135, 175, 215, 255]; return `rgb(${l[Math.floor(n / 36)]},${l[Math.floor(n / 6) % 6]},${l[n % 6]})`; }
  const g = 8 + (n - 232) * 10; return `rgb(${g},${g},${g})`;
}
const FONT = "imux-phone-font";
let scale = Math.min(2.5, Math.max(0.5, parseFloat(localStorage.getItem(FONT)) || 1));
let lastScreen = null, lastText = "", stick = true, drawn = "";
// The view (D116): "wrap" keeps the text readable and wraps the lines at
// the phone's width; "fit" shrinks the whole screen to the width (D110).
// "-2" (D209): swipes in a row read as a double tap and saved the whole
// screen by mistake; the readable view is everyone's again once.
const VIEW = "imux-phone-view-2";
let view = (() => { try { return localStorage.getItem(VIEW) === "fit" ? "fit" : "wrap"; } catch { return "wrap"; } })();
function fontSize(sc) {
  if (view === "wrap") return Math.max(8, Math.min(24, 12 * scale));
  const wrap = $("#screen-wrap");
  const fit = (wrap.clientWidth - 16) / (Math.max(sc.w, 20) * 0.6);
  return Math.max(6, Math.min(22, fit * scale));
}
const SGR = /\x1b\[[0-9;:]*m/g;
// A line of only borders; half blocks and half lines count, as Copilot
// draws its input box with them (╻▄▄▄…, ╹▀▀▀…).
const RULE = /^\s*[╭╮╰╯┌┐└┘├┤┬┴┼─━═╔╗╚╝╌┄┈┅┉▔▁▂▃▄▅▆▇█▀╴╵╶╷╸╹╺╻╼╽╾╿-]{8,}\s*$/u;
const BOXED = /^\s*[│┃]/u;
const RIGHT = /(?:[ \t]|\x1b\[[0-9;:]*m)*[│┃](?:[ \t]|\x1b\[[0-9;:]*m)*$/u;
// A border that ends a line after padding (Copilot's right edge ┃).
const EDGE = /(?:\x1b\[[0-9;:]*m)*(?:[ \t](?:\x1b\[[0-9;:]*m)*){2,}[│┃](?:[ \t]|\x1b\[[0-9;:]*m)*$/u;
const TRAIL = /(?:[ \t]|\x1b\[[0-9;:]*m)+$/u;
// tidy readies a line for wrapping: no trailing blanks, and a box's line
// without its right border and padding (their colours kept).
function tidy(line) {
  const keep = (m) => (m.match(SGR) || []).join("");
  if (BOXED.test(line.replace(SGR, "")) && RIGHT.test(line)) line = line.replace(RIGHT, keep);
  else if (EDGE.test(line)) line = line.replace(EDGE, keep);
  return line.replace(TRAIL, keep);
}
// A selection on the screen holds it still: the next one waits for it.
function selecting() {
  const sel = document.getSelection();
  return sel && !sel.isCollapsed && $("#screen").contains(sel.anchorNode);
}
document.addEventListener("selectionchange", () => {
  if (!selecting() && lastScreen && watching) renderScreen(lastScreen);
});
function renderScreen(sc) {
  lastScreen = sc;
  $("#earlier").hidden = !!sc.alt || lines >= 500; // D209
  if (histOn(sc)) { if (stick) loadHistory(); } else if (!$("#history").hidden) $("#history").hidden = true;
  if (selecting()) return;
  const pre = $("#screen");
  const wrap = $("#screen-wrap");
  const size = fontSize(sc);
  const key = view + "|" + size + "|" + sc.text;
  if (key === drawn) return; // nothing changed: keep the DOM (and any selection)
  drawn = key;
  pre.style.fontSize = size + "px";
  $("#history").style.fontSize = size + "px"; // the conversation above, in the same size (D209)
  pre.className = view;
  const frag = document.createDocumentFragment();
  let st = {};
  let buf = "";
  let line = null;
  const flush = () => {
    if (!buf) return;
    const s = document.createElement("span");
    let fg = st.fg, bg = st.bg;
    if (st.rev) [fg, bg] = [bg || "var(--term-bg)", fg || "var(--term-fg)"];
    if (fg) s.style.color = fg;
    if (bg) s.style.backgroundColor = bg;
    if (st.bold) s.style.fontWeight = "700";
    if (st.dim) s.style.opacity = "0.6";
    if (st.italic) s.style.fontStyle = "italic";
    if (st.under) s.style.textDecoration = "underline";
    s.textContent = buf;
    line.append(s);
    buf = "";
  };
  const re = /\x1b\[([0-9;:]*)m|\x1b\[[0-9;?]*[A-Za-z]|\x1b[()][A-Za-z0-9]|([^\x1b]+)/g;
  for (let text of sc.text.split("\n")) {
    const plain = text.replace(SGR, "");
    line = el("div", RULE.test(plain) ? "ln rule" : "ln");
    if (view === "wrap") text = tidy(text);
    if (!plain) line.textContent = "\u200b"; // an empty line keeps its height
    let m;
    re.lastIndex = 0;
    while ((m = re.exec(text))) {
      if (m[2] !== undefined) { buf += m[2]; continue; }
      if (m[1] === undefined) continue;
      flush();
      const p = m[1] === "" ? [0] : m[1].split(/[;:]/).map((x) => parseInt(x || "0", 10));
      for (let i = 0; i < p.length; i++) {
        const c = p[i];
        if (c === 0) st = {};
        else if (c === 1) st.bold = true;
        else if (c === 2) st.dim = true;
        else if (c === 3) st.italic = true;
        else if (c === 4) st.under = true;
        else if (c === 7) st.rev = true;
        else if (c === 22) st.bold = st.dim = false;
        else if (c === 23) st.italic = false;
        else if (c === 24) st.under = false;
        else if (c === 27) st.rev = false;
        else if (c >= 30 && c <= 37) st.fg = BASE[c - 30];
        else if (c >= 90 && c <= 97) st.fg = BASE[c - 82];
        else if (c >= 40 && c <= 47) st.bg = BASE[c - 40];
        else if (c >= 100 && c <= 107) st.bg = BASE[c - 92];
        else if (c === 39) st.fg = undefined;
        else if (c === 49) st.bg = undefined;
        else if ((c === 38 || c === 48) && p[i + 1] === 5) { st[c === 38 ? "fg" : "bg"] = c256(p[i + 2] || 0); i += 2; }
        else if ((c === 38 || c === 48) && p[i + 1] === 2) { st[c === 38 ? "fg" : "bg"] = `rgb(${p[i + 2] | 0},${p[i + 3] | 0},${p[i + 4] | 0})`; i += 4; }
      }
    }
    flush();
    frag.append(line);
  }
  pre.replaceChildren(frag);
  if (stick) wrap.scrollTop = wrap.scrollHeight;
  if (sc.text !== lastText) { lastText = sc.text; renderChoices(sc.text); }
}
$("#screen-wrap").addEventListener("scroll", () => {
  const w = $("#screen-wrap");
  stick = w.scrollTop + w.clientHeight >= w.scrollHeight - 24;
  $("#bottom").hidden = stick;
}, { passive: true });

$("#bottom").onclick = () => { const w = $("#screen-wrap"); stick = true; w.scrollTop = w.scrollHeight; };

// --- D209: an agent's conversation above its full-screen screen --------------
// On the alternate screen the engine keeps no lines: the conversation, read
// from the agent's session file, goes above the live screen, and the page
// scrolls it under the finger. Read on opening, then at most every 15 s
// while the view is at the bottom, so nothing moves while the user reads.
function histOn(sc) {
  const x = canConv && sc && sc.alt && watching && find(watching.pane);
  return !!(x && x.a.cli !== "shell");
}
async function loadHistory() {
  const pane = watching && watching.pane;
  if (!pane || (hist && hist.pane === pane && (hist.busy || Date.now() - hist.at < 15000))) return;
  const h = hist && hist.pane === pane ? hist : { pane, at: 0, conv: null };
  hist = h;
  h.busy = true;
  const [code, m] = await cmdReply({ op: "conversation", pane });
  h.busy = false;
  h.at = Date.now();
  if (hist !== h || !watching || watching.pane !== pane) return;
  if (code === 200 && m && m.conversation) h.conv = m.conversation;
  if (stick) drawHistory();
}
function drawHistory() {
  const box = $("#history");
  const x = watching && find(watching.pane);
  if (!hist || !hist.conv || !x) return;
  box.replaceChildren(termNodes(hist.conv));
  box.hidden = false;
  if (stick) { const w = $("#screen-wrap"); w.scrollTop = w.scrollHeight; }
}

function rescale(by) {
  tap();
  scale = Math.min(2.5, Math.max(0.5, Math.round(scale * by * 100) / 100));
  localStorage.setItem(FONT, String(scale));
  if (lastScreen) renderScreen(lastScreen);
}
$("#smaller").onclick = () => rescale(1 / 1.15);
$("#larger").onclick = () => rescale(1.15);
$("#earlier").onclick = () => { tap(); earlierLines(); };
function earlierLines() {
  lines = Math.min(500, lines + 200);
  $("#earlier").hidden = lines >= 500;
  stick = false;
  watch();
};
addEventListener("resize", () => { if (lastScreen && watching) renderScreen(lastScreen); });

// Quick answers: the agent's numbered choices as large buttons.
// While it asks, only the answers show (D116); a button opens the rest.
let expanded = false;
function compact(asking) {
  const f = $("#controls");
  f.classList.toggle("asking", asking && !expanded);
  $("#expand").hidden = !(asking && !expanded);
  if (!f.classList.contains("asking")) requestAnimationFrame(fadeKeys);
}
$("#expand").onclick = () => { tap(); expanded = true; compact(true); };
function renderChoices(text) {
  const box = $("#choices");
  // i-mux's own question comes first (D229).
  const cs = readOnly || askOf() ? [] : choices(text);
  box.replaceChildren();
  box.hidden = !cs.length;
  if (!cs.length) expanded = false;
  compact(cs.length > 0);
  for (const c of cs) {
    const b = el("button", c.current ? "current" : "");
    b.append(el("b", "", String(c.n)), el("span", "", c.label));
    b.onclick = () => { tap(); send({ keys: [String(c.n)] }); };
    box.append(b);
  }
}

// --- D229: the Commander's question ------------------------------------------
// askOf is the question i-mux asks for the Commander shown, or null.
function askOf() {
  const x = watching && find(watching.pane);
  return (x && !readOnly && x.a.ask) || null;
}
let askShown = ""; // the question drawn: its id and hash
// renderAsk shows it, its words as text only, with No first.
function renderAsk() {
  const box = $("#ask"), q = askOf();
  const is = q ? q.id + q.hash : "";
  if (is === askShown) return;
  askShown = is;
  box.replaceChildren();
  box.hidden = !q;
  if (lastText) renderChoices(lastText);
  if (!q) return;
  box.append(el("h3", "", q.title));
  for (const l of q.text || []) box.append(el("p", "", l));
  const row = el("div", "choices");
  [q.no, ...(q.choices || [])].forEach((name, i) => {
    const b = el("button", i ? "" : "current");
    b.append(el("span", "", name));
    b.onclick = () => { tap(); answerAsk(q, i - 1, box); };
    row.append(b);
  });
  box.append(row, el("small", "", T.ask_signed));
}
// answerAsk answers question q with choice n (-1: No). A yes is signed with
// this phone's passkey, for that question and that choice only.
async function answerAsk(q, n, box) {
  const what = { pane: watching.pane, ask: q.id, prompt: q.hash, choice: n };
  const buttons = box.querySelectorAll("button");
  buttons.forEach((b) => (b.disabled = true));
  let code = 0;
  try {
    let cred;
    if (n >= 0) {
      const [c, m] = await cmdReply(Object.assign({ op: "ask-challenge" }, what));
      code = c;
      if (c === 200) cred = await signed(m);
    }
    if (n < 0 || cred) code = await cmd(Object.assign({ op: "ask-answer" }, what, cred ? { cred } : {}));
  } catch { code = -1; } // Face ID cancelled
  if (code === 204) { toast(T.done); return; }
  buttons.forEach((b) => (b.disabled = false));
  if (code === 423) { connect(); return; }
  toast(code === 0 ? T.send_offline : code === 409 || code === 404 ? T.ask_gone : code === 428 ? T.commander_lock : T.ask_failed, 4000);
}

// --- input ----------------------------------------------------------------
// MAX_TEXT is the longest message the computer takes, in bytes (D222).
const MAX_TEXT = 16000;
const bytes = (s) => new TextEncoder().encode(s).length;
// send sends a message or keys; true when it arrived.
async function send(what) {
  if (!watching) return false;
  if (what.text && bytes(what.text) > MAX_TEXT) { toast(T.too_long, 5000); return false; }
  stick = true;
  const code = await cmd(Object.assign({ op: "send", pane: watching.pane }, what));
  if (code === 204) return true;
  if (code === 423) { connect(); return false; }
  toast(code === 0 ? T.send_offline : code === 403 ? T.send_readonly : code === 404 ? T.send_gone : code === 413 ? T.too_long : T.send_failed, code === 413 ? 5000 : 2200);
  return false;
}
let toastTimer = null;
function toast(msg, ms = 2200) {
  const t = $("#toast");
  t.textContent = msg;
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, ms);
}
for (const b of document.querySelectorAll("[data-key]")) {
  b.onclick = () => { tap(); send({ keys: [b.dataset.key] }); };
}
const text = $("#text");
function grow() { text.style.height = "auto"; text.style.height = Math.min(text.scrollHeight, 132) + "px"; }
text.addEventListener("input", grow);
text.addEventListener("keydown", (e) => {
  // Enter sends; Shift+Enter (a hardware keyboard) is a new line.
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); $("#say").requestSubmit(); }
});
$("#say").onsubmit = (e) => {
  e.preventDefault();
  if (!watching) return;
  tap();
  if (!text.value) { send({ keys: ["Enter"] }); return; }
  // The box empties only once the message arrived: one not sent stays (D222).
  const msg = text.value;
  if (bytes(msg) > MAX_TEXT) { toast(T.too_long, 5000); return; }
  text.value = "";
  grow();
  send({ text: msg.replace(/\r?\n/g, " "), keys: ["Enter"] }).then((ok) => {
    if (!ok && !text.value) { text.value = msg; grow(); }
  });
};


// --- D111: quick prompts --------------------------------------------------
const PROMPTS = "imux-phone-prompts";
const DEFAULTS = TR
  ? ["Devam et", "Testleri çalıştır", "Ne yaptığını kısaca özetle", "Değişiklikleri commit et"]
  : ["Continue", "Run the tests", "Summarize what you did", "Commit the changes"];
function prompts() {
  try { const p = JSON.parse(localStorage.getItem(PROMPTS)); if (Array.isArray(p)) return p; } catch {}
  return DEFAULTS.slice();
}
function savePrompts(p) { localStorage.setItem(PROMPTS, JSON.stringify(p.slice(0, 30))); renderPrompts(); }
function renderPrompts() {
  const box = $("#prompts");
  box.replaceChildren();
  for (const p of prompts()) {
    const b = el("button", "", p);
    let held = null, long = false;
    b.addEventListener("pointerdown", () => {
      long = false;
      held = setTimeout(() => {
        long = true;
        navigator.vibrate && navigator.vibrate(20);
        if (confirm(T.prompt_remove.replace("%s", p))) savePrompts(prompts().filter((x) => x !== p));
      }, 550);
    });
    for (const ev of ["pointerup", "pointerleave", "pointercancel"]) b.addEventListener(ev, () => clearTimeout(held));
    b.addEventListener("contextmenu", (e) => e.preventDefault());
    b.onclick = () => { if (long) return; tap(); send({ text: p, keys: ["Enter"] }); };
    box.append(b);
  }
  const add = el("button", "add", "+");
  add.setAttribute("aria-label", T.prompt_saved);
  add.onclick = () => {
    const v = text.value.trim().replace(/\s+/g, " ");
    if (!v) return toast(T.prompt_add);
    if (!prompts().includes(v)) savePrompts([...prompts(), v]);
    tap();
    toast(T.prompt_saved);
  };
  box.append(add);
}

// --- D111: swipe to the next or previous agent ------------------------------
let touch = null;
function onTouchStart(e) {
  const t = e.touches[0];
  touch = e.touches.length === 1 ? { x: t.clientX, y: t.clientY, at: Date.now(), header: !!e.target.closest("header") } : null;
}
function onTouchEnd(e) {
  if (!touch || !watching) return;
  const t = e.changedTouches[0];
  const dx = t.clientX - touch.x, dy = t.clientY - touch.y;
  const quick = Date.now() - touch.at < 600;
  const wrap = $("#screen-wrap");
  const flat = wrap.scrollWidth <= wrap.clientWidth + 2;
  const from = touch;
  touch = null;
  if (!quick || Math.abs(dx) < 70 || Math.abs(dy) > 45 || !(from.header || flat)) return;
  const list = all();
  const at = list.findIndex((y) => y.a.pane === watching.pane);
  if (at < 0 || list.length < 2) return;
  const next = list[(at + (dx < 0 ? 1 : -1) + list.length) % list.length];
  const pane = $("#pane");
  pane.classList.remove("slide-l", "slide-r");
  void pane.offsetWidth;
  pane.classList.add(dx < 0 ? "slide-l" : "slide-r");
  tap();
  openAgent(next.p, next.a);
}
for (const t of [$("#pane"), $("header")]) {
  t.addEventListener("touchstart", onTouchStart, { passive: true });
  t.addEventListener("touchend", onTouchEnd, { passive: true });
}

// --- D111, D116: a double tap switches between readable and the whole screen
// Only taps count (D209): a swipe that scrolls ends with a touchend too, and
// two swipes in a row turned the view to the whole screen.
let lastTap = 0, tapFrom = null;
$("#screen-wrap").addEventListener("touchstart", (e) => {
  const t = e.touches[0];
  tapFrom = e.touches.length === 1 ? { x: t.clientX, y: t.clientY, at: Date.now() } : null;
}, { passive: true });
$("#screen-wrap").addEventListener("touchend", (e) => {
  if (e.changedTouches.length !== 1) return;
  const t = e.changedTouches[0], from = tapFrom;
  tapFrom = null;
  if (!from || Math.abs(t.clientX - from.x) > 10 || Math.abs(t.clientY - from.y) > 10 || Date.now() - from.at > 300) {
    lastTap = 0;
    return;
  }
  const now = Date.now();
  if (now - lastTap < 300) {
    lastTap = 0;
    view = view === "wrap" ? "fit" : "wrap";
    try { localStorage.setItem(VIEW, view); } catch {}
    if (lastScreen) renderScreen(lastScreen);
    toast(view === "wrap" ? T.wrapped : T.fit);
  } else lastTap = now;
}, { passive: true });

// --- D111: the home-screen tip, once ----------------------------------------
const TIP = "imux-phone-tip";
function standalone() {
  return navigator.standalone === true || matchMedia("(display-mode: standalone)").matches;
}
function showTip() { return !standalone() && !localStorage.getItem(TIP); }
function tip() {
  const box = el("div", "tip");
  const s = el("span");
  s.innerHTML = /iPhone|iPad|iPod/.test(navigator.userAgent) ? T.tip_ios : T.tip_other; // our own text, with <b>
  const ok = el("button", "", T.ok);
  ok.onclick = () => { localStorage.setItem(TIP, "1"); box.remove(); };
  box.append(s, ok);
  return box;
}

// --- D116: managing the agents ---------------------------------------------
function openSheet(title, sections) {
  $("#sheet-title").textContent = title;
  const body = $("#sheet-body");
  body.replaceChildren();
  for (const sec of sections) {
    if (sec.title) body.append(el("div", "sheet-sub", sec.title));
    const box = el("div", "sheet-group" + (sec.row ? " row" : ""));
    for (const it of sec.items) {
      if (it.node) { box.append(it.node); continue; }
      const b = el("button", "sheet-item" + (it.danger ? " danger" : "") + (it.on ? " on" : "") + (it.toggle ? " toggle" : ""));
      if (it.mark) b.append(el("span", "mark small " + it.mark, MARK[it.mark] || it.mark.slice(0, 2)));
      const text = el("span", "sheet-text", it.label);
      if (it.note) text.append(el("small", "", it.note));
      b.append(text);
      // A setting is a switch: its name, and on or off at its right.
      if (it.toggle) {
        b.append(el("span", "switch"));
        b.setAttribute("role", "switch");
        b.setAttribute("aria-checked", it.on ? "true" : "false");
      }
      if (it.disabled) b.disabled = true;
      else b.onclick = () => { tap(); closeSheet(); it.run(); };
      box.append(b);
    }
    body.append(box);
  }
  $("#sheet").hidden = false;
}
function closeSheet() { $("#sheet").hidden = true; }
$("#sheet-cancel").onclick = closeSheet;
$("#sheet").addEventListener("click", (e) => { if (e.target.id === "sheet") closeSheet(); });

function agentMenu(p, a) {
  const others = canManage() && a.cli !== "shell" ? clis.filter((c) => c.id !== a.cli) : [];
  const sections = [];
  // The project's files at hand from its agent (D126).
  const look = [];
  if (canFolders && p.session) look.push({ label: "▤  " + T.files, run: () => openFiles(p) }, { label: "⎇  " + T.git, run: () => openGit(p) });
  if (canChanges && p.session) look.push({ label: "±  " + T.changes, run: () => openChanges(p) });
  if (canConv && a.cli !== "shell") look.push({ label: "☰  " + T.earlier_msgs, run: () => openConversation(p, a) });
  if (look.length) sections.push({ items: look });
  if (!canManage()) return openSheet(label(a) + " · " + p.name, sections);
  if (others.length) {
    sections.push({ title: T.continue_in, row: true, items: others.map((c) => ({
      label: c.name, mark: c.id, run: () => act({ act: "switch", pane: a.pane, cli: c.id }),
    })) });
  }
  if (canEnvs) {
    sections.push({ items: [{ label: "🔑  " + T.env, note: a.env || T.env_none, run: () => envMenu(p, a) }] });
  }
  sections.push({ items: [
    { label: T.rename, run: () => {
      const name = prompt(T.rename_prompt, a.name || (a.commander ? "Commander" : label(a)));
      if (name && name.trim()) act({ act: "rename", pane: a.pane, name: name.trim().slice(0, 60) });
    } },
    { label: T.close, danger: true, run: () => {
      if (!confirm(T.close_confirm.replace("%s", label(a) + " · " + p.name))) return;
      act({ act: "close", pane: a.pane }).then((ok) => {
        if (ok && watching && watching.pane === a.pane) history.back();
      });
    } },
  ] });
  openSheet(label(a) + " · " + p.name, sections);
}
// newAgentMenu opens an agent; as: as the Commander (D233), off each time.
function newAgentMenu(p, as) {
  const list = as ? clis.filter((c) => c.commander) : clis;
  const sections = [...commanderSwitch(p, as), { items: list.map((c) => ({
    label: c.name, mark: c.id,
    run: () => act({ act: "new", pane: p.pane || p.agents[0].pane, cli: c.id, ...(as && { commander: true }) }, { 428: T.commander_lock }),
  })) }];
  if (!as) sections.push({ items: [{ label: T.new_terminal, mark: "shell", run: () => newTerminal(p) }] });
  openSheet(T.new_agent + " · " + p.name, sections);
}
// commanderSwitch is the menu's switch for the Commander (D229, D233): from a
// phone locked with a passkey only; on one without, it sets the lock first.
function commanderSwitch(p, as) {
  if (!canCommand || !clis.some((c) => c.commander)) return [];
  const it = { label: T.as_commander, toggle: true, on: !!as, run: () => newAgentMenu(p, !as) };
  if (!hasLock) {
    const no = lockSupport();
    it.note = no ? T.commander_https : T.commander_lock;
    it.disabled = !!no;
    it.run = async () => { await lockOn(); newAgentMenu(p, hasLock); };
  }
  return [{ items: [it] }];
}
// act asks the server to do it; true when it did. why: what to say for
// an answer of the action's own (status → text).
async function act(what, why) {
  toast(T.doing, 30000);
  const code = await cmd(Object.assign({ op: "act" }, what));
  if (code === 204) { toast(T.done); return true; }
  if (code === 423) { connect(); return false; }
  toast((why && why[code]) || (code === 0 ? T.send_offline : code === 403 ? T.send_readonly : code === 404 ? T.send_gone : T.act_failed));
  return false;
}

// --- D194: an environment, by name, from the phone ---------------------------
// envMenu lists the computer's environments, by name only (their values
// never leave it), the one the pane runs with marked.
async function envMenu(p, a) {
  const [code, m] = await cmdReply({ op: "envs" });
  if (code === 423) { connect(); return; }
  if (code !== 200 || !m) { toast(code === 0 ? T.send_offline : code === 403 ? T.send_readonly : T.act_failed); return; }
  const names = Array.isArray(m.envs) ? m.envs : [];
  const sections = [{ items: names.length
    ? names.map((n) => ({ label: "🔑  " + n, note: n === a.env ? T.env_in_use : "", on: n === a.env, run: () => applyEnv(p, a, n) }))
    : [{ label: T.env_empty, disabled: true }] }];
  if (a.env) sections.push({ items: [{ label: T.env_remove, danger: true, run: () => applyEnv(p, a, "") }] });
  openSheet("🔑 " + label(a) + " · " + p.name, sections);
}
// applyEnv gives the pane environment name ("" removes its own): an agent
// restarts with it, so it asks first, as the computer does (D84).
function applyEnv(p, a, name) {
  if (a.cli !== "shell") {
    const who = label(a) + " · " + p.name;
    let q = (name ? T.env_ask : T.env_ask_clear).replace("%e", () => name || a.env).replace("%a", () => who);
    if (stateOf(a) === "working") q += "\n\n" + T.env_working;
    if (!confirm(q)) return;
  }
  act({ act: "env", pane: a.pane, name }, { 422: T.env_gone });
}

// --- D116: the hints, once ---------------------------------------------------
const HINT = "imux-phone-hint";
function showHint() {
  const h = $("#hint");
  try { if (localStorage.getItem(HINT)) { h.hidden = true; return; } } catch {}
  h.querySelector("span").innerHTML = T.hint; // our own text, with <b>
  h.hidden = false;
}
$("#hint button").onclick = () => {
  try { localStorage.setItem(HINT, "1"); } catch {}
  $("#hint").hidden = true;
};

// --- D116: the key bar fades while more keys are to its right ---------------
function fadeKeys() {
  const k = $("#keys");
  k.classList.toggle("more", k.scrollLeft + k.clientWidth < k.scrollWidth - 4);
}
$("#keys").addEventListener("scroll", fadeKeys, { passive: true });
addEventListener("resize", fadeKeys);

// --- D117, D118: the app's menu ----------------------------------------------
// cmdReply sends a command whose answer is sealed: [status, message].
async function cmdReply(obj) {
  try {
    const r = await fetch(API + "api/cmd", {
      method: "POST",
      body: JSON.stringify({ d: me.id, m: await seal(obj) }),
    });
    if (r.status !== 200) return [r.status, null];
    const { m } = await r.json();
    return [200, await unseal(m)];
  } catch { return [0, null]; }
}
const IOS = /iPhone|iPad|iPod/.test(navigator.userAgent);
function pushSupport() {
  if (!isSecureContext || !("serviceWorker" in navigator)) return T.need_https;
  if (!("PushManager" in window)) return IOS && !standalone() ? T.need_home : T.need_https;
  return "";
}
function lockSupport() {
  return isSecureContext && window.PublicKeyCredential ? "" : T.need_https;
}
function appMenu() {
  const items = [];
  if (vapid) {
    const why = pushSupport();
    items.push(why
      ? { label: T.notifications, note: why, toggle: true, disabled: true }
      : { label: T.notifications, note: T.notif_when, toggle: true, on: pushOn, run: () => (pushOn ? pushOff() : pushOnNow()) });
    if (!why && pushOn) items.push({ label: T.done_too, toggle: true, on: !(me && me.noDone), run: toggleDone });
  }
  const lw = lockSupport();
  items.push(lw && !hasLock
    ? { label: T.lock, note: lw, toggle: true, disabled: true }
    : { label: T.lock, toggle: true, on: hasLock, run: () => (hasLock ? lockOff() : lockOn()) });
  const more = [];
  if (canLimits) more.push({ label: T.limits, run: showLimits });
  if (approveOn !== null && !readOnly) {
    more.push({ label: T.approve, note: T.approve_note, toggle: true, on: approveOn, run: toggleApprove });
  }
  const secs = [{ items }];
  if (more.length) secs.push({ items: more });
  openSheet(T.menu, secs);
}

// --- D133: phone access off ----------------------------------------------------
$("#power").onclick = async () => {
  tap();
  if (!confirm(T.off_confirm.replace("%s", (me && me.computer) || "i-mux"))) return;
  const code = await cmd({ op: "off" });
  if (code === 423) return connect();
  if (code !== 204) return toast(T.act_failed);
  switchedOff = true;
  clearTimeout(retry);
  clearTimeout(hold);
  pollGen++;
  if (es) { es.close(); es = null; }
  setStatus(false);
  $("#power").hidden = true;
  const o = $("#offline");
  o.textContent = T.off_done;
  o.hidden = false;
};

// --- D117: notifications ------------------------------------------------------
// On GitHub Pages every computer has a service worker of its own (D136): a
// subscription is one push key's, and each computer has its own. ../sw.js,
// the newest release's, with the scope ../c/<room>/ and this computer's page
// in its address, which a tap opens.
function swScope(api) {
  return new URL("../c/" + (api || API).split("/").filter(Boolean).pop() + "/", location.href).href;
}
async function swReady() {
  if (LOCAL) {
    await navigator.serviceWorker.register("sw.js");
    return navigator.serviceWorker.ready;
  }
  const sw = new URL("../sw.js?u=" + encodeURIComponent(pageFor(API, PAGE_V)), location.href).href;
  const reg = await navigator.serviceWorker.register(sw, { scope: swScope() });
  return new Promise((ok) => {
    const w = reg.installing || reg.waiting;
    if (reg.active || !w) return ok(reg);
    w.addEventListener("statechange", () => { if (w.state === "activated" || w.state === "redundant") ok(reg); });
  });
}
function swReg() {
  return LOCAL ? navigator.serviceWorker.getRegistration() : navigator.serviceWorker.getRegistration(swScope());
}
async function pushOnNow() {
  try {
    if ((await Notification.requestPermission()) !== "granted") return toast(T.notif_denied, 4000);
    const reg = await swReady();
    let sub = await reg.pushManager.getSubscription();
    if (!sub) sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64uDecode(vapid) });
    const code = await cmd({ op: "push", push: subscription(sub) });
    if (code !== 204) throw new Error(code);
    pushOn = true;
    if (me) { me.many = computers().length > 1; keep(); }
    keepAnswers();
    toast(T.notif_done);
  } catch { toast(T.send_failed); }
}
async function pushOff() {
  try {
    const reg = await swReg();
    const sub = reg && (await reg.pushManager.getSubscription());
    if (sub) await sub.unsubscribe();
  } catch {}
  if ((await cmd({ op: "push" })) === 204) { pushOn = false; toast(T.notif_stopped); }
}
// A tap on a notification: the agent it names (#a=…, or a message).
function openPending() {
  const x = find(pendingOpen);
  if (!x) return false;
  pendingOpen = null;
  views.length = 0;
  closeSheet();
  openAgent(x.p, x.a);
  return true;
}
if (params.get("a")) { pendingOpen = params.get("a"); cleanURL(); }
if ("serviceWorker" in navigator) {
  navigator.serviceWorker.addEventListener("message", (e) => {
    if (e.data && e.data.open) { pendingOpen = e.data.open; if (projects.length && !locked) openPending(); }
  });
}

// --- D117: the lock -----------------------------------------------------------
function showLocked() {
  locked = true;
  closeSheet();
  only("#locked");
  $("#back").hidden = true;
  setTitle("i-mux");
  $("#lock-error").hidden = true;
}
async function lockOn() {
  try {
    const [code, m] = await cmdReply({ op: "lock-challenge" });
    if (code !== 200) throw new Error(code);
    const cred = await navigator.credentials.create({ publicKey: {
      challenge: b64uDecode(m.challenge),
      rp: { name: "i-mux", id: location.hostname },
      user: { id: enc.encode(me.id), name: "i-mux", displayName: "i-mux" },
      pubKeyCredParams: [{ type: "public-key", alg: -7 }, { type: "public-key", alg: -257 }],
      authenticatorSelection: { authenticatorAttachment: "platform", userVerification: "required", residentKey: "discouraged" },
      attestation: "none",
      timeout: 60000,
    } });
    const r = cred.response;
    const code2 = await cmd({ op: "lock-set", cred: {
      id: b64uEncode(new Uint8Array(cred.rawId)),
      key: b64uEncode(new Uint8Array(r.getPublicKey())),
      alg: r.getPublicKeyAlgorithm(),
      client: b64uEncode(new Uint8Array(r.clientDataJSON)),
      auth: b64uEncode(new Uint8Array(r.getAuthenticatorData())),
    } });
    if (code2 !== 204) throw new Error(code2);
    hasLock = true;
    toast(T.lock_done, 3000);
  } catch { toast(T.lock_failed); }
}
async function lockOff() {
  if ((await cmd({ op: "lock-off" })) === 204) { hasLock = false; toast(T.lock_removed); }
}
// signed is the passkey's signature of the computer's challenge m, after
// Face ID, a fingerprint or the phone's PIN.
async function signed(m) {
  const a = await navigator.credentials.get({ publicKey: {
    challenge: b64uDecode(m.challenge),
    rpId: location.hostname,
    allowCredentials: [{ type: "public-key", id: b64uDecode(m.id) }],
    userVerification: "required",
    timeout: 60000,
  } });
  const r = a.response;
  return {
    id: b64uEncode(new Uint8Array(a.rawId)),
    client: b64uEncode(new Uint8Array(r.clientDataJSON)),
    auth: b64uEncode(new Uint8Array(r.authenticatorData)),
    sig: b64uEncode(new Uint8Array(r.signature)),
  };
}
async function unlock() {
  $("#lock-error").hidden = true;
  try {
    const [code, m] = await cmdReply({ op: "lock-challenge" });
    if (code !== 200 || !m.id) throw new Error(code);
    const code2 = await cmd({ op: "unlock", cred: await signed(m) });
    if (code2 !== 204) throw new Error(code2);
    connect(); // everything again, unlocked
  } catch {
    const e = $("#lock-error");
    e.textContent = T.unlock_failed;
    e.hidden = false;
  }
}
$("#unlock").onclick = () => { tap(); unlock(); };
// Back after 5 minutes away: locked again.
let hiddenAt = 0;
document.addEventListener("visibilitychange", () => {
  if (document.hidden) { hiddenAt = Date.now(); return; }
  if (hasLock && !locked && me && key && hiddenAt && Date.now() - hiddenAt > 5 * 60 * 1000) {
    cmd({ op: "lock" }).then(connect);
  }
});

// --- D118: limits and Auto-approve -------------------------------------------
async function showLimits() {
  toast(T.doing, 30000);
  const [code, m] = await cmdReply({ op: "limits" });
  $("#toast").hidden = true;
  if (code !== 200) return toast(code === 423 ? T.locked_title : T.act_failed);
  const rows = ((m.limits && m.limits.agents) || []).filter((a) => a.installed !== false);
  const box = el("div", "limits");
  if (!rows.length) box.append(el("div", "muted", T.limits_none));
  for (const a of rows) {
    const r = el("div", "limit " + (a.status || "ok"));
    const head = el("div", "limit-head");
    head.append(el("span", "mark small " + a.agent, MARK[a.agent] || (a.agent || "?").slice(0, 2)),
      el("b", "", (CLI[a.agent] || a.name || a.agent) + (a.env ? " 🔑 " + a.env : "")),
      el("span", "limit-st", T["st_" + (a.status || "ok")] || a.status));
    r.append(head);
    const l = a.limit;
    if (l && l.reset_at) r.append(el("div", "muted", T.until + " " + new Date(l.reset_at).toLocaleString(TR ? "tr-TR" : undefined, { weekday: "short", hour: "2-digit", minute: "2-digit" })));
    if (l && l.text) r.append(el("div", "muted", "“" + l.text + "”"));
    // D214: the same lines as the panel's table, a percentage a bar and a
    // money or count line a text; an older imux sends none.
    if (a.lines && a.lines.length) for (const ln of a.lines) r.append(limitLine(ln));
    else {
      const u = usageLine(a.usage);
      if (u) r.append(el("div", "muted", u));
    }
    box.append(r);
  }
  openSheet(T.limits, [{ items: [{ node: box }] }]);
}
function limitLine(ln) {
  if (ln.kind !== "bar") return el("div", "muted", ln.text || "");
  const p = Number(ln.percent) || 0;
  const row = el("div", "limit-line");
  const top = el("div", "limit-line-top");
  top.append(el("span", "", ln.label || ""), el("b", "", Math.round(p) + "%"));
  const bar = el("div", "limit-bar" + (p >= 100 ? " full" : p >= 75 ? " high" : ""));
  const fill = el("i");
  fill.style.width = Math.max(0, Math.min(100, p)) + "%";
  bar.append(fill);
  row.append(top, bar);
  if (ln.resets_at) {
    const at = new Date(ln.resets_at);
    if (!isNaN(at)) row.append(el("div", "muted", T.until + " " + at.toLocaleString(TR ? "tr-TR" : undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })));
  }
  return row;
}
function usageLine(u) {
  if (!u) return "";
  const k = (n) => (n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? (n / 1e3).toFixed(1) + "K" : String(n));
  const parts = [];
  if (u.rate_limits) {
    const r = u.rate_limits;
    if (r.PrimaryUsedPercent != null) parts.push("5h " + Math.round(r.PrimaryUsedPercent) + "%");
    if (r.SecondaryUsedPercent != null) parts.push((TR ? "haftalık " : "weekly ") + Math.round(r.SecondaryUsedPercent) + "%");
  }
  if (u.opencode_go) {
    for (const [n, w] of Object.entries(u.opencode_go)) if (w && w.used_percent != null) parts.push(n.replace("_", " ") + " " + Math.round(w.used_percent) + "%");
  }
  if (u.replies) parts.push(u.replies + (TR ? " yanıt" : " replies"));
  if (u.premium_requests != null) parts.push(u.premium_requests + " premium");
  if (u.input_tokens || u.output_tokens) parts.push(k(u.input_tokens || 0) + " in / " + k(u.output_tokens || 0) + " out");
  const win = { "5h": TR ? "son 5 saat" : "last 5 h", today: TR ? "bugün" : "today", month: TR ? "bu ay" : "this month" }[u.window];
  return (win && parts.length ? win + ": " : "") + parts.join(" · ");
}
async function toggleApprove() {
  const on = !approveOn;
  if (on && !confirm(T.approve_confirm)) return;
  const code = await cmd({ op: "approve", on });
  if (code === 204) { approveOn = on; toast(on ? T.approve_now_on : T.approve_now_off); }
  else if (code === 423) connect();
  else toast(T.act_failed);
}

// --- D118, D119: the views: changes, a diff, files, a file, git ----------------
function openView(v) {
  closeSheet();
  views.push(v);
  history.pushState({ view: views.length }, "");
  renderView();
  if (v.load) v.load(v);
}
function renderView() {
  const v = views[views.length - 1];
  only("#changes");
  $("#back").hidden = false;
  const box = $("#changes");
  box.replaceChildren();
  box.scrollTop = 0;
  v.render(v, box);
}
// load fetches a view's data, then draws it if it is still the one shown.
async function load(v, obj, done) {
  const [code, m] = await cmdReply(obj);
  done(code, m);
  if (views[views.length - 1] === v) renderView();
}
const loading = (box) => box.append(el("div", "empty", "…"));

function openChanges(p) {
  openView({
    p, list: null,
    load: (v) => load(v, { op: "changes", project: p.session }, (code, m) => { v.list = code === 200 ? m.changes || [] : []; }),
    render: (v, box) => {
      setTitle(T.changes, p.name);
      if (!v.list) return loading(box);
      if (!v.list.length) return box.append(el("div", "empty", T.no_changes));
      for (const c of v.list) {
        const row = el("button", "change");
        row.append(el("span", "cst st-" + (c.untracked ? "U" : c.status), c.untracked ? "U" : c.status));
        const name = el("span", "cpath");
        const slash = c.path.lastIndexOf("/");
        name.append(el("b", "", c.path.slice(slash + 1)));
        if (slash > 0) name.append(el("small", "", c.path.slice(0, slash)));
        row.append(name);
        const n = el("span", "cnum");
        if (c.added) n.append(el("i", "add", "+" + c.added));
        if (c.removed) n.append(el("i", "del", "−" + c.removed));
        if (c.staged) n.append(el("i", "", T.staged));
        row.append(n);
        row.onclick = () => { tap(); openDiff(p, c.path); };
        box.append(row);
      }
    },
  });
}
function openDiff(p, path) {
  openView({
    p, path, diff: null,
    load: (v) => load(v, { op: "diff", project: p.session, path }, (code, m) => { v.diff = code === 200 ? m.diff : T.act_failed; v.cut = code === 200 && m.cut; }),
    render: (v, box) => {
      setTitle(path.slice(path.lastIndexOf("/") + 1), p.name);
      if (v.diff === null) return loading(box);
      const pre = el("pre", "diff");
      for (const line of v.diff.split("\n")) {
        let cls = "";
        if (/^(\+\+\+|---|diff |index |new file|deleted file)/.test(line)) cls = "meta";
        else if (line.startsWith("@@")) cls = "hunk";
        else if (line.startsWith("+")) cls = "add";
        else if (line.startsWith("-")) cls = "del";
        pre.append(el("div", "dl " + cls, line || "​"));
      }
      if (v.cut) pre.append(el("div", "dl meta", T.cut));
      box.append(pre);
    },
  });
}

// Earlier messages (D126): the agent's conversation from its session file,
// newest at the bottom; the tools of turns with no text on one line.
function openConversation(p, a) {
  openView({
    p, a, conv: null,
    load: (v) => load(v, { op: "conversation", pane: a.pane }, (code, m) => { v.conv = code === 200 && m.conversation ? m.conversation : { entries: [] }; }),
    render: (v, box) => {
      setTitle(T.conversation, label(a) + " · " + p.name);
      if (!v.conv) return loading(box);
      const wrap = convNodes(v.conv, a);
      const row = el("div", "conv-actions");
      const again = el("button", "earlier", T.refresh);
      again.onclick = () => { tap(); v.conv = null; renderView(); v.load(v); };
      const screen = el("button", "earlier", T.screen_lines);
      screen.onclick = () => { tap(); history.back(); earlierLines(); };
      row.append(again, screen);
      wrap.append(row);
      box.append(wrap);
      box.scrollTop = box.scrollHeight;
    },
  });
}
// termNodes draws a conversation as the agent's terminal shows it (D209), in
// the live screen's font and colours: "> " before the user's messages, "● "
// before the agent's answers, "⎿ " with the tools a turn ran. Text only,
// never HTML from the transcript.
function termNodes(conv) {
  const pre = el("pre", "hist");
  const line = (cls, mark, text) => {
    const rows = String(text).replace(/\r/g, "").split("\n");
    rows.forEach((r, i) => pre.append(el("div", "ln " + cls, (i ? "  " : mark) + r)));
  };
  const gap = () => pre.append(el("div", "ln", "\u200b"));
  if (conv.omitted) { line("n", "", T.conv_omitted.replace("%s", conv.omitted)); gap(); }
  let tools = null;
  for (const e of conv.entries || []) {
    if (!e.text) {
      tools = (tools || []).concat(e.tools || []);
      continue;
    }
    if (tools && tools.length) { line("t", "  ⎿  ", toolSummary(tools)); gap(); }
    tools = null;
    line(e.role === "user" ? "u" : e.role === "assistant" ? "a" : "n", e.role === "user" ? "> " : e.role === "assistant" ? "● " : "  ", e.text + (e.cut ? " …" : ""));
    if (e.tools && e.tools.length) line("t", "  ⎿  ", toolSummary(e.tools));
    gap();
  }
  if (tools && tools.length) { line("t", "  ⎿  ", toolSummary(tools)); gap(); }
  return pre;
}
// convNodes draws a conversation (D126): the user's messages, the agent's
// answers, the tools a turn ran.
function convNodes(conv, a) {
  const list = conv.entries || [];
  const wrap = el("div", "conv");
  if (conv.omitted) wrap.append(el("div", "conv-note", T.conv_omitted.replace("%s", conv.omitted)));
  let tools = null;
  for (const e of list) {
    if (!e.text) {
      if (!tools) { tools = el("div", "conv-tools", "⚙ "); tools.names = []; wrap.append(tools); }
      tools.names.push(...(e.tools || []));
      tools.textContent = "⚙ " + toolSummary(tools.names);
      continue;
    }
    tools = null;
    const msg = el("div", "msg " + e.role);
    const head = el("div", "msg-head", e.role === "user" ? T.you : e.role === "assistant" ? label(a) : "i");
    if (e.at) head.append(el("span", "msg-at", ago(e.at)));
    msg.append(head, richText(e.text + (e.cut ? " …" : "")));
    if (e.tools && e.tools.length) msg.append(el("div", "conv-tools", "⚙ " + toolSummary(e.tools)));
    wrap.append(msg);
  }
  if (!list.length) wrap.append(el("div", "empty", T.no_conversation));
  return wrap;
}
// toolSummary names tools once each, with a count: "Bash ×3, Edit".
function toolSummary(names) {
  const n = new Map();
  for (const x of names) n.set(x, (n.get(x) || 0) + 1);
  return [...n].map(([x, c]) => (c > 1 ? x + " ×" + c : x)).join(", ");
}
// richText is a message's text with code blocks, `code` and **bold**, made
// of nodes (never HTML from the transcript).
function richText(text) {
  const box = el("div", "msg-text");
  text.split(/```/).forEach((part, i) => {
    if (i % 2) {
      box.append(el("pre", "msg-code", part.replace(/^[\w+-]*\n/, "").replace(/\n$/, "")));
      return;
    }
    const p = el("div", "msg-par");
    for (const bit of part.split(/(`[^`\n]+`|\*\*[^*\n]+\*\*)/)) {
      if (!bit) continue;
      if (bit.startsWith("`") && bit.endsWith("`") && bit.length > 1) p.append(el("code", "", bit.slice(1, -1)));
      else if (bit.startsWith("**") && bit.endsWith("**") && bit.length > 4) p.append(el("b", "", bit.slice(2, -2)));
      else p.append(document.createTextNode(bit));
    }
    box.append(p);
  });
  return box;
}

// Files (D119): the project folder, read only.
function size(n) {
  return n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + " MB" : n >= 1024 ? Math.round(n / 1024) + " KB" : n + " B";
}
function openFiles(p, path = "") {
  openView({
    p, path, entries: null,
    load: (v) => load(v, { op: "files", project: p.session, path }, (code, m) => { v.entries = code === 200 ? m.entries || [] : []; v.cut = code === 200 && m.cut; }),
    render: (v, box) => {
      setTitle(path ? path.slice(path.lastIndexOf("/") + 1) : T.files, p.name + (path ? " / " + path : ""));
      if (!v.entries) return loading(box);
      if (!v.entries.length) return box.append(el("div", "empty", T.empty_folder));
      for (const e of v.entries) {
        const row = el("button", "change file-row");
        row.append(el("span", "ficon" + (e.dir ? " dir" : ""), e.dir ? "▸" : "·"));
        const name = el("span", "cpath");
        name.append(el("b", "", e.name));
        row.append(name);
        if (!e.dir) row.append(el("span", "cnum", size(e.size || 0)));
        const sub = path ? path + "/" + e.name : e.name;
        row.onclick = () => { tap(); e.dir ? openFiles(p, sub) : openFile(p, sub); };
        box.append(row);
      }
      if (v.cut) box.append(el("div", "empty", T.cut));
    },
  });
}
function openFile(p, path) {
  openView({
    p, path, file: null,
    load: (v) => load(v, { op: "file", project: p.session, path }, (code, m) => { v.file = code === 200 ? m : { error: true }; }),
    render: (v, box) => {
      setTitle(path.slice(path.lastIndexOf("/") + 1), p.name + " / " + path);
      const f = v.file;
      if (!f) return loading(box);
      if (f.error) return box.append(el("div", "empty", T.act_failed));
      // Every file can be downloaded, a PDF opened (D131); a text file read
      // whole can be edited (D127).
      box.append(fileBar(v));
      if (f.image) {
        const img = el("img", "file-image");
        img.src = f.image;
        img.alt = path;
        return box.append(img);
      }
      if (f.binary) return box.append(el("div", "empty", T.binary_file + " · " + size(f.size || 0)));
      if (v.editing) {
        const ta = el("textarea", "file-edit");
        ta.value = v.draft;
        ta.spellcheck = false;
        for (const [k, x] of [["autocapitalize", "off"], ["autocorrect", "off"], ["autocomplete", "off"]]) ta.setAttribute(k, x);
        ta.oninput = () => { v.draft = ta.value; };
        return box.append(ta);
      }
      const pre = el("pre", "diff code");
      const lines = f.text.split("\n");
      if (lines.length > 1 && lines[lines.length - 1] === "") lines.pop();
      lines.forEach((l, i) => {
        const row = el("div", "dl");
        row.append(el("span", "ln-no", String(i + 1)), document.createTextNode(l || "​"));
        pre.append(row);
      });
      if (f.cut) pre.append(el("div", "dl meta", T.cut));
      box.append(pre);
    },
  });
}

// Editing a file (D127): Edit, then Save or Cancel. A save goes in parts
// (a relay takes 64 KiB a request), with the hash the file was read with:
// the computer writes only if the file is still that one.
const SAVE_PART = 6000;
function unsaved(v) { return !!(v && v.editing && v.file && v.draft !== v.file.text); }
function fileBar(v) {
  const bar = el("div", "file-bar");
  if (!v.editing) {
    const get = el("button", "file-btn", "↓  " + T.download);
    get.onclick = () => { tap(); downloadFile(v, false); };
    bar.append(get);
    if (/\.pdf$/i.test(v.path)) {
      const open = el("button", "file-btn", T.open_file);
      open.onclick = () => { tap(); downloadFile(v, true); };
      bar.append(open);
    }
    if (v.file.editable && !readOnly) {
      const edit = el("button", "file-btn", "✎  " + T.edit);
      edit.onclick = () => { tap(); v.editing = true; v.draft = v.file.text; renderView(); };
      bar.append(edit);
    }
    return bar;
  }
  const cancel = el("button", "file-btn", T.cancel);
  cancel.onclick = () => {
    tap();
    if (unsaved(v) && !confirm(T.discard_edits)) return;
    v.editing = false;
    renderView();
  };
  const save = el("button", "file-btn file-save", v.saving ? T.saving : T.save);
  save.disabled = !!v.saving;
  save.onclick = () => { tap(); saveFile(v); };
  bar.append(cancel, save);
  return bar;
}
async function saveFile(v) {
  if (v.saving) return;
  v.saving = true;
  renderEdit(v);
  const f = v.file, text = v.draft;
  const cps = Array.from(text); // whole characters: a part never splits one
  const parts = Math.max(1, Math.ceil(cps.length / SAVE_PART));
  const id = Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => b.toString(16).padStart(2, "0")).join("");
  let code = 0, m = null;
  for (let i = 0; i < parts; i++) {
    const c = { op: "file-save", project: v.p.session, path: v.path, hash: f.hash, save: id, part: i, parts,
      text: cps.slice(i * SAVE_PART, (i + 1) * SAVE_PART).join(""), crlf: !!f.crlf };
    if (i < parts - 1) {
      code = await cmd(c);
      if (code !== 204) break;
    } else {
      [code, m] = await cmdReply(c);
    }
  }
  v.saving = false;
  if (code === 200 && m) {
    v.file = { ...f, text, hash: m.hash, size: new TextEncoder().encode(text).length };
    v.editing = false;
    toast(T.saved);
    if (views[views.length - 1] === v) renderView();
    return;
  }
  renderEdit(v);
  if (code === 409) {
    openSheet(T.file_changed, [{ items: [
      { label: T.reload_file, run: () => { v.editing = false; v.file = null; renderView(); v.load(v); } },
      { label: T.overwrite, danger: true, run: () => overwrite(v) },
    ] }]);
    return;
  }
  toast(T.save_failed);
}
// downloadFile saves the file on the phone, or opens it (a PDF) in the
// browser's or the system's viewer (D131).
async function downloadFile(v, open) {
  if (v.downloading) return;
  v.downloading = true;
  toast(T.downloading, 60000);
  const [code, m] = await cmdReply({ op: "download", project: v.p.session, path: v.path });
  v.downloading = false;
  if (code === 413) return toast(T.too_large, 4000);
  if (code !== 200 || !m || typeof m.data !== "string") return toast(T.act_failed);
  $("#toast").hidden = true;
  const raw = atob(m.data);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  // Only a PDF opens (D132): the computer names the type by the content,
  // and anything else is saved, never shown as a page of this origin.
  const pdf = m.mime === "application/pdf";
  const url = URL.createObjectURL(new Blob([bytes], { type: pdf ? "application/pdf" : "application/octet-stream" }));
  if (open && pdf) {
    window.open(url, "_blank");
  } else {
    const a = document.createElement("a");
    a.href = url;
    a.download = m.name || v.path.slice(v.path.lastIndexOf("/") + 1);
    document.body.append(a);
    a.click();
    a.remove();
  }
  setTimeout(() => URL.revokeObjectURL(url), 120000);
}

// overwrite saves the edits over what the file is now.
async function overwrite(v) {
  const [code, m] = await cmdReply({ op: "file", project: v.p.session, path: v.path });
  if (code !== 200 || !m.editable) return toast(T.save_failed);
  v.file = { ...v.file, hash: m.hash, crlf: m.crlf, text: m.text };
  saveFile(v);
}
// renderEdit redraws the bar alone: the text box keeps its place.
function renderEdit(v) {
  if (views[views.length - 1] !== v) return;
  const bar = document.querySelector("#changes .file-bar");
  if (bar) bar.replaceWith(fileBar(v));
}

// Git (D119): what Source Control shows, and commit, pull, push, a branch.
function openGit(p) {
  const v = {
    p, st: null, msg: "", out: null,
    load: (v) => load(v, { op: "git", project: p.session }, (code, m) => { v.st = code === 200 ? m : { error: true }; }),
    render: renderGit,
  };
  openView(v);
}
function renderGit(v, box) {
  const p = v.p, st = v.st;
  setTitle(T.git, p.name);
  if (!st) return loading(box);
  if (st.error) return box.append(el("div", "empty", T.no_repo));
  const head = el("div", "git-head");
  const b = el("div", "git-branch");
  b.append(el("b", "", "⎇ " + (st.branch || "HEAD")));
  if (st.upstream) b.append(el("small", "", st.upstream + (st.ahead ? " · ↑" + st.ahead : "") + (st.behind ? " · ↓" + st.behind : "")));
  head.append(b);
  if (st.op) head.append(el("div", "git-op", "⚠ " + st.op));
  box.append(head);
  if (v.out) box.append(el("div", "git-out" + (v.out.ok ? "" : " bad"), v.out.text));
  if (!readOnly) {
    const acts = el("div", "git-acts");
    const btn = (label, run, on) => { const x = el("button", "git-btn" + (on ? " on" : ""), label); x.onclick = () => { tap(); run(); }; return x; };
    acts.append(
      btn("⇣ " + T.pull + (st.behind ? " " + st.behind : ""), () => gitDo(v, { act: "pull" }), st.behind > 0),
      btn("⇡ " + T.push + (st.ahead ? " " + st.ahead : ""), () => gitDo(v, { act: "push" }), st.ahead > 0),
      btn("⎇ " + T.branch, () => branchMenu(v)),
    );
    box.append(acts);
  }
  const ch = el("button", "change git-changes");
  ch.append(el("span", "cpath", st.changes ? T.n_changes.replace("%d", st.changes) : T.no_changes));
  if (st.changes) ch.append(el("span", "chev", "›"));
  ch.onclick = () => { if (st.changes) { tap(); openChanges(p); } };
  box.append(ch);
  if (!readOnly && st.changes) {
    const f = el("form", "git-commit");
    const ta = el("textarea");
    ta.rows = 2;
    ta.placeholder = T.commit_msg;
    ta.value = v.msg;
    ta.oninput = () => { v.msg = ta.value; };
    const go = el("button", "primary", T.commit);
    go.type = "submit";
    f.append(ta, go);
    f.onsubmit = (e) => { e.preventDefault(); if (ta.value.trim()) gitDo(v, { act: "commit", message: ta.value }); };
    box.append(f);
  }
  if (st.commits && st.commits.length) {
    box.append(el("h3", "git-h", T.commits));
    for (const c of st.commits) {
      const row = el("div", "commit" + (c.out ? " out" : ""));
      row.append(el("span", "chash", c.hash));
      const t = el("span", "cpath");
      t.append(el("b", "", c.subject));
      t.append(el("small", "", (c.author || "") + (c.when ? " · " + ago(c.when) : "") + (c.out ? " · ↑" : "")));
      row.append(t);
      box.append(row);
    }
  }
}
async function gitDo(v, what) {
  toast(T.doing, 95000);
  const [code, m] = await cmdReply(Object.assign({ op: "git-do", project: v.p.session }, what));
  $("#toast").hidden = true;
  if (code === 423) return connect();
  if (code !== 200) { v.out = { ok: false, text: T.act_failed }; }
  else if (m.ok) {
    v.out = { ok: true, text: m.out ? m.out.split("\n").slice(-3).join("\n") : T.done };
    if (what.act === "commit") v.msg = "";
  } else v.out = { ok: false, text: m.error || T.act_failed };
  const [c2, st] = await cmdReply({ op: "git", project: v.p.session });
  if (c2 === 200) v.st = st;
  if (views[views.length - 1] === v) renderView();
}
async function branchMenu(v) {
  const [code, m] = await cmdReply({ op: "branches", project: v.p.session });
  if (code !== 200) return toast(T.act_failed);
  openSheet(T.branch, [{ items: (m.branches || []).map((b) => ({
    label: b, on: b === m.current, disabled: b === m.current,
    run: () => gitDo(v, { act: "checkout", branch: b }),
  })) }]);
}

// The project's menu (D119): a tap on its name.
function projectMenu(p) {
  const look = [];
  if (canFolders && p.session) look.push({ label: "▤  " + T.files, run: () => openFiles(p) }, { label: "⎇  " + T.git, run: () => openGit(p) });
  if (canChanges && p.session) look.push({ label: "±  " + T.changes, run: () => openChanges(p) });
  const secs = [];
  if (look.length) secs.push({ items: look });
  if (canManage() && (p.pane || p.agents.length)) {
    const add = [];
    if (clis.length) add.push({ label: "+  " + T.new_agent, run: () => newAgentMenu(p) });
    add.push({ label: "+  " + T.new_terminal, run: () => newTerminal(p) });
    secs.push({ items: add });
  }
  if (secs.length) openSheet(p.name, secs);
}
function newTerminal(p) {
  act({ act: "new", pane: p.pane || p.agents[0].pane, cli: "shell" });
}

// --- D118: a photo for the agent ---------------------------------------------
$("#attach").onclick = () => { tap(); $("#photo").click(); };
$("#photo").onchange = async () => {
  const f = $("#photo").files[0];
  $("#photo").value = "";
  if (!f || !watching) return;
  toast(T.photo_sending, 60000);
  try {
    const data = await scaled(f);
    const body = JSON.stringify({ d: me.id, m: await seal({ op: "upload", pane: watching.pane, data }) });
    const r = await fetch(API + "api/upload", { method: "POST", body });
    if (r.status === 423) { $("#toast").hidden = true; return connect(); }
    if (r.status !== 204) throw new Error(r.status);
    toast(T.photo_sent, 3500);
    text.focus();
  } catch { toast(T.photo_failed); }
};
// --- D219: a message by voice ----------------------------------------------
// A tap on the 🎤 listens (a phone's browser gives the microphone only to a
// tap that ended, not to a finger just put down): the words come into the
// box (the browser's own recognition: Google's in Chrome, Apple's in Safari,
// never i-mux); a second tap or a pause stops it and they stay there to read
// and send. Nothing is sent by itself. A long press switches Turkish /
// English. Only on HTTPS, where browsers give it.
const Speech = window.SpeechRecognition || window.webkitSpeechRecognition;
const mic = $("#mic");
let micLang = localStorage.getItem("imux.mic.lang") || (TR ? "tr-TR" : "en-US");
let rec = null, micBase = "", micHeard = "", micErr = "", micPress = null, micLong = false;
mic.hidden = !(Speech && window.isSecureContext);
function micStop(abort) {
  if (!rec) return;
  try { abort ? rec.abort() : rec.stop(); } catch { /* already ended */ }
}
function micStart() {
  if (rec) return;
  micBase = text.value && !/\s$/.test(text.value) ? text.value + " " : text.value;
  micHeard = "";
  micErr = "";
  const r = new Speech();
  rec = r;
  r.lang = micLang;
  r.continuous = false; // one sentence: it stops when the speaking pauses
  r.interimResults = true;
  r.onresult = (e) => {
    let said = "";
    for (let i = 0; i < e.results.length; i++) said += e.results[i][0].transcript;
    micHeard = said;
    text.value = micBase + micHeard;
    grow();
  };
  r.onerror = (e) => { micErr = e.error || "failed"; };
  r.onend = () => {
    if (rec !== r) return;
    rec = null;
    mic.classList.remove("live");
    text.value = (micBase + micHeard).replace(/\s+$/, micHeard ? " " : "");
    grow();
    if (micErr === "not-allowed" || micErr === "service-not-allowed") toast(T.mic_denied + " (" + micErr + ")", 6000);
    else if (micErr === "no-speech" || (!micErr && !micHeard)) toast(T.mic_nothing);
    else if (micErr && micErr !== "aborted") toast(T.mic_failed + " (" + micErr + ")", 5000);
  };
  try {
    r.start();
    mic.classList.add("live");
    toast(T.mic_listening, 2500);
  } catch (e) {
    rec = null;
    toast(T.mic_failed + " (" + ((e && e.name) || "start") + ")", 5000);
  }
}
mic.addEventListener("click", (e) => {
  e.preventDefault();
  if (micLong) { micLong = false; return; } // the end of a long press
  tap();
  if (rec) micStop(false); else micStart();
});
// A long press switches the language.
mic.addEventListener("pointerdown", () => {
  clearTimeout(micPress);
  micLong = false;
  micPress = setTimeout(() => {
    micLong = true;
    micStop(true);
    micLang = micLang.startsWith("tr") ? "en-US" : "tr-TR";
    localStorage.setItem("imux.mic.lang", micLang);
    toast(micLang.startsWith("tr") ? T.mic_lang_tr : T.mic_lang_en);
  }, 600);
});
for (const ev of ["pointerup", "pointercancel", "pointerleave"]) mic.addEventListener(ev, () => clearTimeout(micPress));
mic.addEventListener("contextmenu", (e) => e.preventDefault());
document.addEventListener("visibilitychange", () => { if (document.hidden) micStop(true); });

// scaled is the photo as base64 JPEG, at most 2048 px on its longer side.
async function scaled(file) {
  let bmp;
  try { bmp = await createImageBitmap(file, { imageOrientation: "from-image" }); } catch { bmp = null; }
  if (!bmp) { // a type the browser cannot draw: as it is
    const b = new Uint8Array(await file.arrayBuffer());
    let s = "";
    for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000));
    return btoa(s);
  }
  const k = Math.min(1, 2048 / Math.max(bmp.width, bmp.height));
  const c = document.createElement("canvas");
  c.width = Math.round(bmp.width * k);
  c.height = Math.round(bmp.height * k);
  c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
  const url = c.toDataURL("image/jpeg", 0.85);
  return url.slice(url.indexOf(",") + 1);
}

// --- a computer's wide window and its keyboard (D157) ---------------------
const wideMQ = matchMedia("(min-width: 900px)");
function wide() { return wideMQ.matches; }
function applyWide() {
  document.body.classList.toggle("wide", wide());
  if (!wide()) setTyping(false);
  if (!projects.length || locked || views.length) return;
  if (watching) showPane(); else renderList();
}
wideMQ.addEventListener("change", applyWide);

// Typing into the pane: a click on the screen gives it the keyboard; what is
// typed goes to the pane as it is typed, gathered for 25 ms; Esc twice or a
// click elsewhere gives the keyboard back to the page.
let typing = false;
let keyQueue = [];
let keyTimer = null;
let lastEsc = 0;
const KEYMAP = { Enter: "Enter", Backspace: "BSpace", Delete: "DC", Tab: "Tab", ArrowUp: "Up", ArrowDown: "Down",
  ArrowLeft: "Left", ArrowRight: "Right", Home: "Home", End: "End", PageUp: "PPage", PageDown: "NPage" };
function setTyping(on) {
  typing = !!(on && wide() && watching && !readOnly);
  $("#screen-wrap").classList.toggle("typing", typing);
  $("#typing").hidden = !typing;
  if (typing && document.activeElement && document.activeElement !== document.body) document.activeElement.blur();
}
$("#screen-wrap").addEventListener("click", () => { if (wide() && !typing) setTyping(true); });
document.addEventListener("mousedown", (e) => {
  if (typing && !$("#screen-wrap").contains(e.target)) setTyping(false);
}, true);
document.addEventListener("keydown", (e) => {
  if (!typing || e.metaKey || e.isComposing) return; // the browser's own (Cmd+C, Cmd+V…)
  let item = null;
  if (e.key === "Escape") {
    const now = Date.now();
    if (now - lastEsc < 600) { e.preventDefault(); setTyping(false); return; }
    lastEsc = now;
    item = { key: "Escape" };
  } else if (e.ctrlKey && !e.altKey && /^[a-z]$/i.test(e.key)) {
    if (e.key.toLowerCase() === "v") return; // the paste event takes it
    item = { key: "C-" + e.key.toLowerCase() };
  } else if (e.key === "Tab") {
    item = { key: e.shiftKey ? "BTab" : "Tab" };
  } else if (KEYMAP[e.key]) {
    item = { key: KEYMAP[e.key] };
  } else if (e.key.length === 1 && !e.ctrlKey && !e.altKey) {
    item = { text: e.key };
  }
  if (!item) return;
  e.preventDefault();
  queueKey(item);
});
document.addEventListener("paste", (e) => {
  if (!typing) return;
  const t = e.clipboardData && e.clipboardData.getData("text");
  if (!t) return;
  e.preventDefault();
  queueKey({ text: t.slice(0, 4000) });
});
function queueKey(item) {
  keyQueue.push(item);
  if (!keyTimer) keyTimer = setTimeout(flushKeys, 25);
}
let flushing = Promise.resolve();
function flushKeys() {
  keyTimer = null;
  const items = keyQueue;
  keyQueue = [];
  // In order: a run of text as one message, a run of keys as another.
  const runs = [];
  for (const it of items) {
    const last = runs[runs.length - 1];
    if (it.text !== undefined) {
      if (last && last.text !== undefined) last.text += it.text;
      else runs.push({ text: it.text });
    } else if (last && last.keys) last.keys.push(it.key);
    else runs.push({ keys: [it.key] });
  }
  flushing = flushing.then(async () => { for (const r of runs) await send(r); });
}

// --- start ----------------------------------------------------------------
for (const e of document.querySelectorAll("[data-t]")) {
  const k = e.dataset.t;
  if (k.startsWith("step")) e.innerHTML = T[k]; // our own text, with <b>
  else e.textContent = T[k];
}
text.placeholder = T.message;
document.body.classList.toggle("wide", wide());
renderPrompts();
await pairFromFragment();
if (me && me.id && !key && (me.key || me.k)) await useDevice(me);
if (me && me.id && key) {
  if (!LOCAL) { // this computer opens next time, and the address says which
    try { localStorage.setItem(LAST, API); } catch {}
    cleanURL();
  }
  connect();
} else {
  if (me) { localStorage.removeItem(KEY); me = null; } // its key is gone
  showPair();
}
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible" && me && key) connect();
});
// A QR code opened in this tab changes only the fragment: a pairing, or
// another computer, starts again; a notification's agent opens.
addEventListener("hashchange", () => {
  const h = new URLSearchParams(location.hash.slice(1));
  if (h.get("p") || (!LOCAL && h.get("c") && remoteAPI(h.get("c")) !== API)) { location.reload(); return; }
  if (h.get("a")) { pendingOpen = h.get("a"); cleanURL(); if (projects.length && !locked) openPending(); }
});
