<?php

namespace Tests;

use App\Filament\Pages\Memory;
use App\Filament\Pages\Isolation;
use App\Services\IsolationCheck;
use App\Filament\Pages\Projects;
use App\Models\User;
use App\Services\Jarvis;
use Filament\Actions\Testing\TestAction;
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

    public function test_enrollment_and_encrypted_totp_storage(): void
    {
        $this->login();
        $this->get('/admin/profile')->assertOk();
        $user = auth()->user();
        $user->saveAppAuthenticationSecret('TESTSECRET');
        $user->saveAppAuthenticationRecoveryCodes(['dummy-recovery-code']);
        $this->assertNotSame('TESTSECRET', $user->getRawOriginal('app_authentication_secret'));
        $this->assertStringNotContainsString('dummy-recovery-code', $user->getRawOriginal('app_authentication_recovery_codes'));
        $this->assertArrayNotHasKey('app_authentication_secret', $user->toArray());
        $this->assertSame('TESTSECRET', $user->fresh()->getAppAuthenticationSecret());
        $this->assertSame(['dummy-recovery-code'], $user->fresh()->getAppAuthenticationRecoveryCodes());
    }

    public function test_mcp_channel_binding(): void
    {
        $this->login();
        $config = app(Jarvis::class)->call('config');
        $git = $config['Projects'][0];
        $site = 'shop.example.org';
        $channel = '555555555555555555';
        $role = $git['Roles'][0]['ID'];
        File::put($this->dir.'/sites.json', json_encode([$site => 'Test Shop']));
        File::put($config['State'].'/discord-directory.json', json_encode(['Guilds' => [
            $git['Guild'] => ['Name' => 'Demo', 'Channels' => [$git['Channel'] => 'git', $channel => 'shop'],
                'Roles' => [$role => 'Editors']],
        ]]));
        $previous = $_ENV['JARVIS_MCP_DIR'] ?? null;
        $_ENV['JARVIS_MCP_DIR'] = $this->dir;
        try {
            $this->get('/admin/mcp-projects')->assertOk()->assertSee('Test Shop');
            $page = Livewire::test(\App\Filament\Pages\McpProjects::class)
                ->set('guild', $git['Guild'])->set('role', $role)
                ->set('channel', $git['Channel'])->call('save')->assertHasErrors(['bridge'])
                ->set('channel', $channel)->call('save')->assertHasNoErrors()
                ->assertSee('#shop')->assertSee('Editors');
            $this->assertSame($site, app(Jarvis::class)->call('mcp-list')['MCP']['Projects'][$site]['Host']);
            File::put($this->dir.'/vault.key', random_bytes(32));
            $this->get('/admin/access-center')->assertOk()->assertSee('shop.example.org');
            $access = Livewire::test(\App\Filament\Pages\AccessCenter::class)
                ->call('choose', $site)->assertSet('mode', 'read')
                ->assertSet('planner', true)->assertSet('urlWrites', false)
                ->set('planner', false)->set('urlWrites', true)->call('save')
                ->assertSet('urlWrites', false)->assertSet('planner', false)
                ->set('planner', true)
                ->set('roles', [$role])->call('save')->assertHasNoErrors()
                ->set('mode', 'write')->call('save')->assertHasErrors(['bridge'])
                ->call('choose', 'JARVIS_COPY_KEY')
                ->set('mode', 'on')->set('model', 'fixture')->set('cost', 25)
                ->set('budget', 1000)->set('runs', 40)->call('save', 'test-secret-value')
                ->assertHasNoErrors()->assertSee('已加密保存')->assertDontSee('test-secret-value');
            $this->assertStringNotContainsString('test-secret-value', json_encode(app(Jarvis::class)->call('control-list')));
            $access->call('save', '', true)->assertHasNoErrors()->assertSet('mode', 'off');
            $page->call('unbind')->assertHasNoErrors()->assertSet('bindings', []);
            $page->set('guild', $git['Guild'])->set('role', $role)->set('channel', $channel)->call('save')->assertHasNoErrors();
            $this->assertSame('off', app(Jarvis::class)->call('control-list')['Controls'][$site]['Policy']['Mode']);
        } finally {
            unset($_ENV['JARVIS_MCP_DIR']);
            if ($previous !== null) {
                $_ENV['JARVIS_MCP_DIR'] = $previous;
            }
        }
    }

    public function test_access(): void
    {
        $this->withExceptionHandling();
        $this->get('/admin/login')->assertOk();
        $this->get('/admin')->assertRedirect('/admin/login');
        $this->get('/admin/isolation')->assertRedirect('/admin/login');
        $this->get('/admin/mcp-projects')->assertRedirect('/admin/login');
        $this->get('/admin/access-center')->assertRedirect('/admin/login');
        $this->login(false);
        $this->get('/admin')->assertForbidden();
        $this->get('/admin/isolation')->assertForbidden();
        $this->get('/admin/mcp-projects')->assertForbidden();
        $this->get('/admin/access-center')->assertForbidden();
    }

    private function secondProject(): array
    {
        $project = $this->settings['Projects'][0];
        $project['Name'] = 'second';
        $project['Channel'] = '555555555555555555';
        $project['Repo'] = $this->dir.'/second';
        File::ensureDirectoryExists($project['Repo'].'/.git');
        $this->settings['Roots'][] = $project['Repo'];
        $this->settings['Projects'][] = $project;
        File::put(config('jarvis.config'), json_encode($this->settings));

        return [$this->settings['Projects'][0], $project];
    }

    public function test_isolation_detects_shared_resources_without_disclosing_values(): void
    {
        $this->login();
        $this->get('/admin/isolation')->assertOk()->assertSee('請先加入另一個專案');
        [$a, $b] = $this->secondProject();
        File::ensureDirectoryExists($this->dir.'/shared/uploads');
        $common = "REDIS_PREFIX=demo\nCACHE_PREFIX=demo\nAWS_BUCKET=private-bucket\nPAY_API_KEY=private-api-value\n";
        $first = "DB_URL=mysql://account:private-password@localhost:3306/secret_db\nREDIS_URL=redis://localhost:6379/0\nAPI_URL=https://private-api.test/a\nSTORAGE_PATH=../shared\n";
        $second = "DB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_DATABASE=secret_db\nREDIS_HOST=127.0.0.1\nAPI_URL=https://private-api.test/b\nSTORAGE_PATH=../shared/uploads\n";
        File::put($a['Repo'].'/.env', $common.$first);
        File::put($b['Repo'].'/.env', $common.$second);
        $page = Livewire::test(Isolation::class)->set('left', $a['Channel'])->set('right', $b['Channel'])
            ->call('inspect')->assertHasNoErrors()->assertSee('檢測結果')
            ->assertDontSee('private-password')->assertDontSee('private-api-value')
            ->assertDontSee('private-api.test')->assertDontSee('secret_db')->assertDontSee('private-bucket');
        $rows = array_column($page->get('report'), 'status', 'name');
        foreach (['資料庫', 'Redis', '本機與掛載儲存', '物件儲存', '外部 API 憑證'] as $name) {
            $this->assertSame('有重疊', $rows[$name], $name);
        }
        $this->assertSame('需確認', $rows['外部 API 主機']);
        $this->assertSame('需確認', $rows['Redis 快取前綴']);
        $this->assertSame('設定不同', $rows['Git 共用目錄']);
        $this->assertSame($common.$first, File::get($a['Repo'].'/.env'));
        $page->set('right', $a['Channel'])->assertSet('report', [])->call('inspect')->assertHasErrors('pair');
        $page->set('right', '../other')->call('inspect')->assertHasErrors('pair');
        File::put(config('jarvis.config'), json_encode($this->settings, JSON_PRETTY_PRINT));
        $page->set('right', $b['Channel'])->call('inspect')->assertHasErrors('pair');
    }

    public function test_isolation_distinct_missing_and_malformed_sources(): void
    {
        [$a, $b] = $this->secondProject();
        $check = new IsolationCheck();
        $inspect = fn () => array_column($check->compare($a, $b, false), 'status', 'name');
        $this->assertSame('資料不足', $inspect()['資料庫']);
        foreach ([$a, $b] as $project) {
            $name = $project['Name'];
            File::ensureDirectoryExists($project['Repo'].'/storage');
            File::put($project['Repo'].'/.env', "DB_CONNECTION=pgsql\nDB_HOST=db\nDB_DATABASE=$name\nREDIS_HOST=$name\nAWS_BUCKET=$name\nAPI_KEY=$name\nAPI_BASE_URL=https://$name.test\n");
        }
        $rows = $inspect();
        foreach (['資料庫', 'Redis', '本機與掛載儲存', '物件儲存', '外部 API 主機', '外部 API 憑證'] as $name) {
            $this->assertSame('設定不同', $rows[$name], $name);
        }
        File::put($a['Repo'].'/.env', 'API_KEY="broken-secret');
        $this->assertSame('資料不足', $inspect()['外部 API 憑證']);
        $same = array_column($check->compare($b, $b, false), 'status', 'name');
        $this->assertSame('有重疊', $same['專案目錄']);
        $this->assertSame('有重疊', $same['Git 共用目錄']);
    }

    public function test_shared_sqlite_git_worktree_and_separate_prefixes(): void
    {
        [$a, $b] = $this->secondProject();
        File::put($this->dir.'/shared.sqlite', '');
        File::put($b['Repo'].'/.git/commondir', '../../repo/.git');
        foreach ([$a, $b] as $project) {
            $name = $project['Name'];
            File::put($project['Repo'].'/.env', "DB_CONNECTION=sqlite\nDB_DATABASE=../shared.sqlite\nREDIS_HOST=cache\nREDIS_PREFIX=$name\nCACHE_PREFIX=$name\nAWS_BUCKET=shared\nAWS_ROOT=$name\n");
        }
        $rows = array_column((new IsolationCheck())->compare($a, $b, false), 'status', 'name');
        $this->assertSame('有重疊', $rows['資料庫']);
        $this->assertSame('有重疊', $rows['Git 共用目錄']);
        $this->assertSame('需確認', $rows['Redis']);
        $this->assertSame('設定不同', $rows['Redis 快取前綴']);
        $this->assertSame('需確認', $rows['物件儲存']);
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

    public function test_github_branch_selection_channel_action_and_revalidation(): void
    {
        $this->login();
        $jarvis = app(Jarvis::class);
        $initial = $jarvis->call('config');
        $state = $initial['State'];
        $project = $initial['Projects'][0];
        $guild = ['Name' => 'Studio', 'Channels' => [$project['Channel'] => 'dev'],
            'Categories' => ['777777777777777777' => 'Only developers'],
            'Roles' => [$project['Roles'][0]['ID'] => 'Editors']];
        File::put($state.'/discord-directory.json', json_encode([
            'Updated' => now()->toIso8601String(), 'Guilds' => [$project['Guild'] => $guild],
        ]));
        File::put($state.'/github-directory.json', json_encode([
            'Updated' => now()->toIso8601String(),
            'Repositories' => [
                'studio/site' => ['ID' => 11, 'Private' => true, 'default_branch' => 'main', 'Branches' => ['main', 'feature/map']],
                'studio/docs' => ['ID' => 12, 'Private' => false, 'default_branch' => 'trunk', 'Branches' => ['trunk']],
            ],
        ]));
        $form = Livewire::test(Projects::class)->assertSee('studio/site · 私人')->assertSee('studio/docs · 公開');
        $key = array_key_first($form->get('data.Projects'));
        $path = "data.Projects.$key";
        $action = TestAction::make('createChannel')->schemaComponent("Projects.$key.Channel", 'form');
        $form->mountAction($action)->assertActionMounted($action);
        $fields = $form->instance()->getSchema('mountedActionSchema0')->getComponents();
        $this->assertContains('Only developers', $fields[1]->getOptions());
        $jarvis->call('events');
        $db = new \PDO('sqlite:'.$state.'/jarvis.sqlite');
        $db->exec("CREATE TRIGGER mock_bot AFTER INSERT ON channel_requests
            WHEN NEW.name='web-dev' AND NEW.parent='777777777777777777'
            BEGIN UPDATE channel_requests SET status='done',result='888888888888888888' WHERE id=NEW.id; END");
        $guild['Channels']['888888888888888888'] = 'web-dev';
        File::put($state.'/discord-directory.json', json_encode([
            'Updated' => now()->toIso8601String(), 'Guilds' => [$project['Guild'] => $guild],
        ]));
        $form->set('mountedActions.0.data.name', 'web-dev')
            ->set('mountedActions.0.data.parent', '777777777777777777')->callMountedAction()
            ->assertHasNoErrors()->assertSet("$path.Channel", '888888888888888888');
        $form->set("$path.GitHub", 'studio/docs')->assertSet("$path.Branch", 'trunk')
            ->set("$path.GitHub", 'studio/site')->assertSet("$path.Branch", 'main')
            ->assertSee('feature/map')->set("$path.Branch", 'feature/map')
            ->call('save')->assertHasNoErrors();
        $saved = $jarvis->call('config');
        $this->assertSame(11, $saved['Projects'][0]['RepositoryID']);
        $this->assertSame('', $saved['Projects'][0]['Repo']);
        $this->assertSame('feature/map', $saved['Projects'][0]['Branch']);
        $this->assertSame('888888888888888888', $saved['Projects'][0]['Channel']);
        $key = array_key_first($form->get('data.Projects'));
        $form->set("data.Projects.$key.GitHub", 'studio/docs')->call('save')->assertHasNoErrors();
        $public = $jarvis->call('config');
        $this->assertSame(12, $public['Projects'][0]['RepositoryID']);
        $this->assertSame('trunk', $public['Projects'][0]['Branch']);
        $saved['Version'] = $public['Version'];
        $saved['Projects'][0]['Branch'] = 'trunk';
        $this->expectException(ValidationException::class);
        $jarvis->saveProjects($saved['Projects'], $saved['Version'], $saved['Owner']);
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
