param(
    [string]$EnvFile = (Join-Path $PSScriptRoot '../backend/.env')
)

$ErrorActionPreference = 'Stop'
$envPath = (Resolve-Path -LiteralPath $EnvFile).Path
$settings = [IO.File]::ReadAllText($envPath)
$tokenLine = '(?m)^[ \t]*(?:export[ \t]+)?INFOCRAFT_MCP_TOKENS[ \t]*=[^\r\n]*'
$existing = [regex]::Match($settings, $tokenLine)
if ($existing.Success -and ($existing.Value.Split('=', 2)[1].Trim() -notin @('', '""', "''"))) {
    throw 'INFOCRAFT_MCP_TOKENS already exists. Remove the old binding from backend/.env before replacing it.'
}

$accountId = [guid]::Empty
if (-not [guid]::TryParse((Read-Host 'UUID tai khoan InfoCraft'), [ref]$accountId) -or $accountId -eq [guid]::Empty) {
    throw 'Enter a valid InfoCraft account UUID.'
}
$secret = Read-Host 'MCP token dang dung trong Antigravity (chi token, bo chu Bearer)' -AsSecureString
$token = [System.Net.NetworkCredential]::new('', $secret).Password.Trim()
if (-not $token -or $token -match '\s') {
    throw 'Enter the original token without the Bearer prefix.'
}

$sha256 = [Security.Cryptography.SHA256]::Create()
try {
    $hash = [BitConverter]::ToString($sha256.ComputeHash([Text.Encoding]::UTF8.GetBytes($token))).Replace('-', '').ToLowerInvariant()
} finally {
    $sha256.Dispose()
}
$binding = @{userId = $accountId.ToString(); sha256 = $hash; expiresAt = [DateTime]::UtcNow.AddHours(24).ToString('o')}
$json = ConvertTo-Json -Compress -InputObject @($binding)
$line = "INFOCRAFT_MCP_TOKENS='$json'"
if ($existing.Success) {
    $settings = $settings.Remove($existing.Index, $existing.Length).Insert($existing.Index, $line)
} else {
    $settings = $settings.TrimEnd() + [Environment]::NewLine + $line + [Environment]::NewLine
}

# Preserve an explicit SSL mode in the connection string or environment file.
$database = [regex]::Match($settings, '(?m)^[ \t]*(?:export[ \t]+)?DATABASE_URL[ \t]*=[ \t]*([^\r\n]+)')
$dbUri = $null
if ([Uri]::TryCreate($database.Groups[1].Value.Trim().Trim('"').Trim("'"), [UriKind]::Absolute, [ref]$dbUri) -and
    $dbUri.Host -match '(?:^|\.)supabase\.(?:com|co|net)$' -and
    $dbUri.Query -notmatch '[?&]sslmode=' -and $settings -notmatch '(?m)^\s*PGSSLMODE\s*=') {
    $settings = $settings.TrimEnd() + [Environment]::NewLine + 'PGSSLMODE=require' + [Environment]::NewLine
}
[IO.File]::WriteAllText($envPath, $settings, [Text.UTF8Encoding]::new($false))
Write-Output 'Saved the MCP token hash in backend/.env. The local binding is valid for 24 hours.'
