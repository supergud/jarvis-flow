<x-filament-panels::page>
    <x-filament::section heading="網站與 Discord 頻道">
        <x-slot name="afterHeader">
            <x-filament::button color="gray" wire:click="refreshSites">重新讀取清單</x-filament::button>
        </x-slot>
        <p>/task 自動開串，查詢與商品短描述預覽對頻道成員可見。寫入與還原須在 AI 與網站授權管理中心另行開啟。/site 僅自己可見。限指定身分組與已設定的擁有者。</p>
        @if(!$sites)
            <p>尚未核准網站，請在主機的 sites.json 加入網站網域及名稱。</p>
        @else
            @php
                $server = $guilds[$guild] ?? [];
                $fields = [
                    'host' => ['核准網站', $sites],
                    'guild' => ['Discord 伺服器', collect($guilds)->map(fn ($g) => $g['Name'])],
                    'channel' => ['主頻道', $server['Channels'] ?? []],
                    'role' => ['可查詢身分組', $server['Roles'] ?? []],
                ];
            @endphp
            <form wire:submit="save">
                <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,15rem),1fr));gap:1rem;margin:1rem 0">
                    @foreach($fields as $field => [$label, $options])
                        <label wire:key="mcp-{{ $host }}-{{ $guild }}-{{ $field }}">{{ $label }}
                            <x-filament::input.wrapper>
                                <x-filament::input.select wire:model.live="{{ $field }}" required>
                                    <option value="">請選擇</option>
                                    @foreach($options as $id => $name)
                                        <option value="{{ $id }}">{{ $name }} · {{ $id }}</option>
                                    @endforeach
                                </x-filament::input.select>
                            </x-filament::input.wrapper>
                        </label>
                    @endforeach
                </div>
                <div style="display:flex;gap:.75rem;flex-wrap:wrap">
                    <x-filament::button type="submit">儲存綁定</x-filament::button>
                    @if(isset($bindings[$host]))
                        <x-filament::button type="button" color="gray" wire:click="inspect" wire:loading.attr="disabled">測試唯讀連線</x-filament::button>
                        <x-filament::button type="button" color="danger" wire:click="unbind" wire:confirm="解除這個網站的頻道綁定？網站和頻道都會保留。">解除綁定</x-filament::button>
                    @endif
                </div>
            </form>
            <div style="margin-top:1rem">
                @foreach($bindings as $row)
                    @php($saved = $guilds[$row['Guild']] ?? [])
                    <p>{{ $row['Host'] }} · {{ $saved['Name'] ?? $row['Guild'] }} / #{{ $saved['Channels'][$row['Channel']] ?? $row['Channel'] }} · {{ $saved['Roles'][$row['Role']] ?? $row['Role'] }}</p>
                @endforeach
                @error('bridge') <p role="alert">{{ $message }}</p> @enderror
            </div>
        @endif
    </x-filament::section>
    @if($report)
        <x-filament::section heading="公開資料 · JARVIS 唯讀 MCP 轉接器">
            <p>{{ $host }} · {{ $report['Updated'] }} · 每類最多顯示五筆</p>
            <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,14rem),1fr));gap:1rem;margin-top:1rem">
                @foreach($report['Lists'] as $list)
                    <div><strong>{{ $list['Label'] }} · {{ $list['Total'] }}</strong>
                        @foreach($list['Names'] as $name)<p>{{ $name }}</p>@endforeach
                    </div>
                @endforeach
            </div>
        </x-filament::section>
        <x-filament::section heading="WordPress 原生 MCP">
            <p>{{ $report['Native'] }}</p>
            @foreach($report['Tools'] ?? [] as $tool)<code>{{ $tool }}</code> @endforeach
        </x-filament::section>
    @endif
</x-filament-panels::page>
