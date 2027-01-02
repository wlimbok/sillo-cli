& {
  $ErrorActionPreference = 'Stop'
  try {
    $version = 'v0.1.3'
    if ($env:SILLO_VERSION) { $version = $env:SILLO_VERSION }
    $repo = 'wlimbok/sillo-cli'

    $archEnv = $env:PROCESSOR_ARCHITECTURE
    if ($env:PROCESSOR_ARCHITEW6432) { $archEnv = $env:PROCESSOR_ARCHITEW6432 }
    switch ($archEnv) {
      'AMD64' { $arch = 'amd64' }
      'ARM64' { $arch = 'arm64' }
      default { throw "unsupported architecture: $archEnv" }
    }

    $name = "sillo_${version}_windows_${arch}.zip"
    $own = "https://www.sillo.work/download/$name"
    $github = "https://github.com/$repo/releases/download/$version/$name"
    $ownSums = 'https://www.sillo.work/download/SHA256SUMS'
    $githubSums = "https://github.com/$repo/releases/download/$version/SHA256SUMS"

    $curlCmd = @(Get-Command curl -CommandType Application -ErrorAction SilentlyContinue) | Select-Object -First 1
    if (-not $curlCmd) {
      $curlCmd = @(Get-Command curl.exe -CommandType Application -ErrorAction SilentlyContinue) | Select-Object -First 1
    }
    if (-not $curlCmd) { throw 'curl is required' }
    $Curl = $curlCmd.Source

    function Test-HtmlFile([string]$path) {
      $stream = [System.IO.File]::OpenRead($path)
      try {
        $buf = New-Object byte[] 64
        $n = $stream.Read($buf, 0, 64)
      } finally {
        $stream.Close()
      }
      $text = [System.Text.Encoding]::ASCII.GetString($buf, 0, $n).TrimStart()
      return $text.StartsWith('<')
    }

    function Test-Checksum([string]$archive, [string]$sumsPath, [string]$archiveName) {
      if (Test-HtmlFile $sumsPath) { return $true }
      $listed = $false
      $want = ''
      foreach ($line in [System.IO.File]::ReadAllLines($sumsPath)) {
        $parts = @($line -split '\s+' | Where-Object { $_ -ne '' })
        if ($parts.Count -eq 2 -and $parts[0] -match '^[0-9A-Fa-f]{64}$') {
          $listed = $true
          $file = $parts[1]
          if ($file.StartsWith('*')) { $file = $file.Substring(1) }
          if ($file -eq $archiveName) { $want = $parts[0] }
        }
      }
      if (-not $listed) { return $true }
      if (-not $want) { return $false }
      $got = (Get-FileHash -Algorithm SHA256 -Path $archive).Hash
      return ($got -eq $want)
    }

    function Save-Sillo([string]$zipPath, [string]$destExe) {
      Add-Type -AssemblyName System.IO.Compression.FileSystem
      try {
        $zip = [System.IO.Compression.ZipFile]::OpenRead($zipPath)
      } catch {
        return $false
      }
      try {
        foreach ($entry in $zip.Entries) {
          $entryName = $entry.FullName.Replace('\', '/')
          if ($entryName -ne 'sillo.exe' -and $entryName -ne './sillo.exe') { continue }
          if ($entry.FullName.EndsWith('/') -or $entry.FullName.EndsWith('\')) { continue }
          $unix = ($entry.ExternalFileAttributes -shr 16) -band 0xF000
          if ($unix -eq 0xA000 -or $unix -eq 0x4000) { continue }
          if ($entry.Length -lt 1) { return $false }
          $out = [System.IO.File]::Create($destExe)
          try {
            $inputStream = $entry.Open()
            try { $inputStream.CopyTo($out) } finally { $inputStream.Close() }
          } finally {
            $out.Close()
          }
          if ((Get-Item $destExe).Length -lt 1) { return $false }
          return $true
        }
      } catch {
        return $false
      } finally {
        $zip.Dispose()
      }
      return $false
    }

    function Install-Exe([string]$Source, [string]$Destination) {
      $next = "$Destination.new"
      $old = "$Destination.old"
      Copy-Item -Force $Source $next
      if (-not (Test-Path $Destination)) {
        Move-Item -Force $next $Destination
        return
      }
      try {
        Move-Item -Force $next $Destination -ErrorAction Stop
        return
      } catch {
      }
      Remove-Item $old -Force -ErrorAction SilentlyContinue
      try {
        Move-Item -Force $Destination $old
        Move-Item -Force $next $Destination
      } catch {
        if ((Test-Path $old) -and -not (Test-Path $Destination)) {
          Move-Item -Force $old $Destination
        }
        throw 'install failed'
      }
      Remove-Item $old -Force -ErrorAction SilentlyContinue
    }

    function Invoke-Take([string]$url, [string]$sumsUrl, [string]$work) {
      $pkg = Join-Path $work 'pkg.zip'
      $sums = Join-Path $work 'SHA256SUMS'
      $exe = Join-Path $work 'sillo.exe'
      Remove-Item $pkg, $sums, $exe -ErrorAction SilentlyContinue
      & $Curl -fsSL $url -o $pkg 2>$null
      if ($LASTEXITCODE -ne 0) { return $false }
      if (Test-HtmlFile $pkg) { return $false }
      & $Curl -fsSL $sumsUrl -o $sums 2>$null
      if ($LASTEXITCODE -eq 0) {
        if (-not (Test-Checksum $pkg $sums $name)) { return $false }
      } else {
        Remove-Item $sums -ErrorAction SilentlyContinue
      }
      return (Save-Sillo $pkg $exe)
    }

    if (-not $env:USERPROFILE) { throw 'USERPROFILE is required' }
    $work = Join-Path ([System.IO.Path]::GetTempPath()) ("sillo-install-" + [System.Guid]::NewGuid().ToString('n'))
    New-Item -ItemType Directory -Path $work | Out-Null
    try {
      $ok = Invoke-Take $own $ownSums $work
      if (-not $ok) { $ok = Invoke-Take $github $githubSums $work }
      if (-not $ok) { throw 'download failed' }
      $destDir = Join-Path $env:USERPROFILE '.local\bin'
      $dest = Join-Path $destDir 'sillo.exe'
      New-Item -ItemType Directory -Force -Path $destDir | Out-Null
      New-Item -ItemType Directory -Force -Path (Join-Path $env:USERPROFILE '.sillo') | Out-Null
      Install-Exe (Join-Path $work 'sillo.exe') $dest
      Write-Output "installed $dest"
      $sep = [System.IO.Path]::PathSeparator
      $found = $false
      foreach ($part in $env:PATH.Split($sep)) {
        if ($part.TrimEnd('\', '/') -eq $destDir.TrimEnd('\', '/')) { $found = $true }
      }
      if (-not $found) { [Console]::Error.WriteLine("add $destDir to PATH") }
    } finally {
      Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
    }
  } catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    if ($PSCommandPath) { exit 1 }
  }
}
