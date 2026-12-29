<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Pages\Page;

class Overview extends Page
{
    protected static ?string $title = '工作區總覽';
    protected static ?int $navigationSort = 1;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-squares-2x2';
    protected string $view = 'filament.overview';

    public static function getRoutePath(\Filament\Panel $panel): string
    {
        return '/';
    }

    protected function getViewData(): array
    {
        return app(Jarvis::class)->call('events');
    }
}
