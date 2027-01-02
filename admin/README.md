# JARVIS Flow v0.12 管理後台

**v0.12** [AI 任務規劃、MCP 工具調度與商品網址預覽](../wordpress/README.md) · `/task goal:規劃全站商品網址 SEO、AIO、GEO 優化，列出新舊網址對照表`。預設不授予網址寫入。

**v0.11** [三帳號部署、驗證器與用量說明](../deploy/README.md)。新版文案 API 明確拒絕時自動退回預扣。

## v0.10 AI 與網站授權管理中心

管理員登入 `/admin/access-center`。伺服器升級前，在 JARVIS_MCP_DIR（預設 /etc/jarvis-mcp）建立 32 個隨機位元組的 vault.key，僅 root 和執行 Bot、管理橋接程式的服務帳號可讀。禁止覆蓋既有檔案。分開保管金鑰與 jarvis.sqlite 備份，遺失金鑰須重設憑證。請使用 HTTPS，停用除錯及請求內容紀錄。

- 正式派工預設關閉。升級後在此重新輸入 Codex、Claude Code、文案 AI 及網站寫入憑證，舊版環境變數及 .write-auth 不自動匯入。原生 MCP 唯讀憑證不變。留空保留已存憑證。移除只停用本服務端的金鑰，還需到供應商撤銷。
- 每個服務共用一份 UTC 月預算。例如預算 1000 美分，每次預留 25 美分，上限 30 次，最多執行 30 次。扣額後即使失敗也不退。輪替不重置。CLI 按代理啟動次數計，文案按請求計，實際帳單可能高於預留金額。舊版本機信任模式與獨立 CLI 測試不受此預算約束。
- 先在 MCP 專案管理中心綁定，再選網站設定停用、唯讀或核准後寫入。唯讀可查詢及預覽，停用會拒絕網站任務及後台檢測。寫入需要另存 WordPress 使用者與專用應用程式密碼。擁有者及勾選的 Discord 身分組可核准和還原，同一人可提案及核准。查詢角色另行配置。調整綁定後重新確認權限。
- 設定對下次操作生效。後台只顯示憑證儲存狀態，儲存不會向供應商驗證金鑰。請先用測試帳號和測試站驗證。


## MCP 專案管理中心

1. 同步更新 Go 執行檔和 Laravel 後台。在主機的 `/etc/jarvis-mcp/sites.json` 設定核准的網站，例如 `{"shop.example.org":"示範商店"}`。僅填入自己管理的公開 HTTPS 網域，不含路徑。由主機管理員維護，勿允許網頁程序寫入。如使用 JARVIS_MCP_DIR 自訂路徑，Bot 和 PHP 需設為相同值。
2. 在 `/admin/mcp-projects` 選擇網站、伺服器、主頻道及一個可查詢身分組，儲存後按「測試唯讀連線」。每個網站綁定一個主頻道，儲存會更新該網站的舊綁定。設定存於 State/mcp-projects.json。解除綁定保留網站與 Discord 頻道。
3. 重啟 Bot 以便在新伺服器註冊指令。指定身分組或設定的 Owner 可直接在該頻道使用 `/site`，回覆僅操作者可見。無須討論串、GitHub 或 AI 金鑰。

公開查詢透過 Go MCP SDK 的程序內 client/server 進行 initialize、tools/list 與 tools/call。四個工具僅 GET WordPress posts、categories 及 WooCommerce Store API products、products/categories，固定採用 index.php?rest_route=，讀取總筆數與前五項名稱。Discord 摘要只列前三項。轉接器不開放網路監聽，不跟隨重新導向。

原生 MCP 檢測獨立於公開查詢。主機可另存 `<網域>.auth`，內容為 Base64 編碼的「WordPress 使用者名稱:應用程式密碼」。Base64 並未加密，請限 root 寫入、專用服務群組讀取，放於上述目錄，禁止提交至版本庫。請使用專用低權限帳號。後台測試僅向同網域的 /index.php?rest_route=/mcp/mcp-adapter-default-server 發出 MCP 初始化及工具探索，不執行遠端工具。若網站要求 OAuth 或其他權限，請先檢查該網站的授權設定。撤銷時請在 WordPress 個人資料中撤銷該應用程式密碼。

## GitHub App 與 Discord 頻道

