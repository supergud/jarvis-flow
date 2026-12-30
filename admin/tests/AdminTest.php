<?php

namespace Tests;

use App\Filament\Pages\Memory;
use App\Filament\Pages\Projects;
use App\Models\User;
use App\Services\Jarvis;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Foundation\Testing\TestCase;
use Illuminate\Support\Facades\File;
use Illuminate\Validation\ValidationException;
use Livewire\Livewire;

class AdminTest extends TestCase
{
    use RefreshDatabase;

    private string $dir;
    private array $settings;

    protected function setUp(): void
    {
        parent::setUp();
        $this->withoutExceptionHandling();
        $this->dir = sys_get_temp_dir().'/jarvis-'.bin2hex(random_bytes(8));
        $repo = $this->dir.'/repo';
        File::ensureDirectoryExists($repo.'/.git');
        $this->settings = [
            'State' => $this->dir.'/state', 'Roots' => [$repo], 'Owner' => '123456789123456789',
            'Projects' => [[
                'Name' => 'website', 'Repo' => $repo, 'Guild' => '111111111111111111',
                'Channel' => '222222222222222222', 'AgentImage' => 'jarvis:local',
                'TestImage' => 'node:22', 'Test' => ['node', '--test'],
                'Roles' => [['ID' => '333333333333333333', 'Write' => ['src/**']]],
            ]],
        ];
        config(['jarvis.config' => $this->dir.'/config.json']);
        File::put(config('jarvis.config'), json_encode($this->settings));
    }

    protected function tearDown(): void
    {
        File::deleteDirectory($this->dir);
        parent::tearDown();
    }

    private function login(bool $admin = true): void
    {
        $user = new User();
        $user->forceFill(['email' => 'owner@example.org', 'name' => 'Owner',
            'password' => bin2hex(random_bytes(12)), 'is_admin' => $admin])->save();
        $this->actingAs($user);
    }

    public function test_access(): void
    {
        $this->withExceptionHandling();
        $this->get('/admin/login')->assertOk();
        $this->get('/admin')->assertRedirect('/admin/login');
        $this->login(false);
        $this->get('/admin')->assertForbidden();
    }

    public function test_operator_creation(): void
    {
        $this->artisan('jarvis:admin', ['email' => 'first@example.org'])
            ->expectsQuestion('管理員密碼（至少 12 個字元）', bin2hex(random_bytes(16)))
            ->assertSuccessful();
        $this->assertTrue(User::firstOrFail()->is_admin);
    }

    public function test_legacy_conversion(): void
    {
        $this->login();
        $project = $this->settings['Projects'][0];
        $file = config('jarvis.config');
        $legacy = json_encode([
            'State' => $this->settings['State'], 'Repo' => $project['Repo'],
            'Guild' => $project['Guild'], 'Channel' => $project['Channel'],
            'Role' => $project['Roles'][0]['ID'], 'Test' => ['php', 'artisan', 'test'],
        ]);
        File::put($file, $legacy);
        $jarvis = app(Jarvis::class);
        $before = $jarvis->call('config');
        $this->assertTrue($before['Legacy']);
        $jarvis->saveProjects([$project], $before['Version'], $this->settings['Owner']);
        $this->assertSame($legacy, File::get($file.'.legacy-'.$before['Version']));
        $this->assertFalse($jarvis->call('config')['Legacy']);
    }

    public function test_pages_and_config(): void
    {
        $this->login();
        foreach (['', '/projects', '/memory', '/activity'] as $page) {
            $this->get('/admin'.$page)->assertOk();
        }
        $jarvis = app(Jarvis::class);
        $before = $jarvis->call('config');
        $form = Livewire::test(Projects::class);
        $key = array_key_first($form->get('data.Projects'));
        $form->set("data.Projects.$key.Name", 'changed')->call('save')->assertHasNoErrors();
        $this->assertSame('changed', $jarvis->call('config')['Projects'][0]['Name']);
        $this->expectException(ValidationException::class);
        $jarvis->saveProjects($before['Projects'], $before['Version'], $before['Owner']);
    }

    public function test_protected_root(): void
    {
        $this->login();
        $jarvis = app(Jarvis::class);
        $cfg = $jarvis->call('config');
        $cfg['Projects'][0]['Repo'] = $this->dir;
        try {
            $jarvis->saveProjects($cfg['Projects'], $cfg['Version'], $cfg['Owner']);
            $this->fail('outside root');
        } catch (ValidationException) {
            $this->assertSame($cfg['Version'], $jarvis->call('config')['Version']);
        }
    }

    public function test_discord_selects_reset_dependent_ids_and_save_string_ids(): void
    {
        $this->login();
        $jarvis = app(Jarvis::class);
        $state = $jarvis->call('config')['State'];
        $directory = [
            'Updated' => now()->toIso8601String(),
            'Guilds' => [
                '111111111111111111' => ['Name' => 'First workspace',
                    'Channels' => ['222222222222222222' => 'first-room'],
                    'Roles' => ['333333333333333333' => 'First team']],
                '444444444444444444' => ['Name' => 'Second workspace',
                    'Channels' => ['555555555555555555' => 'second-room'],
                    'Roles' => ['666666666666666666' => 'Second team']],
            ],
        ];
        $form = Livewire::test(Projects::class);
        File::put($state.'/discord-directory.json', json_encode($directory));
        $form->call('refreshDirectory')->assertSee('First workspace')->assertSee('First team');
        $key = array_key_first($form->get('data.Projects'));
        $path = "data.Projects.$key";
        $role = array_key_first($form->get("$path.Roles"));
        $form->set("$path.Guild", '444444444444444444')
            ->assertSet("$path.Channel", null)
            ->assertSet("$path.Roles.$role.ID", null)
            ->assertSet("$path.Roles.$role.Write", ['src/**'])
            ->assertSee('second-room')->assertSee('Second team')
            ->set("$path.Channel", '555555555555555555')
            ->set("$path.Roles.$role.ID", '666666666666666666')
            ->call('save')->assertHasNoErrors();
        $project = $jarvis->call('config')['Projects'][0];
        $this->assertSame('444444444444444444', $project['Guild']);
        $this->assertSame('555555555555555555', $project['Channel']);
        $this->assertSame('666666666666666666', $project['Roles'][0]['ID']);
        Livewire::test(Projects::class)->assertSee('Second team');
    }

    public function test_memory_and_audit(): void
    {
        $this->login();
        $jarvis = app(Jarvis::class);
        $scope = array_key_last($jarvis->call('config')['Scopes']);
        Livewire::test(Memory::class)->set('scope', $scope)->set('body', '測試記憶內容 413')
            ->call('add')->assertSee('測試記憶內容 413')->call('change', 1, $scope)
            ->assertDontSee('測試記憶內容 413')->set('history', true)->call('change', 1, $scope);
        $this->assertFalse($jarvis->call('memories')['Entries'][0]['Deleted']);
        $this->assertSame(['restore', 'remove', 'add'], array_column($jarvis->call('events')['Events'], 'Action'));
    }
}
