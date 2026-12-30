<?php

namespace App\Services;

use Dotenv\Dotenv;
use Throwable;

final class IsolationCheck
{
    private const UNKNOWN = '資料不足';
    private const DIFFERENT = '設定不同';
    private const SHARED = '有重疊';
    private const REVIEW = '需確認';

    private array $rows = [];

    public function compare(array $a, array $b, bool $legacy): array
    {
        $this->rows = [];
        if (!empty($a['GitHub']) || !empty($b['GitHub'])) {
            $same = !empty($a['RepositoryID']) && $a['RepositoryID'] === ($b['RepositoryID'] ?? null);
            $this->row('GitHub 儲存庫', $same ? self::SHARED : self::UNKNOWN,
                $same ? '共用 GitHub 儲存庫，請核對分支與角色。' : 'GitHub 專案按任務下載，無法從後台檢查部署主機的 .env、資料庫、Redis、儲存和 API。');
        } else {
            $left = $a['Repo'];
            $right = $b['Repo'];
            $this->paths('專案目錄', [$left], [$right], '請分開工作目錄，避免將一個專案置於另一個專案內。');
            $this->paths('Git 共用目錄', [$this->gitDirectory($left)], [$this->gitDirectory($right)], '共用 Git 物件庫與分支，請確認是否刻意使用同一個儲存庫。');
        }
        $this->row('Discord 頻道', $a['Channel'] === $b['Channel'] ? self::SHARED : self::DIFFERENT, '檢查父頻道綁定。');
        $shared = array_intersect(array_column($a['Roles'], 'ID'), array_column($b['Roles'], 'ID'));
        $this->row('Discord 身分組', $shared ? self::REVIEW : self::DIFFERENT,
            $shared ? '同一個身分組可進入兩個專案，請核對其讀寫與記憶權限。' : '仍須確認成員是否同時持有兩邊的角色。');
        $this->row('記憶範圍', self::REVIEW, $a['Guild'] === $b['Guild']
            ? '兩邊共用全域及伺服器記憶。專案專屬規則請存入 project。'
            : '兩邊共用全域記憶。專案記憶按伺服器、頻道與路徑區隔。');
        $this->row('Docker 工作目錄', $legacy ? self::REVIEW : self::DIFFERENT, $legacy
            ? '本機信任模式沒有容器隔離。'
            : '依團隊模式設定，每個任務建立獨立工作目錄。未檢查執行中的容器。');

        if (!isset($left, $right)) {
            return $this->rows;
        }
        $x = $this->environment($left);
        $y = $this->environment($right);
        $this->row('環境設定來源', $x && $y ? '已讀取' : self::UNKNOWN,
            'A：'.($x ? '已讀取' : '無法讀取').'，B：'.($y ? '已讀取' : '無法讀取').'。只解析專案根目錄的一般 .env 檔案。');
        $this->database($this->dbTarget($x, $left), $this->dbTarget($y, $right));
        $this->redis($x, $y);
        $this->paths('本機與掛載儲存', $this->storage($left, $x), $this->storage($right, $y),
            '檢查 storage、public/storage 和自訂儲存目錄的實際位置及連結。');
        $this->bucket($x, $y);
        $this->apis($x, $y);

        return $this->rows;
    }

    private function row(string $name, string $status, string $detail): void
    {
        $this->rows[] = compact('name', 'status', 'detail');
    }

    private function environment(string $repo): array
    {
        $file = $repo.'/.env';
        if (is_link($file) || ! is_file($file) || ! is_readable($file)) {
            return [];
        }
        try {
            $raw = file_get_contents($file, false, null, 0, 1048577);
            if ($raw === false || strlen($raw) > 1048576) {
                return [];
            }
            return array_filter(Dotenv::parse($raw), static fn ($value) =>
                is_string($value) && trim($value) !== '' && ! str_contains($value, '$'.'{'));
        } catch (Throwable) {
            // Parse errors may include source lines with credentials.
            return [];
        }
    }

    private function path(string $repo, string $value): ?string
    {
        if ($value === '' || str_contains($value, "\0") || str_contains($value, '://')) {
            return null;
        }
        $value = str_replace('\\', '/', $value);
        if (str_starts_with($value, '//')) {
            return null;
        }
        $absolute = str_starts_with($value, '/') || preg_match('~^[A-Za-z]:/~', $value);
        $real = realpath($absolute ? $value : $repo.'/'.$value);
        if ($real === false) {
            return null;
        }
        return PHP_OS_FAMILY === 'Windows' ? strtolower(str_replace('\\', '/', $real)) : $real;
    }

