<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Pages\Page;

class Activity extends Page
{
    protected static ?string $title = '操作紀錄';
    protected static ?int $navigationSort = 4;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-clock';
    protected string $view = 'filament.activity';

    protected function getViewData(): array
    {
        return app(Jarvis::class)->call('events');
    }
}
