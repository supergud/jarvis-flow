<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Notifications\Notification;
use Filament\Pages\Page;
use Livewire\Attributes\Locked;

class AccessCenter extends Page
{
    protected static ?string $title = 'AI 與網站授權管理中心';
    protected static ?string $slug = 'access-center';
    protected static ?int $navigationSort = 4;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-key';
    protected string $view = 'filament.access-center';

    public const AI = [
        'JARVIS_COPY_KEY' => 'OpenAI · 網站文案',
        'CODEX_API_KEY' => 'OpenAI · Codex CLI',
        'ANTHROPIC_API_KEY' => 'Anthropic · Claude Code',
    ];

    #[Locked] public array $controls = [];
    #[Locked] public array $guilds = [];
    #[Locked] public string $selected = 'JARVIS_COPY_KEY';
    #[Locked] public int $generation = 0;
    public string $mode = 'off';
    public string $model = '';
    public string $username = '';
    public int $budget = 0;
    public int $cost = 0;
    public int $runs = 0;
    public array $roles = [];
    public bool $planner = true;
    public bool $urlWrites = false;

    public static function canAccess(): bool
    {
        return auth()->user()?->is_admin === true;
    }

    public function mount(): void
    {
        $this->reload();
    }

    public function probe(): void
    {
        abort_unless(static::canAccess() && isset(self::AI[$this->selected]), 403);
        $this->resetValidation();
        app(Jarvis::class)->call('control-probe', ['Control'=>['Name'=>$this->selected]]);
        Notification::make()->success()->title('已儲存的金鑰可查詢模型，未測試生成或餘額')->send();
    }

    public function reload(): void
    {
        abort_unless(static::canAccess(), 403);
        $this->applyResponse(app(Jarvis::class)->call('control-list'));
    }

    private function applyResponse(array $response): void
    {
        $this->controls = $response['Controls'];
        $this->guilds = $response['Directory']['Guilds'] ?? [];
        $this->choose(isset($this->controls[$this->selected]) ? $this->selected : 'JARVIS_COPY_KEY');
    }

    public function choose(string $name): void
    {
        abort_unless(isset($this->controls[$name]), 404);
        $this->selected = $name;
        $p = $this->controls[$name]['Policy'];
        $this->mode = $p['Mode'];
        $this->budget = $p['Limit'];
        $this->cost = $p['Cost'];
        $this->runs = $p['Runs'];
        $this->model = $p['Model'];
        $this->roles = $p['Roles'] ?? [];
        $this->planner = ! $p['DisablePlanner'];
        $this->urlWrites = $p['URLWrites'];
        $this->username = '';
        $this->generation++;
        $this->resetValidation();
    }

    public function save(#[\SensitiveParameter] string $secret = '', bool $remove = false): void
    {
        abort_unless(static::canAccess(), 403);
        $ai = isset(self::AI[$this->selected]);
        $this->validate([
            'mode' => $ai ? 'required|in:on,off' : 'required|in:off,read,write',
            'budget' => 'required|integer|min:0|max:100000000',
            'cost' => 'required|integer|min:0|max:100000000',
            'runs' => 'required|integer|min:0|max:1000000',
            'model' => 'nullable|string|max:96',
            'roles' => 'array|max:100',
            'roles.*' => 'string|distinct|regex:/^[0-9]{15,22}$/',
        ]);
        $current = $this->controls[$this->selected];
        $lock = fopen(config('jarvis.socket') ? storage_path('framework/bridge.lock') : config('jarvis.config').'.lock', 'c');
        try {
            abort_unless($lock && flock($lock, LOCK_EX), 503);
            $result = app(Jarvis::class)->call('control-save', ['Control' => [
                'Name' => $this->selected,
                'Revision' => $current['Revision'],
                'Secret' => trim($secret),
                'Username' => trim($this->username),
                'Remove' => $remove,
                'Policy' => [
                    'Mode' => $remove ? 'off' : $this->mode,
                    'Roles' => array_values($this->roles),
                    'DisablePlanner' => ! $this->planner,
                    'URLWrites' => $this->urlWrites,
                    'Binding' => $current['Policy']['Binding'],
                    'Limit' => $this->budget, 'Cost' => $this->cost,
                    'Runs' => $this->runs, 'Model' => trim($this->model),
                ],
            ]]);
        } finally {
            if ($lock) {
                fclose($lock);
            }
        }
        $this->applyResponse($result);
        Notification::make()->success()->title('設定已更新，下次操作生效')->send();
    }
}
