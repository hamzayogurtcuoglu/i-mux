<p align="center">
  <img src="docs/images/icons/handoff.svg" alt="" width="64">
</p>

<h1 align="center">i-mux</h1>

<p align="center">
  <b>Tüm yapay zekâ kodlama agent'ları için tek bir terminal çalışma alanı.</b><br>
  Bir agent limite takıldığında, tüm bağlamıyla başka bir agent'ta devam edin.
</p>

<p align="center">
  <a href="https://github.com/hamzayogurtcuoglu/i-mux/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/hamzayogurtcuoglu/i-mux/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/hamzayogurtcuoglu/i-mux/releases/latest"><img alt="Son sürüm" src="https://img.shields.io/github/v/release/hamzayogurtcuoglu/i-mux?color=1f9fb0"></a>
  <a href="LICENSE"><img alt="Lisans: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
  <img alt="Platformlar" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey.svg">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8.svg?logo=go&logoColor=white">
</p>

<p align="center">
  <a href="#kurulum">Kurulum</a> ·
  <a href="#hızlı-başlangıç">Hızlı başlangıç</a> ·
  <a href="#özellikler">Özellikler</a> ·
  <a href="docs/GUIDE.md">Kullanım rehberi (İngilizce)</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <img src="docs/images/limit.svg" alt="Claude limite takılıyor, i-mux Antigravity ya da Codex'te sürdürmeyi öneriyor" width="880">
</p>

## Neden i-mux

Yapay zekâ kodlama agent'larının kullanım limitleri var. Biri işin ortasında durduğunda sıradaki
agent hiçbir şey bilmez ve her şeye baştan başlarsınız.

i-mux bu boşluğu kapatır. Tek tuşa basın, aynı bölme başka bir agent ile yeniden başlasın. Yeni
agent kısa bir devir belgesi alır: ilk istek, görev listesi, dokunulan dosyalar, depo durumu ve
işin kaldığı yer. Yeniden anlatmak yok, kopyala-yapıştır yok.

### Desteklenen agent'lar

| Agent | Komut |
|---|---|
| Claude Code | `claude` |
| Antigravity CLI | `agy` |
| GitHub Copilot CLI | `copilot` |
| OpenAI Codex CLI | `codex` |
| OpenCode | `opencode` |

## Özellikler

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/icons/handoff.svg" width="16" alt=""> <b>Tek tuşla devir</b><br>
      Sohbeti başka bir agent'a taşıyın. Dökümü değil, özeti gider.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/icons/zap.svg" width="16" alt=""> <b>Limit algılama</b><br>
      i-mux limit mesajlarını yakalar; sorar, sizin yerinize geçer ya da yalnızca gösterir.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/robot.svg" width="16" alt=""> <b>Tüm agent'lar tek bakışta</b><br>
      Bütün projeler ve agent'lar tek kenar panelde: çalışıyor, boşta ya da sizi bekliyor. Fareyle
      sürükleyip istediğiniz sıraya koyun.
    </td>
    <td valign="top">
      <img src="docs/images/icons/history.svg" width="16" alt=""> <b>Sohbet geçmişi</b><br>
      Eski sohbetleri arayın, sabitleyin ve herhangi bir agent'ta sürdürün; ya da birini ikinci bir sohbete fork'layın (⑂).
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/files.svg" width="16" alt=""> <b>Gezgin, düzenleyici ve arama</b><br>
      Simgeli dosya ağacı, ajanın yanında VS Code benzeri sekmeli bir düzenleyici (renkler, Değiştir, kenar boşluğunda git değişiklikleri), yan panelde açık dosyaları, Hızlı Aç (<code>Ctrl+P</code>) ve yan panelde VS Code gibi arama ve değiştirme.
    </td>
    <td valign="top">
      <img src="docs/images/icons/git.svg" width="16" alt=""> <b>Kaynak denetimi</b><br>
      VS Code tarzı Git: stage, commit, dallar, stash, worktree ve grafik.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/clock.svg" width="16" alt=""> <b>Zamanlanmış işler</b><br>
      Projenizin agent'larını ve skill'lerini hemen ya da bir takvimle çalıştırın.
    </td>
    <td valign="top">
      <img src="docs/images/icons/remote.svg" width="16" alt=""> <b>Uzak makineler</b><br>
      Başka bilgisayarlardaki projeleri ve agent'ları SSH ile açın.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/key.svg" width="16" alt=""> <b>Ortamlar</b><br>
      Kayıtlı API anahtarlarını, proxy'leri ya da uç noktaları tek bir bölmeye uygulayın ya da yeni bir agent'ı onlarla başlatın.
    </td>
    <td valign="top">
      <img src="docs/images/icons/graph.svg" width="16" alt=""> <b>Kullanım paneli</b><br>
      Her agent için 5 saatlik, haftalık ve aylık kullanım.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/globe.svg" width="16" alt=""> <b>Canlı web önizleme</b><br>
      HTML dosyaları tarayıcıda açılır, agent düzenledikçe yenilenir.
    </td>
    <td valign="top">
      <img src="docs/images/icons/bell.svg" width="16" alt=""> <b>Bildirimler</b><br>
      Bir agent bitirdiğinde ya da size ihtiyaç duyduğunda haberiniz olur, terminal kapalıyken bile.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/image.svg" width="16" alt=""> <b>Görsel yapıştırma</b><br>
      Ekran görüntüsünü <code>Ctrl+V</code> ile herhangi bir agent'a yapıştırın.
    </td>
    <td valign="top">
      <img src="docs/images/icons/palette.svg" width="16" alt=""> <b>Temalar</b><br>
      Catppuccin, Tokyo Night, Dracula, Nord ve 15 tema daha. Açık ve koyu moda uyar.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/terminal.svg" width="16" alt=""> <b>Yerleşik motor</b><br>
      Kendi terminal motoruyla gelir: <code>imux-core</code>. Başka bir şey kurmanız gerekmez.
    </td>
    <td valign="top">
      <img src="docs/images/icons/lock.svg" width="16" alt=""> <b>Önce yerel</b><br>
      Hesap yok, telemetri yok, API anahtarı yok. Verileriniz makinenizde kalır.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/robot.svg" width="16" alt=""> <b>Agent'lar birbirine sorar</b><br>
      Claude başka projedeki Codex'e sorar ya da iş verir, cevabı geri alır.
    </td>
    <td valign="top">
      <img src="docs/images/icons/package.svg" width="16" alt=""> <b>MCP tek yerde</b><br>
      Bütün CLI'ların MCP sunucuları tek tabloda: olmayanlara tek tıkla kopyalayın.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="docs/images/icons/package.svg" width="16" alt=""> <b>Eklentiler</b><br>
      Eklentileri panelden bulun, kurun ve yönetin; ya da kendinizinkini istediğiniz dilde yazın.
    </td>
    <td valign="top">
      <img src="docs/images/icons/git.svg" width="16" alt=""> <b>Pull request gibi inceleme</b><br>
      Bir agent'ın değişikliklerine yorum yazın, yorumları ona geri gönderin (Reviewr eklentisi).
    </td>
  </tr>
