# Compila o APK 4g2proxy (Android) em dist/4g2proxy.apk
# Requer Android SDK (platforms;android-34 + build-tools;34.0.0), JDK 21 e Python no PATH.
$ErrorActionPreference = "Continue"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$android = Join-Path $root "android"
$build = Join-Path $android "build"

$jdk = Join-Path $root "tools\jdk21"
$jdkDir = Get-ChildItem $jdk -Directory -ErrorAction SilentlyContinue | Select-Object -First 1
if ($jdkDir) { $jdkHome = $jdkDir.FullName } elseif ($env:JAVA_HOME) { $jdkHome = $env:JAVA_HOME } else { throw "JDK 21 nao encontrado (tools/jdk21 ou JAVA_HOME)" }

$sdk = Join-Path $root "tools\android-sdk"
if (-not (Test-Path $sdk)) {
    if ($env:ANDROID_HOME) { $sdk = $env:ANDROID_HOME } else { throw "Android SDK nao encontrado (tools/android-sdk ou ANDROID_HOME)" }
}
$androidJar = Join-Path $sdk "platforms\android-34\android.jar"
$bt = Join-Path $sdk "build-tools\36.0.0"
if (-not (Test-Path $bt)) { $bt = Join-Path $sdk "build-tools\34.0.0" }
if (-not (Test-Path $androidJar)) { throw "android.jar nao encontrado em $androidJar" }

$zxing = Join-Path $root "tools\libs\zxing-core-3.5.3.jar"
if (-not (Test-Path $zxing)) {
    New-Item -ItemType Directory -Force -Path (Split-Path $zxing) | Out-Null
    Write-Host "baixando ZXing core 3.5.3"
    Invoke-WebRequest -Uri "https://repo1.maven.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar" -OutFile $zxing
}

$env:JAVA_HOME = $jdkHome
$env:PATH = "$jdkHome\bin;$env:PATH"

New-Item -ItemType Directory -Force -Path $build, (Join-Path $root "dist") | Out-Null
Remove-Item -Recurse -Force (Join-Path $build "gen"), (Join-Path $build "classes"), (Join-Path $build "dex"), (Join-Path $build "lib"), `
    (Join-Path $build "res.zip"), (Join-Path $build "base.apk"), (Join-Path $build "unsigned.apk"), `
    (Join-Path $build "aligned.apk"), (Join-Path $build "classes.jar") -ErrorAction SilentlyContinue

# 1) binarios Go do agente (linux/arm64 e linux/arm rodam no Android)
$env:CGO_ENABLED = "0"
$env:GOOS = "linux"
New-Item -ItemType Directory -Force -Path "$build\lib\arm64-v8a", "$build\lib\armeabi-v7a" | Out-Null
$env:GOARCH = "arm64"; Remove-Item Env:GOARM -ErrorAction SilentlyContinue
go build -trimpath -ldflags "-s -w" -o "$build\lib\arm64-v8a\libagent.so" "$root\agent"
if ($LASTEXITCODE -ne 0) { throw "falha ao compilar agente arm64" }
$env:GOARCH = "arm"; $env:GOARM = "7"
go build -trimpath -ldflags "-s -w" -o "$build\lib\armeabi-v7a\libagent.so" "$root\agent"
if ($LASTEXITCODE -ne 0) { throw "falha ao compilar agente arm" }
Remove-Item Env:GOOS, Env:GOARCH, Env:GOARM -ErrorAction SilentlyContinue

# 2) recursos
& "$bt\aapt2.exe" compile --dir "$android\res" -o "$build\res.zip"
if ($LASTEXITCODE -ne 0) { throw "aapt2 compile falhou" }

# 3) link (manifest + resources + R.java)
& "$bt\aapt2.exe" link -o "$build\base.apk" `
    -I "$androidJar" `
    --manifest "$android\AndroidManifest.xml" `
    -R "$build\res.zip" `
    --java "$build\gen" `
    --auto-add-overlay `
    --min-sdk-version 23 --target-sdk-version 33
if ($LASTEXITCODE -ne 0) { throw "aapt2 link falhou" }

# 4) javac
$srcFiles = @()
$srcFiles += Get-ChildItem "$android\src" -Recurse -Filter *.java | ForEach-Object FullName
$srcFiles += Get-ChildItem "$build\gen" -Recurse -Filter *.java | ForEach-Object FullName
$argfile = Join-Path $build "sources.txt"
$srcFiles | ForEach-Object { '"' + ($_ -replace '\\', '/') + '"' } | Set-Content -Encoding ASCII $argfile
New-Item -ItemType Directory -Force -Path "$build\classes" | Out-Null
& "$jdkHome\bin\javac.exe" --release 8 -Xlint:-options -classpath "$androidJar;$zxing" -d "$build\classes" "@$argfile"
if ($LASTEXITCODE -ne 0) { throw "javac falhou" }

# 5) d8 -> classes.dex
& "$jdkHome\bin\jar.exe" cf "$build\classes.jar" -C "$build\classes" .
New-Item -ItemType Directory -Force -Path "$build\dex" | Out-Null
& "$bt\d8.bat" --lib "$androidJar" --min-api 23 --output "$build\dex" "$build\classes.jar" "$zxing"
if ($LASTEXITCODE -ne 0) { throw "d8 falhou" }

# 6) empacotar classes.dex + libs nativas
& python (Join-Path $PSScriptRoot "apk_pack.py") "$build\base.apk" "$build\unsigned.apk" `
    "$build\dex\classes.dex" "classes.dex" `
    "$build\lib\arm64-v8a\libagent.so" "lib/arm64-v8a/libagent.so" `
    "$build\lib\armeabi-v7a\libagent.so" "lib/armeabi-v7a/libagent.so"
if ($LASTEXITCODE -ne 0) { throw "apk_pack falhou" }

# 7) zipalign + assinatura
& "$bt\zipalign.exe" -f 4 "$build\unsigned.apk" "$build\aligned.apk"
if ($LASTEXITCODE -ne 0) { throw "zipalign falhou" }

$ks = Join-Path $android "keystore.jks"
if (-not (Test-Path $ks)) {
    Write-Host "gerando keystore local (android/keystore.jks)"
    & "$jdkHome\bin\keytool.exe" -genkeypair -keystore $ks -storetype PKCS12 `
        -storepass 4g2proxy -keypass 4g2proxy -alias 4g2proxy `
        -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=4G2Proxy" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "keytool falhou" }
}

$apk = Join-Path $root "dist\4g2proxy.apk"
& "$bt\apksigner.bat" sign --ks $ks --ks-pass pass:4g2proxy --key-pass pass:4g2proxy --out $apk "$build\aligned.apk"
if ($LASTEXITCODE -ne 0) { throw "apksigner sign falhou" }

$verifyOut = & "$bt\apksigner.bat" verify --verbose $apk 2>&1
$verifyCode = $LASTEXITCODE
$verifyOut | Select-Object -First 6
if ($verifyCode -ne 0) { throw "apksigner verify falhou" }

Write-Host "APK gerado: $apk"
