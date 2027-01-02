# JARVIS Flow ｜ 賈維斯 AI 工作流

**v0.12** [AI 任務規劃、MCP 工具調度與商品網址預覽](wordpress/README.md) · `/task goal:規劃全站商品網址 SEO、AIO、GEO 優化，列出新舊網址對照表`。預設不授予網址寫入。

**v0.11** [三帳號部署、驗證器與用量說明](deploy/README.md)。新版文案 API 明確拒絕時自動退回預扣。

## v0.10 AI 與網站授權管理中心

管理員登入 `/admin/access-center`。伺服器升級前，在 JARVIS_MCP_DIR（預設 /etc/jarvis-mcp）建立 32 個隨機位元組的 vault.key，僅 root 和執行 Bot、管理橋接程式的服務帳號可讀。禁止覆蓋既有檔案。分開保管金鑰與 jarvis.sqlite 備份，遺失金鑰須重設憑證。請使用 HTTPS，停用除錯及請求內容紀錄。

- 正式派工預設關閉。升級後在此重新輸入 Codex、Claude Code、文案 AI 及網站寫入憑證，舊版環境變數及 .write-auth 不自動匯入。原生 MCP 唯讀憑證不變。留空保留已存憑證。移除只停用本服務端的金鑰，還需到供應商撤銷。
- 每個服務共用一份 UTC 月預算。例如預算 1000 美分，每次預留 25 美分，上限 30 次，最多執行 30 次。扣額後即使失敗也不退。輪替不重置。CLI 按代理啟動次數計，文案按請求計，實際帳單可能高於預留金額。舊版本機信任模式與獨立 CLI 測試不受此預算約束。
- 先在 MCP 專案管理中心綁定，再選網站設定停用、唯讀或核准後寫入。唯讀可查詢及預覽，停用會拒絕網站任務及後台檢測。寫入需要另存 WordPress 使用者與專用應用程式密碼。擁有者及勾選的 Discord 身分組可核准和還原，同一人可提案及核准。查詢角色另行配置。調整綁定後重新確認權限。
- 設定對下次操作生效。後台只顯示憑證儲存狀態，儲存不會向供應商驗證金鑰。請先用測試帳號和測試站驗證。


> One Discord. Multiple AI Agents. One Workflow.

**v0.10** 新增 [AI 與網站授權管理中心](admin/README.md)。 支援商品短描述預覽、核准與還原。 [MCP 專案管理中心](admin/README.md) 支援 WordPress + WooCommerce 唯讀查詢。網站綁定和程式碼專案各用獨立頻道。在網站主頻道輸入 `/site` 即可查看商品、文章與分類摘要，不需 AI 金鑰。

## 第三階段隔離測試

在專用服務帳號的 Rootless Docker 中執行 `docker build -t jarvis-agents:phase3 -f Dockerfile.agents .`，另備 `alpine:3.21`。Bot 使用該帳號的 Docker socket，容器只掛載任務副本。測試容器斷網，代理容器仍須連線。不要把主機 Docker socket 掛進容器。