    private function gitDirectory(string $repo): ?string
    {
        $dir = $repo.'/.git';
        if (is_file($dir) && ! is_link($dir)) {
            $line = @file_get_contents($dir, false, null, 0, 4096);
            if (! $line || ! str_starts_with($line, 'gitdir: ')) {
                return null;
            }
            $dir = $this->path($repo, trim(substr($line, 8)));
        }
        if (! $dir || ! is_dir($dir)) {
            return null;
        }
        if (is_link($dir.'/commondir')) {
            return null;
        }
        if (is_file($dir.'/commondir')) {
            return $this->path($dir, trim((string) @file_get_contents($dir.'/commondir', false, null, 0, 4096)));
        }
        return $this->path($dir, '.');
    }

    private function storage(string $repo, array $env): array
    {
        $paths = [$env['LARAVEL_STORAGE_PATH'] ?? 'storage'];
        foreach (['STORAGE_PATH', 'FILESYSTEM_ROOT', 'UPLOAD_PATH'] as $key) {
            if (isset($env[$key])) {
                $paths[] = $env[$key];
            }
        }
        if (file_exists($repo.'/public/storage') || is_link($repo.'/public/storage')) {
            $paths[] = 'public/storage';
        }
        return array_map(fn ($value) => $this->path($repo, $value), $paths);
    }

    private function paths(string $name, array $x, array $y, string $hint): void
    {
        foreach (array_filter($x) as $left) {
            foreach (array_filter($y) as $right) {
                $a = rtrim($left, '/').'/';
                $b = rtrim($right, '/').'/';
                if (str_starts_with($a, $b) || str_starts_with($b, $a)) {
                    $this->row($name, self::SHARED, $hint);
                    return;
                }
            }
        }
        $missing = in_array(null, [...$x, ...$y], true);
        $this->row($name, $missing ? self::UNKNOWN : self::DIFFERENT,
            $missing ? '請確認目錄、掛載位置及讀取權限。' : '已辨識的路徑沒有重疊。');
    }

    private function host(string $host): string
    {
        $host = strtolower(rtrim(trim($host, '[]'), '.'));
        return in_array($host, ['localhost', '::1', '127.0.0.1'], true) ? 'localhost' : $host;
    }

    private function dbTarget(array $env, string $repo): ?array
    {
        $url = $env['DB_URL'] ?? $env['DATABASE_URL'] ?? null;
        $parts = $url ? parse_url($url) : [];
        if ($url && ! isset($parts['scheme'], $parts['host'], $parts['path'])) {
            return null;
        }
        $driver = strtolower($parts['scheme'] ?? $env['DB_CONNECTION'] ?? '');
        $database = isset($parts['path']) ? rawurldecode(ltrim($parts['path'], '/')) : ($env['DB_DATABASE'] ?? '');
        if ($driver === 'sqlite') {
            if ($database === ':memory:') {
                return ['memory'];
            }
            $file = $this->path($repo, $database);
            return $file ? ['sqlite', $file] : null;
        }
        $driver = match ($driver) {
            'mariadb' => 'mysql',
            'postgres', 'postgresql' => 'pgsql',
            default => $driver,
        };
        $default = ['mysql' => 3306, 'pgsql' => 5432, 'sqlsrv' => 1433][$driver] ?? null;
        $host = $parts['host'] ?? $env['DB_HOST'] ?? '';
        if (! $default || ! $host || ! $database || isset($env['DB_SOCKET'])) {
            return null;
        }
        return [$driver, $this->host($host), (int) ($parts['port'] ?? $env['DB_PORT'] ?? $default), $database];
    }

    private function database(?array $a, ?array $b): void
    {
        if (! $a || ! $b) {
            $this->row('資料庫', self::UNKNOWN, '請確認 DB_CONNECTION、DB_HOST、DB_DATABASE 或連線 URL。SQLite 檔案須已存在。');
        } elseif ($a === $b && $a !== ['memory']) {
            $this->row('資料庫', self::SHARED, '同一個資料庫或 SQLite 檔案。請分開資料庫與測試帳戶。');
        } else {
            $this->row('資料庫', self::DIFFERENT, '資料庫目標不同，或使用行程內的 SQLite 記憶體資料庫。');
        }
    }

    private function redisTarget(array $env): ?array
    {
        $parts = isset($env['REDIS_URL']) ? parse_url($env['REDIS_URL']) : [];
        if (isset($env['REDIS_URL']) && ! isset($parts['host'])) {
            return null;
        }
        $host = $parts['host'] ?? $env['REDIS_HOST'] ?? null;
        if (! $host) {
            return null;
        }
        $db = trim($parts['path'] ?? '', '/');
        return [
            'endpoint' => [$this->host($host), (int) ($parts['port'] ?? $env['REDIS_PORT'] ?? 6379)],
            'indexes' => $db !== '' ? [$db] : [$env['REDIS_DB'] ?? '0', $env['REDIS_CACHE_DB'] ?? '1'],
            'prefix' => $env['REDIS_PREFIX'] ?? null,
        ];
    }

