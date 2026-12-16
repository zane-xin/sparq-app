param(
    [ValidateSet("help", "dev", "run", "build")]
    [string]$Target = "help",
    [string]$GO = $(if ($env:GO) { $env:GO } else { "go" }),
    [string]$BinDir = $(if ($env:BIN_DIR) { $env:BIN_DIR } else { "bin" }),
    [string]$GOOS = $env:GOOS,
    [string]$GOARCH = $env:GOARCH,
    [string]$Tags = $env:TAGS,
    [string]$LdFlags = $env:LDFLAGS,
    [Alias("Args")]
    [string]$CommandArgs = $env:ARGS
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

switch ($Target) {
    "help" {
        Write-Host '.\make.cmd dev'
        Write-Host '.\make.cmd run -Args "version"'
        Write-Host '.\make.cmd build'
        return
    }
    "dev" {
        if (-not $env:APP_ENV) { $env:APP_ENV = "dev" }
        if (-not $env:APP_ADDR) { $env:APP_ADDR = "127.0.0.1:19090" }
        & $GO -C runtime run ../cmd/sparq run
    }
    "run" {
        $goArgs = @("-C", "runtime", "run", "../cmd/sparq")
        if ($CommandArgs) { $goArgs += $CommandArgs -split "\s+" }
        & $GO @goArgs
    }
    "build" {
        if ($GOOS) { $env:GOOS = $GOOS }
        if ($GOARCH) { $env:GOARCH = $GOARCH }
        if (-not $env:CGO_ENABLED) { $env:CGO_ENABLED = "0" }
        $goArgs = @("build", "-trimpath", "-o", "$BinDir/")
        if ($Tags) { $goArgs += @("-tags", $Tags) }
        if ($LdFlags) { $goArgs += @("-ldflags", $LdFlags) }
        & $GO @goArgs ./cmd/sparq
    }
}
exit $LASTEXITCODE
