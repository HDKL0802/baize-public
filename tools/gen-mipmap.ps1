# gen-mipmap.ps1 - generate Android launcher icons (mipmap PNGs) from the White-Ze beast mark.
# Usage: powershell -File gen-mipmap.ps1 -IconSource <path to icon-src.png> -ResRoot <path to mobile/android/res>
# Paths are passed as ARGUMENTS (Unicode-safe), not embedded in the file (PS 5.1 reads .ps1 as ANSI).
param([string]$IconSource, [string]$ResRoot)
$ErrorActionPreference = "Stop"
if (-not $IconSource -or -not $ResRoot) { throw "usage: gen-mipmap.ps1 -IconSource <png> -ResRoot <res dir>" }
Add-Type -AssemblyName System.Drawing
$src = [System.Drawing.Image]::FromFile($IconSource)
$sizes = [ordered]@{mdpi=48;hdpi=72;xhdpi=96;xxhdpi=144;xxxhdpi=192}
foreach ($k in $sizes.Keys) {
  $s = $sizes[$k]
  $bmp = New-Object System.Drawing.Bitmap($s, $s)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
  $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
  $g.DrawImage($src, 0, 0, $s, $s)
  $g.Dispose()
  $dir = Join-Path $ResRoot ("mipmap-" + $k)
  New-Item -ItemType Directory -Path $dir -Force | Out-Null
  $bmp.Save((Join-Path $dir "ic_launcher.png"), [System.Drawing.Imaging.ImageFormat]::Png)
  $bmp.Dispose()
  Write-Host ("mipmap-" + $k + " " + $s + "x" + $s + " OK")
}
$src.Dispose()
Write-Host DONE