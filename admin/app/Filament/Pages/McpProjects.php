<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Notifications\Notification;
use Filament\Pages\Page;
use Illuminate\Validation\ValidationException;
use Livewire\Attributes\Locked;

class McpProjects extends Page
{
    protected static ?string $title = 'MCP 專案管理中心';
    protected static ?string $slug = 'mcp-projects';
    protected static ?int $navigationSort = 3;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-globe-alt';
    protected string $view = 'filament.mcp-projects';

    #[Locked] public array $sites = [];
    #[Locked] public array $bindings = [];
    #[Locked] public array $guilds = [];
    #[Locked] public array $report = [];
    #[Locked] public string $version;
    public string $host = '';
    public string $guild = '';
    public string $channel = '';
    public string $role = '';

    public function mount(): void
    {
        $this->refreshSites();
    }

    public function refreshSites(): void
    {
        $data = app(Jarvis::class)->call('mcp-list');
        $this->sites = $data['MCP']['Sites'];
        $this->bindings = $data['MCP']['Projects'];
        $this->guilds = $data['Directory']['Guilds'] ?? [];
        $this->version = $data['Version'];
        if (! isset($this->sites[$this->host])) {
            $this->host = array_key_first($this->sites) ?? '';
        }
        $this->updatedHost();
    }

    public function updatedHost(): void
    {
        $binding = $this->bindings[$this->host] ?? [];
        $this->guild = $binding['Guild'] ?? '';
        $this->channel = $binding['Channel'] ?? '';
        $this->role = $binding['Role'] ?? '';
        $this->report = [];
        $this->resetValidation();
    }

    public function updatedGuild(): void
    {
        $this->channel = $this->role = '';
        $this->report = [];
    }

    private function change(string $command): void
    {
        $lock = fopen(config('jarvis.socket') ? storage_path('framework/bridge.lock') : config('jarvis.config').'.lock', 'c');
        try {
            if (! flock($lock, LOCK_EX)) {
                throw ValidationException::withMessages(['bridge' => '設定檔鎖定失敗']);
            }
            app(Jarvis::class)->call($command, ['Version' => $this->version, 'Site' => [
                'Host' => $this->host, 'Guild' => $this->guild,
                'Channel' => $this->channel, 'Role' => $this->role,
            ]]);
            logger()->notice($command, ['host' => $this->host, 'actor' => auth()->id()]);
        } finally {
            fclose($lock);
        }
        $this->refreshSites();
        Notification::make()->success()->title('網站綁定已更新')->send();
    }

    public function save(): void
    {
        $this->change('mcp-bind');
    }

    public function unbind(): void
    {
        $this->change('mcp-remove');
    }

    public function inspect(): void
    {
        $this->resetValidation();
        $this->report = [];
        $data = app(Jarvis::class)->call('mcp-check', [
            'Version' => $this->version, 'Site' => ['Host' => $this->host],
        ]);
        $this->report = $data['MCP']['Report'];
    }
}
