<x-filament-panels::page>
    <x-filament::section heading="新增永久記憶">
        <form wire:submit="add" style="display:grid;gap:1rem">
            <label>生效範圍
                <x-filament::input.wrapper>
                    <x-filament::input.select wire:model.live="scope">
                        @foreach($Scopes as $key => $name)
                            <option value="{{ $key }}">{{ $name }}</option>
                        @endforeach
                    </x-filament::input.select>
                </x-filament::input.wrapper>
            </label>
            @if(str_starts_with($scope, 'project/'))
                <label>討論串 ID（留空套用至整個專案）
                    <x-filament::input.wrapper><x-filament::input wire:model="thread" /></x-filament::input.wrapper>
                </label>
            @endif
            <label>內容
                <x-filament::input.wrapper>
                    <x-filament::input wire:model="body" maxlength="300" placeholder="例如，介面文案一律使用繁體中文" />
                </x-filament::input.wrapper>
            </label>
            <div><x-filament::button type="submit">新增記憶</x-filament::button></div>
        </form>
        @foreach($errors->all() as $message) <p role="alert">{{ $message }}</p> @endforeach
    </x-filament::section>
    <x-filament::section heading="記憶清單">
        <x-slot name="afterHeader">
            <x-filament::button color="gray" wire:click="$toggle('history')">{{ $history ? '查看生效中' : '查看已移除' }}</x-filament::button>
        </x-slot>
        @forelse(collect($Entries)->where('Deleted', $history) as $row)
            @php([$base, $id] = array_pad(explode('/thread/', $row['Scope'], 2), 2, null))
            <div wire:key="memory-{{ $row['ID'] }}" style="display:flex;align-items:center;gap:1rem;padding:1rem 0;border-bottom:1px solid #8883">
                <div style="flex:1;overflow-wrap:anywhere">
                    <small>#{{ $row['ID'] }} · {{ $Scopes[$base] ?? '已解除綁定' }} {{ $id }}</small>
                    <p>{{ $row['Body'] }}</p>
                </div>
                @if(isset($Scopes[$base]))
                    <x-filament::button color="gray" wire:click="change({{ $row['ID'] }}, @js($row['Scope']))">{{ $history ? '還原' : '移除' }}</x-filament::button>
                @endif
            </div>
        @empty
            <p>此清單目前沒有記憶。</p>
        @endforelse
    </x-filament::section>
</x-filament-panels::page>
