# One-shot setup for Windows: build, then let the binary install autostart and PATH.
$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
    go build -trimpath -o bin\kuku.exe .\cmd\kuku
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
    .\bin\kuku.exe install
} finally {
    Pop-Location
}
