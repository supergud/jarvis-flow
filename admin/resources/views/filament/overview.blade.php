<x-filament-panels::page>
    <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:1rem">
        @foreach(['已綁定伺服器' => count(array_unique(array_column($Projects, 'Guild'))), '專案頻道' => count($Projects), '身分組規則' => array_sum(array_map(fn ($p) => count($p['Roles']), $Projects))] as $label => $value)
            <x-filament::section>
                <p>{{ $label }}</p>
                <strong style="font-size:2rem">{{ $value }}</strong>
            </x-filament::section>
        @endforeach
    </div>
    <x-filament::section>
        <x-slot name="heading">{{ $Legacy ? '本機信任模式' : 'Docker 團隊模式' }}</x-slot>
        <x-slot name="afterHeader">
            <x-filament::button tag="a" :href="App\Filament\Pages\Projects::getUrl()">管理綁定</x-filament::button>
        </x-slot>
        @foreach($Projects as $project)
            <div style="padding:.8rem 0;overflow-wrap:anywhere">
                <strong>{{ $project['Name'] }}</strong>
                <p>{{ !empty($project['GitHub']) ? $project['GitHub'].' · '.$project['Branch'] : $project['Repo'] }}</p>
                <small>伺服器 {{ $project['Guild'] }} · 頻道 {{ $project['Channel'] }}</small>
            </div>
        @endforeach
    </x-filament::section>
    <x-filament::section heading="近期操作（UTC）">
        @include('filament.events', ['rows' => array_slice($Events ?? [], 0, 6)])
    </x-filament::section>
</x-filament-panels::page>