</table>

## Kurulum

### <img src="docs/images/icons/apple.svg" width="20" alt=""> <img src="docs/images/icons/linux.svg" width="20" alt=""> macOS, Linux ve WSL

```sh
curl -fsSL https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.sh | sh
```

Kurulum betiği doğru sürümü indirir, sağlama toplamını doğrular ve `imux` ile `imux-core`'u
`~/.local/bin` dizinine kurar. Bu dizini `PATH`'e ekler ve Nerd Font'u kurar. Ardından yeni bir
terminal açın.

<details>
<summary>Kurulum seçenekleri</summary>

Seçenekleri `sh -s --` sonrasına yazın, örneğin `curl -fsSL … | sh -s -- --no-font`.

| Seçenek | Etkisi |
|---|---|
| `--version vX.Y.Z` | Belirli bir sürümü kurar |
| `--prefix DIR` | Başka bir dizine kurar |
| `--no-modify-path` | Kabuk profilinize dokunmaz |
| `--no-font` | Nerd Font'u atlar |

</details>

### <img src="docs/images/icons/windows.svg" width="20" alt=""> Windows

i-mux, Windows 10 (1809) ve sonrasında doğrudan çalışır. WSL ya da yönetici yetkisi gerekmez.

**Kurulum programı.** [Son sürümden](https://github.com/hamzayogurtcuoglu/i-mux/releases/latest)
`imux_<sürüm>_windows_amd64_setup.exe` dosyasını (ARM cihazlarda `arm64`) indirip çalıştırın.
i-mux'u Başlat menüsüne ekler; Windows Terminal'de açılır. Nerd Font'u da kurar (`/NOFONT`
atlatır).

**PowerShell.**

```powershell
irm https://raw.githubusercontent.com/hamzayogurtcuoglu/i-mux/main/install.ps1 | iex
```

> [!NOTE]
> Kurulum programı henüz kod imzalı değil. SmartScreen "Windows bilgisayarınızı korudu" derse
> **Ek bilgi → Yine de çalıştır**'ı seçin.

### <img src="docs/images/icons/package.svg" width="20" alt=""> Kaynaktan

Go 1.27 ya da sonrası gerekir.

```sh
go install github.com/hamzayogurtcuoglu/i-mux/cmd/imux@latest
```

