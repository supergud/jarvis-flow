<x-filament-panels::page>
    <x-filament::section>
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
