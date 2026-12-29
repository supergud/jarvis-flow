<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Pages\Page;

class Memory extends Page
{
    protected static ?string $title = '記憶管理';
    protected static ?int $navigationSort = 3;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-book-open';
    protected string $view = 'filament.memory';

    public string $scope = 'global';
    public string $body = '';
    public string $thread = '';
    public bool $history = false;

    public function add(Jarvis $jarvis): void
    {
        $this->validate(['body' => 'required|string|max:300', 'thread' => 'nullable|regex:/^[0-9]{17,20}$/']);
        $scope = $this->scope;
        if (str_starts_with($scope, 'project/') && $this->thread !== '') {
            $scope .= '/thread/'.$this->thread;
        }
        $jarvis->call('add', ['Scope' => $scope, 'Body' => $this->body]);
        $this->reset('body', 'history');
    }

    public function change(int $id, string $scope): void
    {
        app(Jarvis::class)->call($this->history ? 'restore' : 'remove', ['ID' => $id, 'Scope' => $scope]);
    }

    protected function getViewData(): array
    {
        return app(Jarvis::class)->call('memories');
    }
}
