<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Forms\Components\Repeater;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\TagsInput;
use Filament\Forms\Components\TextInput;
use Filament\Forms\Components\Toggle;
use Filament\Notifications\Notification;
use Filament\Pages\Page;
use Filament\Schemas\Schema;
use Filament\Schemas\Components\Utilities\Get;
use Filament\Schemas\Components\Utilities\Set;
use Filament\Schemas\Components\StateCasts\OptionStateCast;
use Livewire\Attributes\Locked;

class Projects extends Page
{
    protected static ?string $title = '專案與權限';
    protected static ?int $navigationSort = 2;
    protected static string|\BackedEnum|null $navigationIcon = 'heroicon-o-folder-open';
    protected string $view = 'filament.projects';

    #[Locked]
    public string $version;
    #[Locked]
    public array $roots;
    #[Locked]
    public bool $legacy;
    #[Locked]
    public ?array $directory = null;

    public array $data = [];

    public function mount(): void
    {
        $settings = app(Jarvis::class)->call('config');
        $this->version = $settings['Version'];
        $this->roots = $settings['Roots'];
        $this->legacy = $settings['Legacy'];
        $this->directory = $settings['Directory'] ?? null;
        if ($this->legacy) {
            $settings['Projects'][0]['Test'] = [];
            $settings['Projects'][0]['Roles'][0]['Write'] = [];
            $settings['Projects'][0]['Roles'][0]['ManageMemory'] = false;
        }
        $this->form->fill(['Owner' => $settings['Owner'], 'Projects' => $settings['Projects']]);
    }

    public function refreshDirectory(Jarvis $jarvis): void
    {
        $this->directory = $jarvis->call('config')['Directory'] ?? null;
    }

    private function discordSelect(string $field, string $label): Select
    {
        return Select::make($field)->label($label)->native()->required()
            ->stateCast(new OptionStateCast(shouldCastToInteger: false));
    }

    private function choices(string $type, ?string $guild, ?string $selected): array
    {
        $guilds = $this->directory['Guilds'] ?? [];
        $items = $type === 'Guilds' ? $guilds : ($guilds[$guild][$type] ?? []);
        $options = [];
        foreach ($items as $id => $item) {
            $name = $type === 'Guilds' ? $item['Name'] : $item;
            $options[$id] = ($type === 'Channels' ? '#' : '').$name.' · '.$id;
        }
        natcasesort($options);
        if ($selected && ! isset($options[$selected])) {
            $options[$selected] = '已失效，請重新選擇 · '.$selected;
        }

        return $options;
    }

    public function form(Schema $schema): Schema
    {
        return $schema->statePath('data')->components([
            TextInput::make('Owner')->label('Discord 擁有者 ID')->required()
                ->readOnly(fn () => ! $this->legacy),
            Repeater::make('Projects')->label('頻道綁定')->addActionLabel('新增專案')
                ->collapsible()->minItems(1)->required()->columns(2)
                ->itemLabel(fn (array $state) => $state['Name'] ?? '新增專案')
                ->schema([
                    TextInput::make('Name')->label('專案代號')->required()->regex('/^[a-zA-Z0-9_-]+$/')->maxLength(64),
                    TextInput::make('Repo')->label('主機 Git 絕對路徑')->required(),
                    $this->directory === null
                        ? TextInput::make('Guild')->label('Discord 伺服器 ID')->required()
                        : $this->discordSelect('Guild', 'Discord 伺服器')->live()
                            ->options(fn (Get $get) => $this->choices('Guilds', null, $get('Guild')))
                            ->afterStateUpdated(function (Set $set, Get $get) {
                                $set('Channel', null);
                                foreach (array_keys($get('Roles') ?? []) as $key) {
                                    $set("Roles.$key.ID", null);
                                }
                            }),
                    $this->directory === null
                        ? TextInput::make('Channel')->label('父頻道 ID')->required()
                        : $this->discordSelect('Channel', '父頻道')
                            ->options(fn (Get $get) => $this->choices('Channels', $get('Guild'), $get('Channel')))
                            ->placeholder('請先選擇伺服器，再選擇頻道'),
                    TextInput::make('AgentImage')->label('AI 容器映像')->default('jarvis-agents:local')->required(),
                    TextInput::make('TestImage')->label('測試容器映像')->required(),
                    TagsInput::make('Test')->label('測試程式與參數')->helperText('程式與每個參數各按一次 Enter，例如 node、--test。')->required()->columnSpanFull(),
                    TagsInput::make('Protected')->label('禁止 AI 存取的路徑')->placeholder('deploy/**')->columnSpanFull(),
                    Repeater::make('Roles')->label('身分組，從上到下取第一個符合者')
                        ->addActionLabel('新增身分組')->minItems(1)->required()->columnSpanFull()->columns(2)
                        ->schema([
                            $this->directory === null
                                ? TextInput::make('ID')->label('Discord 身分組 ID')->required()
                                : $this->discordSelect('ID', 'Discord 身分組')
                                    ->options(fn (Get $get) => $this->choices('Roles', $get('../../Guild'), $get('ID')))
                                    ->placeholder('請選擇身分組'),
                            Toggle::make('ManageMemory')->label('允許管理專案與討論串記憶')->inline(false),
                            TagsInput::make('Read')->label('唯讀路徑')->placeholder('routes/**'),
                            TagsInput::make('Write')->label('可讀寫路徑')->placeholder('resources/js/**')
                                ->helperText('留空即無派工權限。** 代表所有未受保護的檔案。'),
                        ]),
                ]),
        ]);
    }

    public function save(Jarvis $jarvis): void
    {
        $state = $this->form->getState();
        $jarvis->saveProjects($state['Projects'], $this->version, $state['Owner']);
        $this->mount();
        Notification::make()->success()->title('已儲存，請重啟 Go Bot 套用設定')->send();
    }
}