測試專案使用獨立的 `jarvis-test` 儲存庫。角色只讀 README.md，只寫 src/**。測試命令應檢查 src/handoff.txt 依序為 codex 和 claude 兩行。這是交接測試規格，其他任務請改用專案自己的測試。

從含有 config.json 的服務工作目錄執行已編譯的 Go 測試程式，傳入 `-test.run TestGitHubSandboxHandoff -test.v`。設定 `JARVIS_HANDOFF_TEST=fixture` 使用真實 GitHub App 讀取 main 和斷網的腳本代理。設定 `live` 才會付費呼叫兩個模型。兩種模式都使用臨時工作目錄，不推送、不發送 Discord 訊息。若 systemd 使用 PrivateTmp，TMPDIR 必須指向 Docker 也可見的私有目錄。

以下金鑰載入方式只適用獨立交接測試。Windows 可執行 `scripts/set-demo-keys.ps1 -Target demo`，以 SSH 將兩把獨立測試金鑰存入主機 /etc/jarvis。由 systemd 服務載入以下設定並重新啟動。切勿把私鑰加入 Git。

```ini
[Service]
LoadCredential=CODEX_API_KEY:/etc/jarvis/codex.key
LoadCredential=ANTHROPIC_API_KEY:/etc/jarvis/claude.key
```

上線前請在相同容器限制下測試 `codex sandbox linux /bin/echo OK`。部分 Docker 主機不支援巢狀命名空間，這會影響 Codex 的 shell 工具。請勿為此授予 privileged 或關閉主機防護。

**v0.6** 在[管理後台](admin/README.md)挑選 GitHub App 授權的公開或私人儲存庫和來源分支，綁定既有 Discord 頻道或直接建立文字頻道。原有本機 Git 專案仍可使用。

Discord Bot 顯示名稱建議使用 **Jarvis**。

在 Discord 討論串開啟任務，讓 Codex 與 Claude Code 依序修改同一條本地 Git 分支。程式使用 Laravel Go 的 process runner 啟動 Git、兩個 CLI 和專案測試，使用 DiscordGo 連線 Discord Gateway。

## v0.5 Discord 下拉選單

將 Bot 邀入伺服器，重新建置 Go 執行檔並啟動。Bot 連線後立即同步，之後每 5 分鐘更新。首次綁定也可以在 config.json 所在目錄執行 `./jarvis-flow discord-sync`（Windows 使用 `.\jarvis-flow.exe discord-sync`）。進入後台「專案與權限」，依序選伺服器、父頻道和身分組。詳見[清單同步與權限](admin/README.md#discord-清單同步)。

## v0.4 管理後台

[Laravel 13 + Filament 5 安裝與操作說明](admin/README.md) · [團隊設定範例](config.team.example.json)

在 VPS 上讓管理後台與 Go Bot 共用一份設定與 SQLite 記憶庫，Windows 和 Mac 透過瀏覽器登入。後台可管理 Discord 頻道綁定、專案路徑、Docker 映像、測試參數、身分組讀寫規則、永久記憶與操作紀錄。後台帳戶與 Discord 角色分開管理。設定變更須重新啟動 Bot，記憶變更從下次派工生效。

## v0.2 團隊權限

多人使用請以 [config.team.example.json](config.team.example.json) 建立本機 `config.json`。舊版 `config.example.json` 會進入本機信任模式，可操作整個工作樹及執行本機測試。切換時請保留原設定備份，逐個專案轉換，重啟 Bot。

1. 安裝 Go、Git、Docker，啟動 Linux 容器引擎。使用 PowerShell 建立代理映像。

   ```powershell
   Get-Content Dockerfile.agents -Raw | docker build -t jarvis-agents:local -
   ```

2. 在本機設定環境變數 `DISCORD_TOKEN`、`CODEX_API_KEY` 和 `ANTHROPIC_API_KEY`。兩個代理各自只接收自己的 API 金鑰，使用 API 計費。映像內的程式可以讀取其環境變數，應使用專用、限額的金鑰。測試容器停用網路，不傳入金鑰。
3. 填入 Owner 的 Discord 使用者 ID，將 State 設在所有 Git 專案之外。Roots 列出可綁定的本機目錄。Projects 每筆指定 Guild、父頻道 Channel、Git 根目錄 Repo、映像與測試參數。可在不同伺服器建立多筆綁定。變更設定後重新啟動。
4. Roles 使用 Discord 角色 ID。多個角色符合時採用第一筆，Owner 也必須持有對應角色才能使用該頻道。Read 提供唯讀參考檔，Write 同時允許讀寫。未設定 Write 的角色無法派工。支援精確檔案、目錄加 `/**` 及全域 `**`，以斜線分隔。Protected 優先拒絕。請勿使用 @everyone。使用 Discord 頻道權限限制誰能下載結果附件。
5. Test 是在 TestImage 內執行的參數陣列。範例適用於無外部依賴的 Node 測試。Laravel 等專案需自備含依賴的映像，在容器內將依賴複製到 /workspace，再執行測試。映像需能直接接收設定的命令。工作目錄掛載會遮住映像原有的 /workspace。
6. 依下方 Discord 安裝步驟授權後執行 `go run .`。在討論串輸入 `/whoami` 查看自己的權限，再用 `/task` 派工。

每輪 AI 只收到授權的追蹤檔副本及共用的專案規範。Bot 驗證所有差異後才寫回 Git 工作樹，提交前再次逐檔檢查。常見敏感路徑（例如 .env、.git、私鑰）及符號連結不會提供給代理。測試容器收到完整追蹤檔副本，排除內建敏感路徑，包含測試需要的 Protected 檔案。團隊模式回傳測試結論，完整測試 stdout 不會上傳。請使用可信任的儲存庫、映像及測試設定。代理可連網，路徑規則與憑證格式偵測都無法判斷所有機密內容。

## v0.3 記憶與交接

在指定頻道的任務討論串內使用指令。Bot 只在派工時擷取一次記憶，兩位代理共用同一份內容。規則由程式獨立檢查，記憶文字無法授予權限。

| 指令 | 用途 |
| --- | --- |
| `/memory action:add scope:project text:使用繁體中文` | 新增專案規則 |
| `/memory action:list scope:project` | 查看記憶及 ID |
| `/memory action:remove scope:project text:3` | 移除 ID 3 |
| `/memory action:history scope:project` | 列出已移除的記憶 |
| `/memory action:restore scope:project text:3` | 還原 ID 3 |
| `/flashmemory action:add text:只修改版面` | 個人於此串下次派工使用一次，可用 list 查看、clear 清除 |
| `/note text:請補上手機版測試` | 任務發起人在第一輪期間補充交接需求 |

global 由 Owner 管理，所有已授權伺服器共享。guild 由 Owner 管理，限同一伺服器。project 依伺服器、頻道及專案路徑區隔。thread 另依討論串區隔。後兩種由 Owner 或 ManageMemory 角色管理。授權角色可讀取當前範圍的記憶。每個範圍最多 30 筆有效記憶，每筆最多 300 字。暫存記憶每人每串最多 10 筆，隨程序結束清除。已送出的任務補充保留在任務目錄 notes.txt。

State 下的 jarvis.sqlite 以明文儲存永久記憶、已移除的項目及 audit 操作紀錄。請限制主機帳戶的存取權限。團隊任務資料位於 State/伺服器ID/專案名/頻道ID/討論串ID。設計參考 [kiro-discord-bot](https://github.com/nczz/kiro-discord-bot) 的頻道記憶、暫存記憶及工作目錄限制。

## v0.1 相容模式與 Discord 安裝

1. 安裝 Go（版本見 go.mod）、Git、Codex CLI 與 Claude Code，並在執行 Bot 的作業系統帳戶登入兩個 CLI。Windows 需要 git.exe、codex.exe、claude.exe 在 PATH 內。
2. 在 Discord Developer Portal 建立 Application 與 Bot，以 bot 和 applications.commands scopes 安裝到伺服器。讓 Bot 能查看專案頻道、在討論串傳送訊息及附加檔案，並確保它能進入目標討論串。
3. 複製 config.example.json 為 config.json。填入伺服器、父頻道與可派任務的角色 ID。Repo 指向已有 commit 的本機 Git 專案；State 指向 repo 外的專用絕對路徑。Test 是本機可直接啟動的測試程式及參數，例如 ["php","artisan","test"]。測試所需依賴請在工作樹可取得的位置預備好。
4. 在本機設定 DISCORD_TOKEN 環境變數。在本目錄執行 `go run .`，保持程式運作。請使用受信任的專案與角色，因為任務會在主機上修改檔案並執行專案測試。
5. 在專案頻道開一個討論串，輸入 `/task goal:新增提醒並補上測試 first:Codex`。選 Claude Code 即可反轉順序。在串內發出的普通訊息不會更新執行中的需求。

## 本機模式的交棒與結果

每串限一個任務。Bot 從 Repo 當前 HEAD 建立 discord/<討論串ID> 分支，每輪將檔案變更提交，再把起點和最新 commit 交給下一位。合併前可自行檢查兩次提交。Bot 會在原串回報 commit、測試結論，並附累積 changes.patch 和 tests.txt。單一附件超過 4 MiB 時，請從 State/<討論串ID> 取回原檔。

中斷時保留 worktree、分支與已完成的提交，主機日誌記錄錯誤。重新啟動不會自動重跑編輯。可在 State/<討論串ID>/tree 用 git status 與 git log 檢查現場，再以新的討論串開獨立任務。每次 CLI 和測試的時間上限為 30 分鐘。

## 專案規範

第一輪開始後，可在原串輸入 `/note text:請特別檢查重複提醒`。第二位代理接手前會讀取所有已接受的補充。跨任務通用的專案規則請提交至目標 repo 根目錄的 `JARVIS.md`（舊專案仍可使用 `CORTEX.md`，兩者並存時優先讀取 `JARVIS.md`）；兩位代理均讀取任務起點的同一版本。這套設計參考了[一介資男介紹的專案綁定、討論串隔離與記憶分層](https://www.mxp.tw/13486/)。

## 驗證

執行 `go test ./...`。測試以臨時 Git repo 和模擬編輯器驗證兩種交棒順序、版本傳遞、累積差異、主工作目錄隔離與重複派工。

PowerShell 設定 `$env:JARVIS_DOCKER_TEST="1"` 後執行 `go test -count=1 -v ./...`，可用 alpine:3.21 實測容器隔離、兩輪交棒與提交前拒絕越權變更。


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
