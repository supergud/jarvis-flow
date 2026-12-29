<?php

namespace App\Services;

use Illuminate\Support\Arr;
use Illuminate\Support\Facades\File;
use Illuminate\Support\Facades\Log;
use Illuminate\Validation\ValidationException;
use Symfony\Component\Process\Process;

final class Jarvis
{
    public function call(string $command, array $data = []): array
    {
        $process = new Process([config('jarvis.binary'), 'admin', config('jarvis.config')]);
        $request = ['Command' => $command, 'Actor' => 'web/'.auth()->id()] + $data;
        $process->setInput(json_encode($request, JSON_THROW_ON_ERROR));
        $process->setTimeout(20);
        $process->run();

        if (! $process->isSuccessful()) {
            throw ValidationException::withMessages([
                'bridge' => trim($process->getErrorOutput()) ?: '請確認 Go 執行檔、config.json 和檔案權限。',
            ]);
        }

        return json_decode($process->getOutput(), true, flags: JSON_THROW_ON_ERROR);
    }

    public function saveProjects(array $projects, string $version, string $owner): void
    {
        $file = config('jarvis.config');
        $lock = fopen($file.'.lock', 'c');
        try {
            if (! flock($lock, LOCK_EX)) {
                throw ValidationException::withMessages(['bridge' => '無法鎖定設定檔。']);
            }
            $validated = $this->call('validate', [
                'Projects' => array_values($projects),
                'Version' => $version,
                'Owner' => $owner,
            ]);
            $settings = Arr::only($validated, ['Owner', 'State', 'Roots', 'Projects']);
            $json = json_encode($settings, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
            if ($validated['Legacy']) {
                File::replace($file.'.legacy-'.$version, File::get($file), 0600);
            }
            File::replace($file, $json.PHP_EOL, 0600);
            Log::notice('Projects updated', ['actor' => auth()->id(), 'previous' => $version]);
        } finally {
            fclose($lock);
        }
    }
}