1. 更新 Go 執行檔和後台。建立 GitHub App，關閉 Webhook，Repository permissions 設 Contents 為 Read-only，保留 Metadata 讀取。在目標帳號或組織安裝，選 Only select repositories，勾選要開放給後台管理員的公開或私人庫。此版支援單一安裝，略過封存庫。
2. 產生 PEM 私鑰，放在網站、工作目錄及版本控制之外，限制為 Bot 帳號可讀。把下列環境變數設在 Go Bot 服務，替換示例數字。Installation ID 可從安裝設定頁網址末段取得。Laravel 不需要私鑰。

   ```ini
   GITHUB_APP_ID=123456
   GITHUB_INSTALLATION_ID=987654
   GITHUB_APP_PRIVATE_KEY_FILE=/etc/jarvis/github-app.pem
   ```

3. 保留現有 config.json。全新純遠端環境可從下方範例開始，換成管理者 Discord ID 和可寫入的絕對路徑。用 Bot 的環境在設定檔所在目錄執行 `./jarvis-flow github-sync` 可立即同步。Bot 執行時每 15 分鐘更新一次，後台重新載入清單即可讀取快照。

   ```json
   {"Owner":"123456789012345678","State":"/var/lib/jarvis","Roots":[],"Projects":[]}
   ```

4. 設好 DISCORD_TOKEN 並啟動 Bot。在專案表單選擇公開或私人庫、來源分支、伺服器及頻道。要開新文字頻道，先給 Bot「管理頻道」權限，按頻道旁的 ＋，輸入名稱、選分類並確認。頻道立即建立並自動選取，取消編輯仍會保留頻道。逾時時先去 Discord 確認再重試。
5. 私人庫請選已限制可見成員的分類，確認 Bot 能查看、發文、建立討論串及上傳附件。未選分類會套用伺服器預設權限。派工身分組限制不會隱藏差異附件。設定身分組、可讀寫路徑和測試後儲存並重啟 Bot。

每次新任務以短效權杖抓取來源分支，在 State 下建立獨立工作目錄。兩個代理共用任務分支，結果回傳 Discord，不會自動推送或開 PR。遠端庫的隔離檢測無法直接讀取部署環境的 .env，仍需另行核對外部服務。

以 VPS 作為主要工作環境。在同一台主機上部署 Go Bot 和 Laravel，Windows、Mac 透過 HTTPS 登入同一個後台。本機開發可另設獨立 config.json 和 State。本機模式的專案路徑指向 Bot 主機上的 Git 工作目錄。

## 安裝

需要 Go（見上層 go.mod）、Git、Composer 2 和 PHP 8.4.1 以上，建議 PHP 8.5，啟用 SQLite、PDO SQLite、intl、mbstring、DOM、zip 等 Composer 所需擴充。PHP 需能使用 proc_open。先按[主專案說明](../README.md)在主機上建立有效的 config.json。團隊模式請填入真實的 Discord ID，並先建立 Git 專案及專用的 State 目錄。

從 repo 根目錄執行以下 Linux 指令。首次安裝時建立 .env 和應用程式金鑰。

```sh
go build -o jarvis-flow .
cd admin
cp .env.example .env
composer install --no-dev --prefer-dist
php artisan key:generate --force
touch database/database.sqlite
php artisan migrate --force
php artisan jarvis:admin you@example.com
```

管理員密碼由主機終端機隱藏輸入，至少 12 個字元。後台不開放公開註冊。每位後台管理員都有全域管理權，可變更團隊專案與記憶。只給可信任的系統管理者建立帳號。

在 VPS 設定 APP_URL 為 HTTPS 網址、SESSION_SECURE_COOKIE=true、APP_DEBUG=false。網站根目錄指向 admin/public，將請求交給 public/index.php。只對管理者開放後台。設定 PHP-FPM 帳戶對 storage、bootstrap/cache、管理員資料庫與 Bot 的 State 目錄有必要的讀寫權限。建議將設定放在獨立私有目錄，用 JARVIS_CONFIG 指定 config.json 絕對路徑，並讓 Bot 在該目錄啟動。設定檔採鎖定及同目錄原子替換，需有目錄寫權限。讓兩個程序以同一服務帳戶讀取 0600 的設定檔，避免覆寫後失去存取權。Go 執行檔、PHP 程式與設定目錄分開放置，透過 JARVIS_BINARY 指定唯讀執行檔的絕對路徑。Discord Token、AI 金鑰和 Docker socket 僅供 Bot 執行服務使用。

