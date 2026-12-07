$ErrorActionPreference = "Stop"

$srcDir = Join-Path $PSScriptRoot "stockfish\src"
$objDir = Join-Path $PSScriptRoot "build\stockfish_obj"
$binDir = Join-Path $PSScriptRoot "bin"

New-Item -ItemType Directory -Force -Path $objDir | Out-Null
New-Item -ItemType Directory -Force -Path $binDir | Out-Null

$sources = @(
    "attacks.cpp", "benchmark.cpp", "bitboard.cpp", "evaluate.cpp", "main.cpp",
    "misc.cpp", "movegen.cpp", "movepick.cpp", "position.cpp",
    "search.cpp", "thread.cpp", "timeman.cpp", "tt.cpp", "uci.cpp", "ucioption.cpp", "tune.cpp",
    "syzygy/tbprobe.cpp",
    "nnue/nnue_accumulator.cpp", "nnue/nnue_misc.cpp", "nnue/network.cpp",
    "nnue/features/k32h3.cpp", "nnue/features/full_threats.cpp", "nnue/features/pp_3wide.cpp",
    "engine.cpp", "score.cpp", "memory.cpp"
)

$cxxFlags = @(
    "-std=c++17", "-O3", "-DNDEBUG", "-fno-exceptions", "-fno-ipa-cp-clone",
    "-DIS_64BIT", "-DUSE_POPCNT", "-DUSE_SSE2", "-DUSE_SSSE3", "-DUSE_SSE41", "-DUSE_AVX2",
    "-msse", "-msse2", "-msse3", "-mpopcnt", "-mssse3", "-msse4.1", "-mavx2", "-mbmi",
    "-Wall", "-Wextra", "-Wno-cast-qual", "-Wno-shadow"
)

$objs = @()
Push-Location $srcDir
try {
    foreach ($src in $sources) {
        $objName = ($src -replace '[\\/]', '_') -replace '\.cpp$', '.o'
        $objPath = Join-Path $objDir $objName
        $objs += $objPath
        Write-Host "Compiling $src ..."
        & g++ @cxxFlags -c $src -o $objPath
        if ($LASTEXITCODE -ne 0) {
            throw "Failed compiling $src"
        }
    }

    $outExe = Join-Path $binDir "stockfish.exe"
    Write-Host "Linking $outExe ..."
    & g++ @objs -static -lpthread -o $outExe
    if ($LASTEXITCODE -ne 0) {
        throw "Failed linking stockfish.exe"
    }

    Copy-Item -Force "nn-cffaa7088d7d.nnue" (Join-Path $binDir "nn-cffaa7088d7d.nnue")
    Write-Host "Built customized Stockfish successfully: $outExe"
} finally {
    Pop-Location
}
