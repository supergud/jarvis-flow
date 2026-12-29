<?php

namespace App\Filament\Pages;

use App\Services\Jarvis;
use Filament\Forms\Components\Repeater;
use Filament\Forms\Components\TagsInput;
use Filament\Forms\Components\TextInput;
use Filament\Forms\Components\Toggle;
use Filament\Notifications\Notification;
use Filament\Pages\Page;
use Filament\Schemas\Schema;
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

    public array $data = [];

    public function mount(): void
    {
        $settings = app(Jarvis::class)->call('config');
        $this->version = $settings['Version'];
        $this->roots = $settings['Roots'];
        $this->legacy = $settings['Legacy'];
        if ($this->legacy) {
            $settings['Projects'][0]['Test'] = [];
            $settings['Projects'][0]['Roles'][0]['Write'] = [];
            $settings['Projects'][0]['Roles'][0]['ManageMemory'] = false;
        }
        $this->form->fill($settings);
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
                    TextInput::make('Guild')->label('Discord 伺服器 ID')->required(),
                    TextInput::make('Channel')->label('父頻道 ID')->required(),
                    TextInput::make('AgentImage')->label('AI 容器映像')->default('jarvis-agents:local')->required(),
                    TextInput::make('TestImage')->label('測試容器映像')->required(),
                    TagsInput::make('Test')->label('測試程式與參數')->helperText('程式與每個參數各按一次 Enter，例如 node、--test。')->required()->columnSpanFull(),
                    TagsInput::make('Protected')->label('禁止 AI 存取的路徑')->placeholder('deploy/**')->columnSpanFull(),
                    Repeater::make('Roles')->label('身分組，從上到下取第一個符合者')
                        ->addActionLabel('新增身分組')->minItems(1)->required()->columnSpanFull()->columns(2)
                        ->schema([
                            TextInput::make('ID')->label('Discord 身分組 ID')->required(),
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
