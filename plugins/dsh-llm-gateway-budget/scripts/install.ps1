param([ValidateSet('web','desktop')][string]$ProfileName='web')
$ErrorActionPreference='Stop'
$package=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
if ($ProfileName -eq 'desktop') {
  $dshHome = if ($env:DSH_HOME) { $env:DSH_HOME } else { Join-Path $env:USERPROFILE '.dsh' }
  $profileDir = Join-Path $dshHome 'profiles\desktop'
  $dshNode = Join-Path $dshHome 'dsh-runtimes\dsh-primary-runtime\dependencies\node\bin\node.exe'
  $dshPnpm = Join-Path $dshHome 'dsh-runtimes\dsh-primary-runtime\dependencies\pnpm\bin\pnpm.cjs'
  if (-not (Test-Path $profileDir)) { throw "Desktop profile not found: $profileDir" }
  Push-Location $profileDir
  try {
    if ((Test-Path $dshNode) -and (Test-Path $dshPnpm)) {
      & $dshNode $dshPnpm add $package
    } else {
      & pnpm add $package
    }
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $pkgPath = Join-Path $profileDir 'package.json'
    $nodeBin = if (Test-Path $dshNode) { $dshNode } else { 'node' }
    & $nodeBin -e "const fs=require('fs'),p=process.argv[1],m=JSON.parse(fs.readFileSync(p,'utf8'));m.dsh??={};m.dsh.profile??={};m.dsh.profile.bundles??=[];if(!m.dsh.profile.bundles.includes('dsh-llm-gateway-budget'))m.dsh.profile.bundles.push('dsh-llm-gateway-budget');fs.writeFileSync(p,JSON.stringify(m,null,2)+'\n','utf8');" $pkgPath
    exit $LASTEXITCODE
  } finally {
    Pop-Location
  }
}
& dsh plugin --profile $ProfileName add $package
exit $LASTEXITCODE
