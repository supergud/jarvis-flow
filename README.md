# JARVIS Flow ｜ 賈維斯 AI 工作流

> One Discord. Multiple AI Agents. One Workflow.

Discord Bot 顯示名稱建議使用 **Jarvis**。

在 Discord 討論串開啟任務，讓 Codex 與 Claude Code 依序修改同一條本地 Git 分支。程式使用 Laravel Go 的 process runner 啟動 Git、兩個 CLI 和專案測試，使用 DiscordGo 連線 Discord Gateway。

## 本機啟動

1. 安裝 Go（版本見 go.mod）、Git、Codex CLI 與 Claude Code，並在執行 Bot 的作業系統帳戶登入兩個 CLI。Windows 需要 git.exe、codex.exe、claude.exe 在 PATH 內。
2. 在 Discord Developer Portal 建立 Application 與 Bot，以 bot 和 applications.commands scopes 安裝到伺服器。讓 Bot 能查看專案頻道、在討論串傳送訊息及附加檔案，並確保它能進入目標討論串。
3. 複製 config.example.json 為 config.json。填入伺服器、父頻道與可派任務的角色 ID。Repo 指向已有 commit 的本機 Git 專案；State 指向 repo 外的專用絕對路徑。Test 是本機可直接啟動的測試程式及參數，例如 ["php","artisan","test"]。測試所需依賴請在工作樹可取得的位置預備好。
4. 在本機設定 DISCORD_TOKEN 環境變數。在本目錄執行 `go run .`，保持程式運作。請使用受信任的專案與角色，因為任務會在主機上修改檔案並執行專案測試。
5. 在專案頻道開一個討論串，輸入 `/task goal:新增提醒並補上測試 first:Codex`。選 Claude Code 即可反轉順序。在串內發出的普通訊息不會更新執行中的需求。

## 交棒與結果

每串限一個任務。Bot 從 Repo 當前 HEAD 建立 discord/<討論串ID> 分支，每輪將檔案變更提交，再把起點和最新 commit 交給下一位。合併前可自行檢查兩次提交。Bot 會在原串回報 commit、測試結論，並附累積 changes.patch 和 tests.txt。單一附件超過 4 MiB 時，請從 State/<討論串ID> 取回原檔。

中斷時保留 worktree、分支與已完成的提交，主機日誌記錄錯誤。重新啟動不會自動重跑編輯。可在 State/<討論串ID>/tree 用 git status 與 git log 檢查現場，再以新的討論串開獨立任務。每次 CLI 和測試的時間上限為 30 分鐘。

## 驗證

第一輪開始後，可在原串輸入 `/note text:請特別檢查重複提醒`。第二位代理接手前會讀取所有已接受的補充。跨任務通用的專案規則請提交至目標 repo 根目錄的 `JARVIS.md`（舊專案仍可使用 `CORTEX.md`，兩者並存時優先讀取 `JARVIS.md`）；兩位代理均讀取任務起點的同一版本。這套設計參考了[一介資男介紹的專案綁定、討論串隔離與記憶分層](https://www.mxp.tw/13486/)。

執行 `go test ./...`。測試以臨時 Git repo 和模擬編輯器驗證兩種交棒順序、版本傳遞、累積差異、主工作目錄隔離與重複派工。
