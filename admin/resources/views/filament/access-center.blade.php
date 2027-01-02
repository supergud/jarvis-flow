<x-filament-panels::page>
    @php
        $providers = $this::AI;
        $ai = isset($providers[$selected]);
        $row = $controls[$selected];
        $binding = $row['Policy']['Binding'];
        $guild = $guilds[$binding['Guild']] ?? [];
        $grid = 'display:grid;gap:1rem;grid-template-columns:repeat(auto-fit,minmax(min(100%,14rem),1fr))';
    @endphp
    <x-filament::section heading="服務與網站">
        <x-slot name="afterHeader">
            <x-filament::button color="gray" wire:click="reload">重新整理</x-filament::button>
        </x-slot>
        <div style="{{ $grid }}">
            @foreach($controls as $id => $entry)
                <x-filament::button :color="$selected === $id ? 'primary' : 'gray'" wire:click="choose('{{ $id }}')">
                    {{ $providers[$id] ?? $id }} · {{ ['off'=>'停用','on'=>'啟用','read'=>'唯讀','write'=>'可寫'][$entry['Policy']['Mode']] }}
                </x-filament::button>
            @endforeach
        </div>
        @if(count($controls) === 3)
            <p>請先在 MCP 專案管理中心綁定網站與 Discord 頻道。</p>
        @endif
    </x-filament::section>
    <x-filament::section :heading="$providers[$selected] ?? $selected">
        <form wire:key="control-{{ $generation }}" x-data="{ busy: false }"
            x-on:submit.prevent="if (!busy) { busy = true; const value = $refs.key.value; $refs.key.value = ''; $wire.save(value).finally(() => busy = false) }"
            style="display:grid;gap:1.2rem">
            @if($errors->any())
                <div role="alert" style="color:#dc2626">{{ $errors->first() }}</div>
            @endif
            @if($ai)
                <div style="{{ $grid }}">
                    <div>本月預留（UTC）<h3 style="font-size:1.35rem;font-weight:600">US$ {{ number_format($row['Spent']/100,2) }} / {{ number_format($row['Policy']['Limit']/100,2) }}</h3></div>
                    <div>本月執行次數<h3 style="font-size:1.35rem;font-weight:600">{{ $row['Used'] }} / {{ $row['Policy']['Runs'] }}</h3></div>
                </div>
            @else
                <p>{{ $guild['Name'] ?? '未同步' }} · #{{ $guild['Channels'][$binding['Channel']] ?? $binding['Channel'] }} · 查詢身分組 {{ $guild['Roles'][$binding['Role']] ?? $binding['Role'] }}</p>
            @endif
            <div style="{{ $grid }}">
                <label>{{ $ai ? '服務狀態' : '網站模式' }}
                    <x-filament::input.wrapper>
                        <x-filament::input.select wire:model="mode">
                            <option value="off">停用</option>
                            @if($ai)
                                <option value="on">啟用</option>
                            @else
                                <option value="read">唯讀與草稿預覽</option>
                                <option value="write">核准後寫入 WooCommerce</option>
                            @endif
                        </x-filament::input.select>
                    </x-filament::input.wrapper>
                </label>
                @if($selected === 'JARVIS_COPY_KEY')
                    <label>OpenAI 模型 ID
                        <x-filament::input.wrapper><x-filament::input wire:model="model" maxlength="96" /></x-filament::input.wrapper>
                    </label>
                @elseif(!$ai)
                    <label>WordPress 使用者名稱（更換憑證時填寫）
                        <x-filament::input.wrapper><x-filament::input wire:model="username" autocomplete="off" /></x-filament::input.wrapper>
                    </label>
                @endif
                <label>{{ $ai ? 'API 金鑰' : '專用應用程式密碼' }} · {{ $row['Stored'] ? '已加密保存' : '尚未設定' }}
                    <x-filament::input.wrapper><x-filament::input x-ref="key" type="password" autocomplete="new-password" placeholder="留空保留現有憑證" maxlength="1024" /></x-filament::input.wrapper>
                </label>
            </div>
            @if($ai)
                <div style="{{ $grid }}">
                    @foreach(['budget'=>'每月預算（美分）','cost'=>'每次預留（美分）','runs'=>'每月次數上限'] as $field=>$label)
                        <label>{{ $label }}
                            <x-filament::input.wrapper><x-filament::input wire:model="{{ $field }}" type="number" min="0" step="1" required /></x-filament::input.wrapper>
                        </label>
                    @endforeach
                </div>
                @if($selected === 'JARVIS_COPY_KEY')
                    <p>本月文案用量（自 v0.11 起） · 輸入 {{ $row['InputTokens'] }} / 輸出 {{ $row['OutputTokens'] }} tokens · 標準估算 US$ {{ number_format($row['NanoUSD']/1000000000, 6) }} · 未計價 {{ $row['Unpriced'] }} 筆</p>
                    <p>只估算 GPT-4.1 mini 一般費率，未扣抵贈額。明確拒絕的文案請求退回預扣，逾時保留。</p>
                @endif
                <p>例如每月 1000 美分、每次預留 25 美分，最多 40 次。啟用時三項均須大於零。每次啟動前扣額，CLI 啟動後失敗不退。額度跨專案共用，非供應商帳單或實際費用上限。</p>
            @else
                <fieldset style="display:grid;gap:.75rem">
                    <legend>頻道 MCP 工具權限</legend>
                    <label><input type="checkbox" wire:model="planner" /> AI 任務規劃、商品網址清單、頁面檢查及轉址預覽</label>
                    <label><input type="checkbox" wire:model="urlWrites" /> 允許核准後套用及還原網址（限可寫模式，需專用外掛及權限）</label>
                    <p>規劃使用網站文案 AI 額度。只有新建立的可寫提案才能執行。切回唯讀會關閉網址寫入。</p>
                </fieldset>
                <fieldset>
                    <legend style="font-weight:600;margin-bottom:0.5rem">可核准發布及還原的 Discord 身分組</legend>
                    <div style="{{ $grid }}">
                        @foreach($guild['Roles'] ?? [] as $roleId=>$label)
                            <label><input type="checkbox" wire:model="roles" value="{{ $roleId }}" /> {{ $label }}</label>
                        @endforeach
                    </div>
                </fieldset>
                <p>唯讀時任何人都不能發布。可寫時擁有者及勾選的身分組可核准或還原同頻道提案，須能查看討論串。原生 MCP 唯讀帳號不變。</p>
            @endif
            <div style="display:flex;gap:1rem;flex-wrap:wrap">
                <x-filament::button type="submit" x-bind:disabled="busy">儲存設定</x-filament::button>
                @if($ai && $row['Stored'])
                    <x-filament::button color="gray" type="button" wire:click="probe">測試已儲存的 API 連線</x-filament::button>
                @endif
                @if($row['Stored'])
                    <x-filament::button color="danger" type="button" wire:click="save('', true)" wire:confirm="確定移除已儲存的憑證並停用？供應商端仍須另行撤銷。">移除憑證並停用</x-filament::button>
                @endif
            </div>
        </form>
    </x-filament::section>
</x-filament-panels::page>
