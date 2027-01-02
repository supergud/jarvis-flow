<?php

return [
    'socket' => env('JARVIS_ADMIN_SOCKET'),
    'require_mfa' => env('JARVIS_REQUIRE_MFA', false),
    'binary' => env('JARVIS_BINARY') ?: base_path('../jarvis-flow'.(PHP_OS_FAMILY === 'Windows' ? '.exe' : '')),
    'config' => env('JARVIS_CONFIG') ?: base_path('../config.json'),
];