    private function redis(array $x, array $y): void
    {
        $a = $this->redisTarget($x);
        $b = $this->redisTarget($y);
        if (! $a || ! $b) {
            $this->row('Redis', self::UNKNOWN, '請確認 REDIS_URL 或 REDIS_HOST 及使用的 DB 編號。');
        } elseif ($a['endpoint'] !== $b['endpoint']) {
            $this->row('Redis', self::DIFFERENT, 'Redis 端點設定不同。');
        } elseif (! array_intersect($a['indexes'], $b['indexes'])) {
            $this->row('Redis', self::REVIEW, '共用 Redis 服務，邏輯 DB 分開。請確認清理操作的作用範圍。');
        } elseif ($a['prefix'] && $b['prefix'] && $a['prefix'] === $b['prefix']) {
            $this->row('Redis', self::SHARED, 'Redis 端點、DB 編號和 REDIS_PREFIX 重疊，請分開命名空間。');
        } else {
            $this->row('Redis', self::REVIEW, '共用 Redis DB。請核對 REDIS_PREFIX、CACHE_PREFIX、佇列與清除快取操作。');
        }
        if ($a && $b && $a['endpoint'] === $b['endpoint']) {
            $cacheA = $x['CACHE_PREFIX'] ?? null;
            $cacheB = $y['CACHE_PREFIX'] ?? null;
            $status = ! $cacheA || ! $cacheB ? self::UNKNOWN : ($cacheA === $cacheB ? self::REVIEW : self::DIFFERENT);
            $this->row('Redis 快取前綴', $status, match ($status) {
                self::UNKNOWN => '未明確指定兩邊的 CACHE_PREFIX，請核對 Laravel 預設值。',
                self::REVIEW => 'CACHE_PREFIX 相同，請確認快取 DB 與連線前綴。',
                default => 'CACHE_PREFIX 不同，仍須留意同一個 DB 的清除操作。',
            });
        }
    }

    private function bucket(array $x, array $y): void
    {
        $a = $x['AWS_BUCKET'] ?? $x['S3_BUCKET'] ?? null;
        $b = $y['AWS_BUCKET'] ?? $y['S3_BUCKET'] ?? null;
        if (! $a || ! $b) {
            $this->row('物件儲存', self::UNKNOWN, '未取得兩邊的 AWS_BUCKET 或 S3_BUCKET。');
        } elseif ($a === $b) {
            $sameEndpoint = ($x['AWS_ENDPOINT'] ?? $x['S3_ENDPOINT'] ?? '') === ($y['AWS_ENDPOINT'] ?? $y['S3_ENDPOINT'] ?? '');
            $prefixA = trim($x['AWS_ROOT'] ?? $x['S3_PREFIX'] ?? '', '/').'/';
            $prefixB = trim($y['AWS_ROOT'] ?? $y['S3_PREFIX'] ?? '', '/').'/';
            $overlap = $prefixA === '/' || $prefixB === '/' || str_starts_with($prefixA, $prefixB) || str_starts_with($prefixB, $prefixA);
            $this->row('物件儲存', $sameEndpoint && $overlap ? self::SHARED : self::REVIEW,
                $sameEndpoint && $overlap ? 'Bucket 同名，儲存前綴重疊或未明確區隔。' : 'Bucket 同名。請核對服務端點、路徑前綴及存取政策。');
        } else {
            $this->row('物件儲存', self::DIFFERENT, 'Bucket 名稱不同。');
        }
    }

    private function apis(array $x, array $y): void
    {
        $extract = function (array $env) {
            $endpoints = $keys = [];
            foreach ($env as $name => $value) {
                if (preg_match('/(^|_)(API(_BASE)?_URL|BASE_URL|API_ENDPOINT|WEBHOOK_URL)$/', $name)) {
                    $host = parse_url($value, PHP_URL_HOST);
                    if ($host) {
                        $endpoints[] = $this->host($host);
                    }
                }
                if (preg_match('/(^|_)(API_KEY|API_TOKEN|ACCESS_TOKEN|SECRET_KEY|API_SECRET|TOKEN)$/', $name)) {
                    $keys[] = $value;
                }
            }
            return [$endpoints, $keys];
        };
        [$hostsA, $keysA] = $extract($x);
        [$hostsB, $keysB] = $extract($y);
        foreach (['外部 API 主機' => [$hostsA, $hostsB], '外部 API 憑證' => [$keysA, $keysB]] as $label => [$a, $b]) {
            $same = array_intersect($a, $b);
            $status = ! $a || ! $b ? self::UNKNOWN : self::DIFFERENT;
            $detail = $status === self::UNKNOWN ? '缺少可辨識的設定，請核對部署環境。' : '已辨識的設定值不同。';
            if ($same) {
                $status = $label === '外部 API 主機' ? self::REVIEW : self::SHARED;
                $detail = $status === self::REVIEW ? '呼叫同一主機，請確認租戶與測試環境。' : '偵測到相同憑證。請分開金鑰和授權範圍。';
            }
            $this->row($label, $status, $detail);
        }
    }
}
