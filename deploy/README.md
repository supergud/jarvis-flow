# JARVIS Flow v0.11 • Linux 服務隔離

標準部署採用三個無互動登入的 Linux 帳號。部署前請備份 Laravel SQLite、.env、Bot 設定與狀態，另行保管 vault.key。測試環境或 Windows 未設定 socket 時沿用舊本地模式，不具備這層帳號隔離。

| 身分 | 能使用 | 不直接持有 |
|---|---|---|
| jarvis-web | PHP-FPM、Laravel SQLite、工作階段、管理 socket | Bot SQLite、機密庫、Docker |
| jarvis | Discord、GitHub App、管理橋接、核准和預算、Git 工作樹及受控差異匯入 | PHP 工作階段、Docker daemon |
| jarvis-worker | 獨立 rootless Docker、任務快照、單次代理金鑰 | 金鑰庫、Discord、GitHub App 或 WordPress 憑證 |

後台可以提交新金鑰及管理設定，不能要求橋接程式回傳舊金鑰。輸入新金鑰時 PHP 仍會短暫接觸明文，管理權限仍需嚴格控管。勿記錄 HTTP 請求內容。管理橋接與 Bot 同 UID，請一起視為高信任服務。

## 安裝順序

1. 建立上述帳號及各自的私人目錄。為 Worker 配置不重疊的 subordinate UID/GID、systemd linger 及 rootless Docker。在 Worker 下預載可信的 jarvis-agents:phase3、alpine:3.21。若專案使用 jarvis-agents:local，請預載受信任的對應版本。只允許 ipc.go 中列出的映像，禁止執行時自動下載。每份快照最多 48 MiB、兩萬個檔案。Worker 串行處理。
2. 安裝編譯後的 /opt/jarvis-flow/bin/jarvis-flow，擁有者 root。建立 /var/lib/jarvis-worker/jobs，擁有者 jarvis-worker，權限 0700。確認 Bot 的 config.json 在 /var/lib/jarvis/config。Bot 的 State、設定目錄設為 0700。主金鑰放在 /etc/jarvis-mcp/vault.key，root:jarvis 0640。
3. 以實際 UID 替換 systemd 服務模板的 WORKER_UID 和 BOT_UID，將兩組 .service 和 .socket 安裝至 /etc/systemd/system。將 isolation.conf 裝在 jarvis-flow.service.d，移除舊 Docker 環境設定。執行 systemctl daemon-reload 及 systemctl enable --now jarvis-admin.socket jarvis-worker.socket。兩個 socket 都為 0600。先跑交接測試再停用 Bot 原有的 Docker daemon。切換後重啟 Bot。
4. PHP-FPM 專屬 pool 改用 jarvis-web，Laravel 程式碼由 root 持有，只授予 storage、bootstrap/cache、私有 SQLite 目錄寫入權。後台 .env 採 root:jarvis-web 0640，設定 DB_DATABASE 為私人 SQLite 絕對路徑、JARVIS_ADMIN_SOCKET=/run/jarvis-admin.sock、JARVIS_REQUIRE_MFA=true、APP_DEBUG=false、SESSION_SECURE_COOKIE=true。用 jarvis-web 執行 php artisan migrate --force、清除快取，重載 pool。管理員首次登入須自行掃描驗證器 QR Code 並離線保存復原碼。
5. 測試未登入重新導向、MFA 註冊入口、管理讀取、API 模型連線、跨帳號拒絕、交接測試及還原流程。GitHub 合成任務使用 JARVIS_HANDOFF_TEST=fixture，為測試程序傳入同一個 JARVIS_WORKER_SOCKET 及 GitHub App systemd 憑證。不要把機密放進測試輸出。

## 用量和回復

文案 API 只在確認 HTTP 400、401、403、404、422 或 429 拒絕時退回此次預扣和次數。網路逾時及伺服器錯誤保留預扣。HTTP 200 後依回應 usage 累計輸入、快取與輸出。GPT-4.1 mini 標準估算每百萬 tokens 分別為 US$0.40、0.10、1.60，未計贈額。其他模型標示未計價。CLI 仍按啟動次數預留，不估算實際 token。預算或次數達 80% 時在任務回覆附警告。測試連線只查模型，不推論可用餘額。

回復時先停止派工、保留最新 SQLite 和稽核紀錄；切回相符版本的 PHP pool、環境、服務執行檔、容器服務與程式碼，再重載服務。勿覆寫最新使用紀錄。已註冊 MFA 的主機不得直接降級成僅密碼對外開放。
