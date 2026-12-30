<?php

namespace App\Filament\Pages;

use App\Services\IsolationCheck;
use App\Services\Jarvis;
use Filament\Pages\Page;
use Livewire\Attributes\Locked;

class Isolation extends Page
{
    protected static ?string $title = '專案隔離檢測中心';
    protected static ?int $navigationSort = 3;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-shield-check';
    protected string $view = 'filament.isolation';

    public string $left = '';
    public string $right = '';

    #[Locked]
    public array $options = [];
    #[Locked]
    public array $report = [];
    #[Locked]
    public string $version;

    public function mount(Jarvis $jarvis): void
    {
        $config = $jarvis->call('config');
        $this->version = $config['Version'];
        foreach ($config['Projects'] as $project) {
            $this->options[$project['Channel']] = $project['Name'].' · '.$project['Channel'];
        }
    }

    public function updated(string $field): void
    {
        $this->report = [];
        $this->resetValidation();
    }

    public function inspect(Jarvis $jarvis, IsolationCheck $check): void
    {
        $this->report = [];
        $config = $jarvis->call('config');
        if ($config['Version'] !== $this->version) {
            $this->addError('pair', '專案設定已變更，請重新整理頁面。');
            return;
        }
        $projects = array_column($config['Projects'], null, 'Channel');
        if ($this->left === $this->right || ! isset($projects[$this->left], $projects[$this->right])) {
            $this->addError('pair', '請選擇兩個不同的已綁定專案。');
            return;
        }
        $this->report = $check->compare($projects[$this->left], $projects[$this->right], $config['Legacy']);
    }
}
