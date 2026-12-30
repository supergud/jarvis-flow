<x-filament-panels::page>
    <x-filament::section heading="比較兩個專案">
        <p style="margin-bottom:1rem">唯讀檢查主機上的綁定、目錄及 .env。結果反映設定值，無法證明執行中的服務或帳戶已隔離。</p>
        @if(count($options) < 2)
            <p>目前只有一筆綁定。請先加入另一個專案或頻道。</p>
            <x-filament::button tag="a" :href="App\Filament\Pages\Projects::getUrl()">管理專案與權限</x-filament::button>
        @else
            <form wire:submit="inspect">
                <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,16rem),1fr));gap:1rem;margin-bottom:1rem">
                    @foreach(['left' => '專案 A', 'right' => '專案 B'] as $field => $label)
                        <label>{{ $label }}
                            <x-filament::input.wrapper>
                                <x-filament::input.select wire:model.live="{{ $field }}">
                                    <option value="">選擇專案與頻道</option>
                                    @foreach($options as $id => $name)
                                        <option value="{{ $id }}">{{ $name }}</option>
                                    @endforeach
                                </x-filament::input.select>
                            </x-filament::input.wrapper>
                        </label>
                    @endforeach
                </div>
                <x-filament::button type="submit" wire:loading.attr="disabled">執行隔離檢測</x-filament::button>
                @foreach($errors->all() as $message)<p role="alert">{{ $message }}</p>@endforeach
            </form>
        @endif
    </x-filament::section>
    @if($report)
        <x-filament::section heading="檢測結果">
            @php
                $colors = ['有重疊' => 'danger', '需確認' => 'warning', '資料不足' => 'gray', '設定不同' => 'info', '已讀取' => 'success'];
                $rows = collect($report)->sortBy(fn ($row) => array_search($row['status'], array_keys($colors)));
            @endphp
            <div style="display:flex;flex-wrap:wrap;gap:.6rem;margin-bottom:1rem" aria-live="polite">
                @foreach($colors as $status => $color)
                    @if($count = $rows->where('status', $status)->count())
                        <x-filament::badge :color="$color">{{ $status }} · {{ $count }}</x-filament::badge>
                    @endif
                @endforeach
            </div>
            @foreach($rows as $row)
                <div style="display:flex;flex-wrap:wrap;gap:.8rem;align-items:center;border-top:1px solid #8883;padding:1rem 0">
                    <strong style="width:10rem">{{ $row['name'] }}</strong>
                    <x-filament::badge :color="$colors[$row['status']]">{{ $row['status'] }}</x-filament::badge>
                    <span style="flex:1 1 20rem">{{ $row['detail'] }}</span>
                </div>
            @endforeach
        </x-filament::section>
    @endif
</x-filament-panels::page>
