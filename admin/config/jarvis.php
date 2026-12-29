<?php

return [
    'binary' => env('JARVIS_BINARY') ?: base_path('../jarvis-flow'.(PHP_OS_FAMILY === 'Windows' ? '.exe' : '')),
    'config' => env('JARVIS_CONFIG') ?: base_path('../config.json'),
];
