# Android nativo Material 3 + agente Go. Saída: dist/4g2proxy.apk.
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$android = Join-Path $root "android"
$jdkDir = Get-ChildItem (Join-Path $root "tools\jdk21") -Directory -ErrorAction SilentlyContinue | Select-Object -First 1
$jdkHome = if ($jdkDir) { $jdkDir.FullName } else { $env:JAVA_HOME }
if (-not $jdkHome -or -not (Test-Path "$jdkHome\bin\java.exe")) { throw "Defina JAVA_HOME (JDK 21) ou instale em tools/jdk21." }
$sdk = Join-Path $root "tools\android-sdk"
if (-not (Test-Path $sdk)) { $sdk = $env:ANDROID_HOME }
if (-not $sdk -or -not (Test-Path "$sdk\platforms\android-34\android.jar")) { throw "Android SDK com android-34 não encontrado." }
$bt = Join-Path $sdk "build-tools\36.0.0"
if (-not (Test-Path $bt)) { $bt = Join-Path $sdk "build-tools\34.0.0" }
if (-not (Test-Path "$bt\apksigner.bat")) { throw "Instale build-tools 36.0.0 ou 34.0.0." }

$gradle = Join-Path $root "tools\gradle-8.7\bin\gradle.bat"
if (-not (Test-Path $gradle)) {
    $zip = Join-Path $root "tools\gradle-8.7-bin.zip"
    New-Item -ItemType Directory -Force (Split-Path $zip) | Out-Null
    if (-not (Test-Path $zip)) {
        Write-Host "Baixando Gradle 8.7..."
        Invoke-WebRequest -UseBasicParsing "https://services.gradle.org/distributions/gradle-8.7-bin.zip" -OutFile $zip
    }
    $expected = "544c35d6bd849ae8a5ed0bcea39ba677dc40f49df7d1835561582da2009b961d"
    if ((Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant() -ne $expected) {
        throw "Checksum do Gradle inválido. Remova tools/gradle-8.7-bin.zip e tente novamente."
    }
    Expand-Archive $zip -DestinationPath (Join-Path $root "tools") -Force
}

$savedEnv = @{}
foreach ($key in @("JAVA_HOME", "ANDROID_HOME", "GOOS", "GOARCH", "GOARM", "CGO_ENABLED")) {
    $savedEnv[$key] = [Environment]::GetEnvironmentVariable($key, "Process")
}
Push-Location $root
try {
    $env:JAVA_HOME = $jdkHome
    $env:ANDROID_HOME = $sdk
    $env:CGO_ENABLED = "0"
    $env:GOOS = "linux"
    $libs = Join-Path $android "build\agent-libs"
    New-Item -ItemType Directory -Force "$libs\arm64-v8a", "$libs\armeabi-v7a", "$root\dist" | Out-Null
    $env:GOARCH = "arm64"
    Remove-Item Env:GOARM -ErrorAction SilentlyContinue
    go build -trimpath -ldflags "-s -w" -o "$libs\arm64-v8a\libagent.so" ./agent
    if ($LASTEXITCODE -ne 0) { throw "Falha ao compilar agente ARM64." }
    $env:GOARCH = "arm"
    $env:GOARM = "7"
    go build -trimpath -ldflags "-s -w" -o "$libs\armeabi-v7a\libagent.so" ./agent
    if ($LASTEXITCODE -ne 0) { throw "Falha ao compilar agente ARMv7." }

    & $gradle -p $android --no-daemon --console=plain assembleRelease lintRelease testReleaseUnitTest
    if ($LASTEXITCODE -ne 0) { throw "Falha no build/lint Android." }
    $outputs = @(Get-ChildItem "$android\build\outputs\apk\release" -Filter "*-unsigned.apk")
    if ($outputs.Count -ne 1) { throw "Esperado um APK release não assinado no output do Gradle." }
    $unsigned = $outputs[0].FullName
    $aligned = Join-Path $android "build\aligned.apk"
    & "$bt\zipalign.exe" -f 4 $unsigned $aligned
    if ($LASTEXITCODE -ne 0) { throw "zipalign falhou." }

    $ks = Join-Path $android "keystore.jks"
    if (-not (Test-Path $ks)) {
        Write-Host "Gerando keystore local; preserve-o para futuras atualizações."
        & "$jdkHome\bin\keytool.exe" -genkeypair -keystore $ks -storetype PKCS12 `
            -storepass 4g2proxy -keypass 4g2proxy -alias 4g2proxy `
            -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=4G2Proxy"
        if ($LASTEXITCODE -ne 0) { throw "keytool falhou." }
    }
    $apk = Join-Path $root "dist\4g2proxy.apk"
    & "$bt\apksigner.bat" sign --ks $ks --ks-pass pass:4g2proxy --key-pass pass:4g2proxy --out $apk $aligned
    if ($LASTEXITCODE -ne 0) { throw "Assinatura do APK falhou." }
    & "$bt\apksigner.bat" verify $apk
    if ($LASTEXITCODE -ne 0) { throw "Verificação da assinatura falhou." }
    Write-Host "APK gerado: $apk"
} finally {
    Pop-Location
    foreach ($key in $savedEnv.Keys) {
        [Environment]::SetEnvironmentVariable($key, $savedEnv[$key], "Process")
    }
}