imux motorunu kendi içinde taşır; macOS, Linux ve Windows'ta bu tek dosya yeter.

### <img src="docs/images/icons/font.svg" width="20" alt=""> Nerd Font

Kenar panel [Nerd Font](https://www.nerdfonts.com) simgeleri kullanır ve font i-mux'un içinde
gelir, hiçbir şey indirilmez: her kurulum ve güncelleme JetBrainsMono Nerd Font'u yalnızca sizin
kullanıcınıza kurar; Windows Terminal'de (her profilde), VS Code'da ve Windows konsol
penceresinde ayarlar, eski ayarları saklar. `go install` ile kurduysanız her sürümün ilk `imux`'u
bunu yapar. Diğer terminallerde (Terminal.app, iTerm2, GNOME Terminal …) ayarlardan
**JetBrainsMono Nerd Font**'u seçin. Terminal bu fontla çizene kadar kenar panel bozuk simge
yerine emoji gösterir. İstemezseniz `icons = "emoji"` ya da `IMUX_NO_FONT=1`; `imux font install`
yeniden çalıştırır.

### <img src="docs/images/icons/robot.svg" width="20" alt=""> Agent'lar

Desteklenen agent CLI'larından en az birini kurun, ardından kurulumu kontrol edin:

```sh
imux doctor
```

Eksik agent'ları i-mux içinden **Settings → Updates** ile kurabilirsiniz.

## Hızlı başlangıç

```sh
cd ~/code/projem
imux            # kurulu ilk agent'ı başlatır
imux claude     # ya da birini seçin
```

1. Agent'ınızla her zamanki gibi çalışın.
2. Limite takıldığında ya da istediğiniz an `Ctrl+\` ve bir agent'ın harfine basın.
3. Yeni agent devir belgesini okur ve bir sonraki talimatınızı bekler.

<table>
  <tr>
    <td width="50%"><img src="docs/images/switched.svg" alt="Antigravity, i-mux'un devir belgesiyle oturumu sürdürüyor"></td>
    <td width="50%"><img src="docs/images/menu.svg" alt="i-mux bölme menüsü"></td>
  </tr>
  <tr>
    <td align="center">Antigravity, Claude'un kaldığı yerden devam ediyor</td>
    <td align="center">Bölme menüsü (<code>Ctrl+\</code>)</td>
  </tr>
</table>

## <img src="docs/images/icons/keyboard.svg" width="22" alt=""> Kısayollar

`prefix`, `Ctrl+b`'dir: basın, bırakın, sonra tuşa basın.

| Tuş | İşlev |
|---|---|
| `Ctrl+\` sonra `c` `a` `p` `x` `e` | Claude, Antigravity, Copilot, Codex ya da OpenCode'da sürdür |
| `prefix c` | Yeni sekme |
| `prefix v` / `prefix -` | Sağa / aşağı böl |
| `prefix S` | Sohbet geçmişi |
| `prefix b` | Kenar paneli göster ya da gizle |
| `Ctrl+P` | Dosyaya git |
| `Ctrl+V` | Agent'a görsel yapıştır |
| `prefix ?` | Tüm tuşlar, aranabilir |

Tam liste [kullanım rehberinde](docs/GUIDE.md#keys).

## <img src="docs/images/icons/gear.svg" width="22" alt=""> Yapılandırma

Kenar panelden **Settings**'i açın ya da `imux settings` çalıştırın. Yapılandırma dosyası için:

```sh
imux config init    # açıklamalı bir ~/.imux/config.toml yazar
```

```toml
on_limit = "ask"        # ask | auto (sıradaki agent'a geç) | off

on_permission = "wait"  # cevabını bekler | "approve": i-mux senin yerine Evet der

approve_words = ["yes", "allow"]  # bir seçeneği onay yapan kelimeler

[handoff]
on_arrival = "wait"     # sizi bekler | "continue": yarım kalan isteğe devam eder

[workspace]
claude_fullscreen = true  # Claude Code tam ekran çizimiyle: sürükleyip seçmek kopyalar (/tui ile seçmediyseniz)
```

Tüm seçenekler için [Configuration](docs/CONFIG.md) belgesine bakın.

## <img src="docs/images/icons/zap.svg" width="22" alt=""> Telefonunuz

Kenar panelde **Remote**'u açıp **Cihaz bağla…**'yı seçin, QR kodu okutun (ya da linkini başka bir bilgisayarda açın); telefonunuz agent'larınızı ve ekranlarını canlı
ve küçük ekranda okunur gösterir: cevap verin, mesaj ya da fotoğraf gönderin, neyi değiştirdiklerine
bakın, terminal kullanın, projenin dosyalarına bakın, commit ve push yapın, yeni agent açın, birini
başka bir CLI'da devam ettirin, limitlerinize bakın. Bir agent sizi
beklediğinde bildirim gönderir ve Face ID ya da parmak iziyle kilitlenir. Evde aynı Wi-Fi'de, her yerden
[Tailscale](https://tailscale.com) ile ya da kendi sunucunuzda çalıştırdığınız bir
[relay](https://github.com/hamzayogurtcuoglu/i-mux-relay) üzerinden. Her mesaj sadece
bilgisayarınızın ve telefonunuzun bildiği bir anahtarla şifrelenir; relay üzerinden uygulama
GitHub Pages'ten gelir, relay yalnızca şifreli mesajları taşır. Ayrıntılar
[kullanım rehberinde](docs/GUIDE.md#your-phone-or-another-computer) (İngilizce).

### WSL2'de telefon bağlantısı

Relay ya da Tailscale'in https'i kuruluysa bunların hiçbiri gerekmez: i-mux telefonu o zaman
yalnızca bu bilgisayara sunar. Aynı Wi-Fi'deki telefon WSL2'de çalışan i-mux'a bağlanamıyorsa, Windows'ta
`%UserProfile%\.wslconfig` dosyasına mirrored ağ ayarını ekleyin:

```ini
[wsl2]
networkingMode=mirrored
```

Dosyayı kaydedin, PowerShell'de `wsl --shutdown` çalıştırın ve WSL'yi yeniden açın. WSL'de
`imux remote` çalıştırıp gösterilen adresteki port numarasını not edin. **Yönetici PowerShell**'de
WSL güvenlik duvarında bu porta izin verin (`8765` yerine kendi portunuzu yazın):

```powershell
New-NetFirewallHyperVRule -Name imux-phone -DisplayName "i-mux Phone" -Direction Inbound -VMCreatorId '{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}' -Protocol TCP -LocalPorts 8765 -Action Allow
```

Son olarak WSL'de `imux remote connect` çalıştırıp yeni QR kodunu okutun.

## Devir nasıl çalışır

i-mux her agent'ın yerel oturum dosyalarını ve `git status` çıktısını okur. Kısa bir devir
belgesini `~/.imux/handoffs` altına yazar ve yeni agent'a onu okumasını söyler. Agent bağlamı
aldığını söyler ve sizi bekler; kendi başına işe girişmez.

Bölmede daha önce çalışmış bir agent'a geri dönmek onun kendi oturumunu sürdürür. Agent yalnızca
aradan geçen kısmı öğrenir.

## <img src="docs/images/icons/lock.svg" width="22" alt=""> Gizlilik

- Telemetri, hesap ya da API anahtarı yok. i-mux yalnızca yerel dosyaları okur.
- Devir belgesi yalnızca geçtiğiniz agent'ın sağlayıcısına gider.
- Gizli bilgiler elden geldiğince maskelenir. Her devri `imux handoff --print` ile önizleyin.
- Paylaşılan makinelerde devrin `ps`'te görünmemesi için `[handoff] inject = "paste"` ayarlayın.

Ayrıntılar: [Handoff format](docs/HANDOFF.md).

## Kaldırma

- **macOS, Linux, WSL:** `~/.local/bin/imux`, `~/.local/bin/imux-core` ve `~/.imux`'u silin.
  Kabuk profilinizden `# Added by the imux installer` ile işaretli satırı kaldırın.
- **Windows:** i-mux'u **Ayarlar → Uygulamalar**'dan kaldırın. PowerShell ile kurduysanız
  `%LOCALAPPDATA%\Programs\i-mux` klasörünü silin ve kullanıcı `PATH`'inizden çıkarın.

## <img src="docs/images/icons/book.svg" width="22" alt=""> Belgeler (İngilizce)

| | |
|---|---|
| [User guide](docs/GUIDE.md) | Tüm görünümler, tuşlar ve ayarlar |
| [Configuration](docs/CONFIG.md) | `config.toml` başvurusu |
| [Handoff format](docs/HANDOFF.md) | Yeni agent'a ne gider |
| [Limits](docs/LIMITS.md) | Kullanım ve limitler nasıl okunur |
| [Agent bus](docs/AGENT-BUS.md) | Agent'lar arası mesajlar |
| [Plugins](docs/PLUGINS.md) | Eklenti kurmak ve yazmak |
| [Troubleshooting](docs/TROUBLESHOOTING.md) | Sık sorunlar ve çözümleri |
| [Architecture](ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) | Geliştiriciler için |

## <img src="docs/images/icons/law.svg" width="22" alt=""> Lisans

[MIT](LICENSE). Simgeler [Nerd Fonts](https://www.nerdfonts.com)'tan alınmıştır: Codicons
(CC BY 4.0, Microsoft), Font Awesome (CC BY 4.0) ve Material Design Icons (Apache 2.0).
