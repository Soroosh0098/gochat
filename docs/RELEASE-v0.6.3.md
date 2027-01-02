# GoChat v0.6.3 (Development Preview)

GoChat is an open-source, self-hosted messenger with an embedded web interface, local SQLite database, English and Persian support, and no separate runtime or package downloads required for installation.

## What's included

- Private and group conversations, replies, reactions, file uploads, in-chat image/audio/video viewing, compatible WAV voice recordings, and one-/two-sided direct-chat deletion.
- Invite-only accounts, unique-ID discovery, chat-scoped online presence, optional end-to-end encrypted conversations, administrative controls, and local backups.
- Seven browser games with chat invitations, transparent turn indicators and fullscreen portrait/landscape layouts: tic-tac-toe, Connect Four, backgammon, Hokm, Snakes & Ladders, Haft Khabis, and Texas Hold’em (virtual points only). Three games support up to five players.
- Installable progressive web app (PWA), installed/server version display and user-initiated updates.
- Single-executable offline Linux installer for x86-64 and ARM64, optional HTTPS, portable foreground mode, and backed-up offline upgrades.

## Install on Linux in minutes

1. Download the file for your server architecture from the assets below, plus **SHA256SUMS** if you want to verify the transfer. Use `uname -m`: `x86_64` means amd64, `aarch64` means arm64.
2. Transfer the binary to the server if needed. No Docker, Go, Node.js, database package, package mirror, or Internet connection is required **on the target server**.
3. For an x86-64 Linux server with systemd, run:

```bash
sha256sum --ignore-missing -c SHA256SUMS  # if the checksum file is present
chmod +x gochat-v0.6.3-linux-amd64.run
sudo ./gochat-v0.6.3-linux-amd64.run install
```

On ARM64, replace the filename with `gochat-v0.6.3-linux-arm64.run`.

4. Accept or customize the suggested address, confirm HTTP if you choose it, and wait for the installer to check health. Open the printed address in a browser and use the private one-time setup token to create the server owner. Invite others from Settings.

**HTTPS is optional.** Use HTTP only on a trusted private network; it does not protect passwords or chats in transit. Public deployments should use HTTPS with a trusted certificate or an existing reverse proxy. Browser encryption, microphone access and PWA installation require a secure context (HTTPS or localhost). No certificate is downloaded automatically during offline setup.

## Optional Windows portable mode

Extract the Windows AMD64 ZIP, then from PowerShell in its extracted folder:

```powershell
.\gochat.exe run --origin http://localhost:8080 --data-dir .\data
```

Open the printed address and follow the first-run setup. The Windows package is
cross-compiled; the automated service-installation and browser tests were run on
Linux. The `install` service command is for Linux only.

## Full guides

- [Installation guide (English)](https://github.com/Soroosh0098/gochat/blob/v0.6.3/docs/INSTALL.en.md)
- [راهنمای نصب فارسی](https://github.com/Soroosh0098/gochat/blob/v0.6.3/docs/INSTALL.fa.md)

The standalone guides are also release assets; compressed Linux/Windows packages include the manuals, licenses, and deployment examples.

## Assets and validation

- `.run`: self-contained Linux binaries with a built-in installer.
- `.tar.gz`: Linux package with executable and documentation.
- `.zip`: Windows x86-64 portable package (the Linux systemd installer does not apply).
- `SHA256SUMS`: SHA-256 integrity hashes.

The application passed Go race tests, browser tests with independent users, seven-game and five-player gameplay tests, full-screen orientations, voice/media playback, PWA update, real Linux systemd installation, and isolated-network execution. Physical iOS/Android devices were not available. Ordinary conversations are server-readable, encryption is opt-in and not independently audited, and older backups/downloaded media cannot be remotely erased. This is a development preview, not a production security certification.

---

**آموزش سریع فارسی:** فایل مناسب پردازندهٔ سرور را دانلود و منتقل کنید؛ با دستورهای بالا اجازهٔ اجرا بدهید و نصب را آغاز کنید. آدرس و توکن یک‌بارمصرف ساخت مدیر نمایش داده می‌شود. نصب روی سرور به اینترنت، داکر یا دیتابیس جدا نیاز ندارد. برای شبکهٔ عمومی HTTPS معتبر توصیه می‌شود. برای جزئیات به [راهنمای نصب فارسی](https://github.com/Soroosh0098/gochat/blob/v0.6.3/docs/INSTALL.fa.md) مراجعه کنید.
