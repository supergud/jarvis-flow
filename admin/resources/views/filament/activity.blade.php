<x-filament-panels::page>
    <x-filament::section heading="最近 150 筆操作（UTC）">
        @include('filament.events', ['rows' => $Events ?? []])
    </x-filament::section>
</x-filament-panels::page>
