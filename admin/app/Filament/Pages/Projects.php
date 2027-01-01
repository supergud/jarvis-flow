<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Actions\Action;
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
    #[Locked]
    public ?array $github = null;

    public array $data = [];

    public function mount(): void
    {
        $settings = app(Jarvis::class)->call('config');
        $this->version = $settings['Version'];
        $this->roots = $settings['Roots'];
        $this->legacy = $settings['Legacy'];
        $this->directory = $settings['Directory'] ?? null;
        $this->github = $settings['GitHub'] ?? null;
        if ($this->legacy) {
            $settings['Projects'][0]['Test'] = [];
            $settings['Projects'][0]['Roles'][0]['Write'] = [];
            $settings['Projects'][0]['Roles'][0]['ManageMemory'] = false;
        }
        $this->form->fill(['Owner' => $settings['Owner'], 'Projects' => $settings['Projects']]);
    }

    public function refreshDirectory(Jarvis $jarvis): void
    {
        $config = $jarvis->call('config');
        $this->directory = $config['Directory'] ?? null;
        $this->github = $config['GitHub'] ?? null;
    }

    private function repositories(?string $current): array
    {
        $names = array_keys($this->github['Repositories'] ?? []);
        natcasesort($names);
        $options = [];
        foreach ($names as $name) {
            $visibility = ($this->github['Repositories'][$name]['Private'] ?? true) ? '私人' : '公開';
            $options[$name] = $name.' · '.$visibility;
        }
        if ($current && ! isset($options[$current])) {
            $options[$current] = '請重新同步 · '.$current;
        }

        return $options;
    }

    private function branches(?string $repo, ?string $current): array
    {
        $branches = $this->github['Repositories'][$repo]['Branches'] ?? [];
        $options = array_combine($branches, $branches);
        if ($current && ! isset($options[$current])) {
            $options[$current] = '請重新同步 · '.$current;
        }

        return $options;
    }

    private function createChannelAction(): Action
    {
        return Action::make('createChannel')->label('建立文字頻道')->icon('heroicon-o-plus')
            ->visible(fn (Get $get) => isset($this->directory['Guilds'][$get('Guild')]))
            ->modalHeading(fn (Get $get) => '建立文字頻道 · '.($this->directory['Guilds'][$get('Guild')]['Name'] ?? ''))
            ->modalDescription('頻道會立即建立，沿用所選分類或伺服器的權限。請先確認哪些人可以查看程式碼附件。')
            ->modalSubmitActionLabel('確認建立頻道')
            ->schema(fn (Get $get) => [
                TextInput::make('name')->label('頻道名稱')->required()->maxLength(80)
                    ->regex('/^[\p{Ll}\p{Lo}\p{N}_-]+$/u')->helperText('使用中文、小寫字母、數字、底線或連字號。'),
                Select::make('parent')->label('Discord 分類')->placeholder('無分類，使用伺服器預設權限')
                    ->options($this->directory['Guilds'][$get('Guild')]['Categories'] ?? [])
                    ->stateCast(new OptionStateCast(shouldCastToInteger: false)),
            ])
            ->action(function (array $data, Get $get, Set $set) {
                $reply = app(Jarvis::class)->call('create-channel', [
                    'Guild' => (string) $get('Guild'),
                    'Name' => $data['name'],
                    'Parent' => (string) ($data['parent'] ?? ''),
                ]);
                $this->directory = $reply['Directory'];
                $set('Channel', $reply['Channel']);
                Notification::make()->success()->title('頻道已建立，請儲存專案綁定')->send();
            });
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
                    Select::make('GitHub')->label('GitHub 儲存庫')->placeholder('使用主機上的 Git 專案')
                        ->options(fn (Get $get) => $this->repositories($get('GitHub')))
                        ->live()->afterStateUpdated(function (Set $set, ?string $state) {
                            $set('Branch', $this->github['Repositories'][$state]['default_branch'] ?? null);
                        }),
                    Select::make('Branch')->label('派工起始分支')->required()
                        ->stateCast(new OptionStateCast(shouldCastToInteger: false))
                        ->visible(fn (Get $get) => filled($get('GitHub')))
                        ->options(fn (Get $get) => $this->branches($get('GitHub'), $get('Branch'))),
                    TextInput::make('Repo')->label('主機 Git 絕對路徑')->required()
                        ->visible(fn (Get $get) => blank($get('GitHub'))),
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
                            ->suffixAction($this->createChannelAction())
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
