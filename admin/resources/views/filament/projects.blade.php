<x-filament-panels::page>
    <x-filament::section>
        <x-slot name="heading">Discord 與 GitHub 連線</x-slot>
        <x-slot name="afterHeader">
            <x-filament::button color="gray" wire:click="refreshDirectory">重新讀取清單</x-filament::button>
        </x-slot>
        @if($directory === null)
            <p>尚未同步，目前可手動輸入 ID。請啟動 Bot 或在主機執行 discord-sync。</p>
        @else
            <p>{{ count($directory['Guilds']) }} 個伺服器 · 上次同步 {{ $directory['Updated'] }}</p>
            @if(empty($directory['Guilds']))
                <p>請先邀請 Bot 加入伺服器。</p>
            @elseif(now()->subMinutes(10)->gt($directory['Updated']))
                <p>同步已超過 10 分鐘，請檢查 Bot 連線。</p>
            @endif
        @endif
        @if($github)
            <p>GitHub · {{ count($github['Repositories']) }} 個已授權儲存庫 · 上次同步 {{ $github['Updated'] }}</p>
        @else
            <p>GitHub App 尚未同步。請在 Bot 主機執行 github-sync，或選用本機專案。</p>
        @endif
        <strong>主機授權範圍</strong>
        @foreach($roots as $root)
            <p><code>{{ $root }}</code></p>
        @endforeach
        @if($legacy)
            <p>目前使用本機信任模式。儲存會備份舊設定並切換至 Docker 團隊模式，請重新指定 AI 權限與容器測試指令。</p>
        @endif
    </x-filament::section>
    <form wire:submit="save">
        {{ $this->form }}
        <div style="margin-top:1.5rem">
            @error('bridge') <p role="alert">{{ $message }}</p> @enderror
            <x-filament::button type="submit" wire:loading.attr="disabled">
                {{ $legacy ? '備份並轉換為團隊設定' : '儲存專案設定' }}
            </x-filament::button>
        </div>
    </form>
</x-filament-panels::page>
