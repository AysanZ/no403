# Install no403 on Windows:  irm https://github.com/AysanZ/no403/raw/main/install.ps1 | iex
# Puts no403.exe in %LOCALAPPDATA%\no403 and adds it to your user PATH. No admin. Checks the checksum.
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$repo = 'AysanZ/no403'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$file = "no403_windows_$arch.zip"
$base = if ($env:NO403_URL) { $env:NO403_URL } else { "https://github.com/$repo/releases/latest/download" }
$dir  = if ($env:NO403_DIR) { $env:NO403_DIR } else { Join-Path $env:LOCALAPPDATA 'no403' }
$tmp  = Join-Path ([IO.Path]::GetTempPath()) ("no403-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp | Out-Null

try {
    Write-Host "Downloading $file..."
    Invoke-WebRequest -UseBasicParsing "$base/$file" -OutFile (Join-Path $tmp $file)
    Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

    $want = (Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -match " $([regex]::Escape($file))$" }) -split ' ' | Select-Object -First 1
    $got  = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $file)).Hash.ToLower()
    if (-not $want -or $want.ToLower() -ne $got) {
        throw "checksum mismatch, not installing (a broken download, or someone in the middle)"
    }

    Expand-Archive -Force (Join-Path $tmp $file) $tmp
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    Copy-Item -Force (Join-Path $tmp 'no403.exe') (Join-Path $dir 'no403.exe')
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not (($userPath -split ';') -contains $dir)) {
    [Environment]::SetEnvironmentVariable('Path', (($userPath.TrimEnd(';'), $dir) -join ';').TrimStart(';'), 'User')
    Write-Host "Added $dir to your PATH."
}
$env:Path = "$env:Path;$dir"
Write-Host ("Installed " + (& (Join-Path $dir 'no403.exe') version))
Write-Host "Run: no403   (in a new terminal if this one doesn't find it)"