## Windows 本機開發

以下用 PHP 8.5 和 PowerShell，從 repo 根目錄執行。既有環境保留 .env 和 APP_KEY。

```powershell
go build -o jarvis-flow.exe .
Set-Location admin
if (!(Test-Path .env)) { Copy-Item .env.example .env }
composer install
if (!(Select-String -Path .env -Pattern '^APP_KEY=.+')) { php artisan key:generate --force }
if (!(Test-Path database/database.sqlite)) { New-Item database/database.sqlite -ItemType File }
php artisan migrate --force
php artisan jarvis:admin you@example.com
php artisan serve --host=127.0.0.1 --port=8080
```

瀏覽 [本機管理後台](http://127.0.0.1:8080/admin)。預設會讀取 repo 根目錄的 config.json 和 jarvis-flow 執行檔，Windows 自動加上 .exe。

## Discord 清單同步

1. 用 Discord Developer Portal 的安裝連結將 Bot 加入要管理的伺服器，讓 Bot 可以查看目標頻道、在討論串發言與附加檔案。更新時請重建 Go 執行檔，再啟動 Bot。只有 Go 服務需要 DISCORD_TOKEN。
2. Bot 成功連線後立即同步，以後每 5 分鐘更新一次。初次建立綁定時可先填妥 config.json 的本機路徑，保留範例的 Discord 欄位，從該目錄執行 `./jarvis-flow discord-sync` 或 PowerShell 的 `.\jarvis-flow.exe discord-sync`。此指令只同步清單，不會註冊指令或派工。
3. 開啟「專案與權限」，按「重新讀取清單」取得主機上最近一次成功同步的資料。清單顯示名稱及 ID，切換伺服器後須重選父頻道及各身分組。父頻道包含文字、公告、論壇和媒體頻道。選單排除 @everyone 與由整合服務管理的身分組。擁有者仍以 Discord 使用者 ID 指定。
4. 確認路徑與權限，儲存後重啟 Bot。Go 會再次核對每組綁定。若清單顯示已失效，請重新選擇或移除該項目。清單列出 Discord API 回傳的頻道，請另行確認 Bot 在目標討論串的實際權限。

清單存於 State/discord-directory.json，只含名稱、ID 和更新時間。同步失敗保留上次成功的資料，超過 10 分鐘會提示。首次同步前仍可手動輸入 ID。若要更換 Bot，請先用新 Token 完成同步，再編輯綁定。

## 日常操作

- **工作區總覽** 顯示檔案中設定的伺服器、頻道與身分組數量，以及最近的操作。數字反映已儲存的設定，Discord 連線狀態請查看 Bot 日誌。
- **專案與權限** 可新增、移除或編輯頻道綁定，依序設定角色。路徑支援單一檔案、目錄加 /**、全域 **。輸入測試命令與路徑後按 Enter 分項確認。Owner、State 和 Roots 由主機設定，團隊模式下無法從瀏覽器擴張這些邊界。保留至少一個綁定。儲存後重啟 Bot。多人同時編輯時，版本過期者必須重新整理。
- **從 v0.1 轉換** 後台會要求填入 Owner、映像、容器測試參數及角色權限。儲存時將原始檔備份至 config.json.legacy-雜湊值，舊 Repo 為初始 Roots。變更既有專案的伺服器、頻道或路徑會切換到相應的記憶範圍。
- **記憶管理** 可新增全域、伺服器、專案及指定討論串的永久記憶，並移除或還原。後台共用 Go 的敏感字串檢查、每範圍 30 筆上限與操作稽核。個人暫存記憶由 Discord Bot 在記憶體內管理。
- **操作紀錄** 顯示最近 150 筆 Bot 稽核資料，時間為 UTC。後台記憶操作以 web/管理員編號記錄，設定異動記在 Laravel log。

## 專案隔離檢測中心

以管理員登入 `/admin/isolation`，選擇兩筆已綁定的專案頻道，按「執行隔離檢測」。切換選項會清除舊結果。只有一筆綁定時，請先到「專案與權限」新增第二筆。檢測使用當下已儲存的設定，Bot 若尚未重啟，執行中的規則可能不同。

檢測會在後台主機唯讀比對目錄、Git 共用目錄、Discord 父頻道與角色、記憶範圍、工作目錄規則，以及以下資源。後台服務帳戶需要讀取兩邊的專案資料。沒有權限時可保留「資料不足」，不要將正式環境的金鑰貼進後台。報告只回傳判定和處理建議。

| 項目 | 比對依據 |
| --- | --- |
| 資料庫 | DB_URL、DATABASE_URL 或 DB_CONNECTION、DB_HOST、DB_PORT、DB_DATABASE。SQLite 需能解析檔案位置 |
| Redis | REDIS_URL 或 REDIS_HOST、REDIS_PORT，另檢查 REDIS_DB、REDIS_CACHE_DB、REDIS_PREFIX、CACHE_PREFIX |
| 儲存 | storage、public/storage、LARAVEL_STORAGE_PATH、STORAGE_PATH、FILESYSTEM_ROOT、UPLOAD_PATH 以及 AWS_BUCKET、S3_BUCKET、端點和前綴 |
| 外部 API | 常見 API_URL、API_BASE_URL、BASE_URL、API_ENDPOINT、WEBHOOK_URL 主機，以及 API_KEY、API_TOKEN、TOKEN 等憑證值 |

「有重疊」請優先確認是否應分離。「需確認」可能是刻意共享，例如全域記憶或同一 API 供應商。「設定不同」只表示已辨識的設定有差異。「資料不足」表示無法比較。解析限根目錄的一般 .env 檔案，大小上限 1 MiB。檢測不執行專案程式、不連線資料庫或外部服務，也無法辨識所有環境覆寫、DNS 別名、容器掛載、Git 遠端或雲端帳戶權限。

## 驗證

先重新建置同版本的 Go 執行檔，於 admin 目錄執行 composer install 與 php vendor/bin/phpunit。測試使用獨立暫存設定、SQLite 記憶庫與記憶體使用者資料庫。於 repo 根目錄執行 go test ./... 可驗證 Bot 及命令介面。


## v0.8 統一派工

在綁定的文字頻道用 `/task` 自動建立公開討論串，頻道成員可見。已在討論串內就沿用原串。Bot 需要建立公開討論串及在討論串傳送訊息的權限。新伺服器完成綁定後請重啟 Bot。

- GitHub 頻道沿用專案身分組、可寫路徑和 AI 憑證檢查。可用 `first` 調整順序。
- MCP 頻道由指定身分組或 Owner 使用。輸入 `/task goal:列出商品分類`、`查詢商品`、`列出文章`、`文章分類` 或 `網站概況`。使用公開唯讀轉接器，回傳總數與每類前五筆名稱，不使用 AI 或原生寫入權限。僅自己查看請在主頻道用 `/site`。

## v0.9 商品文案審核

- 在網站頻道輸入 `/task goal:店裡有哪些商品分類`。本機以中文字元雙連詞和最近鄰分類辨識查詢，不傳給外部模型。
- `/task goal:商品 #57 短描述改成「新文案」` 直接預覽。一次限一個已發布商品的短描述首段，僅接受純文字段落，原欄位與新版各限 650 字。預覽對頻道成員可見。
- `/task goal:請幫商品 #57 改寫短描述，語氣親切` 需另啟用生成式 AI。在授權管理中心填入支援 Chat Completions 的模型 ID。需求、商品名稱及原首段會送到 OpenAI 並產生費用。
- 15 分鐘內由提案人核准唯讀草稿或取消。開啟寫入後由擁有者或發布身分組核准。已核准的唯讀草稿不能事後發布。
- 寫入走 WooCommerce REST wc/v3，使用專用帳號，需 GET/PUT products/{id} 與 edit context 權限。先在測試站確認權限。
- 在原串輸入 `/task goal:修改紀錄` 列出自己的最近十筆，再輸入 `/task goal:修改紀錄 1` 看指定提案。成功寫入後按「還原為上方原文」。核准與還原會先比對完整欄位，外部並行寫入仍可能在讀寫間發生。結果不明時先人工核對，不自動重送。原文、新文及操作紀錄保存在主機 jarvis.sqlite，請保護資料庫與備份。
