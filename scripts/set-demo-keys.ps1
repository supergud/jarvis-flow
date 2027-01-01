param([string]$Target = 'demo')
$ErrorActionPreference = 'Stop'
$values = @()
try {
    foreach ($name in 'CODEX_API_KEY','ANTHROPIC_API_KEY') {
        $secret = Read-Host "$name (hidden)" -AsSecureString
        try {
            $value = [System.Net.NetworkCredential]::new('', $secret).Password
            if ($value -cnotmatch '^[a-zA-Z0-9_.-]{24,512}$') { throw "Check $name" }
            $values += $value
        } finally {
            $secret.Dispose()
            $value = $null
        }
    }
    if ($values[0] -eq $values[1]) { throw 'Use separate provider keys' }
    $values | ssh -o StrictHostKeyChecking=yes $Target 'set -eu; cd /etc/jarvis; umask 077; read -r a; read -r b; printf %s "$a" | tr -d "\r" > codex.key.new; printf %s "$b" | tr -d "\r" > claude.key.new; mv codex.key.new codex.key; mv claude.key.new claude.key'
    if ($LASTEXITCODE -ne 0) { throw 'SSH failed' }
    Write-Host 'Saved on server. Restart the bot to load credentials.'
} finally {
    $values = $null
}
