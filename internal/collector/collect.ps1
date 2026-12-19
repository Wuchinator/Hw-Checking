& {
# HardCheck collector - https://github.com/hardcheck-dev/hardcheck
# Reads hardware info and settings. Does NOT collect serial numbers, user names, files or network data.
# Output: JSON report -> uploaded to the HardCheck server (when served by it) and saved to
# Desktop\hardcheck-report.json (or $env:HC_OUT). If the upload fails, the report is copied to the clipboard.
# Env: HC_OUT=<file> output path, HC_NO_UPLOAD=1 skip upload, HC_QUIET=1 no console output.
$HCServer = '__HARDCHECK_SERVER__'
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
if (-not $env:HC_QUIET) { Write-Host 'HardCheck: collecting hardware info (10-20 s)...' -ForegroundColor Cyan }

function D($v) { if ($v -is [datetime]) { $v.ToString('yyyy-MM-dd') } else { $null } }
function T($v) { if ($null -eq $v) { $null } else { "$v".Trim() } }

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

$cs   = Get-CimInstance Win32_ComputerSystem
$os   = Get-CimInstance Win32_OperatingSystem
$cpu  = Get-CimInstance Win32_Processor | Select-Object -First 1
$bb   = Get-CimInstance Win32_BaseBoard | Select-Object -First 1
$bios = Get-CimInstance Win32_BIOS | Select-Object -First 1
$enc  = Get-CimInstance Win32_SystemEnclosure | Select-Object -First 1
$bat  = @(Get-CimInstance Win32_Battery)

# CPU microcode revision (raw 8 bytes, hex)
$cpuReg = Get-ItemProperty 'HKLM:\HARDWARE\DESCRIPTION\System\CentralProcessor\0'
$ucode = $null
$rev = $cpuReg.'Update Revision'
if ($rev -is [byte[]]) { $ucode = ($rev | ForEach-Object { $_.ToString('x2') }) -join '' }

# RAM modules (no serial numbers)
$ram = @(Get-CimInstance Win32_PhysicalMemory | ForEach-Object {
  [ordered]@{
    sizeGB     = [math]::Round($_.Capacity / 1GB, 1)
    speed      = $_.Speed
    configured = $_.ConfiguredClockSpeed
    locator    = T $_.DeviceLocator
    bank       = T $_.BankLabel
    vendor     = T $_.Manufacturer
    part       = T $_.PartNumber
    type       = $_.SMBIOSMemoryType
    formFactor = $_.FormFactor
  }
})
$slots = (Get-CimInstance Win32_PhysicalMemoryArray | Where-Object { $_.Use -eq 3 } | Measure-Object -Property MemoryDevices -Sum).Sum

# VRAM from driver registry (Win32_VideoController caps at 4 GB)
$vram = @{}
Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}' -ErrorAction SilentlyContinue | ForEach-Object {
  $p = Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue
  $q = $p.'HardwareInformation.qwMemorySize'
  if ($q -is [byte[]]) { $q = [BitConverter]::ToInt64($q, 0) }
  if ($p.DriverDesc -and $q) { $vram[$p.DriverDesc] = [math]::Round([double]$q / 1GB, 1) }
}

# GPUs + PCIe link
$gpus = @(Get-CimInstance Win32_VideoController | ForEach-Object {
  $g = $_
  $pcie = [ordered]@{}
  if ($g.PNPDeviceID -like 'PCI\*') {
    $props = Get-PnpDeviceProperty -InstanceId $g.PNPDeviceID -KeyName 'DEVPKEY_PciDevice_CurrentLinkWidth','DEVPKEY_PciDevice_MaxLinkWidth','DEVPKEY_PciDevice_CurrentLinkSpeed','DEVPKEY_PciDevice_MaxLinkSpeed'
    foreach ($p in $props) { if ($null -ne $p.Data) { $pcie[($p.KeyName -replace '^DEVPKEY_PciDevice_', '')] = $p.Data } }
  }
  [ordered]@{
    name       = T $g.Name
    vendor     = T $g.AdapterCompatibility
    driver     = T $g.DriverVersion
    driverDate = D $g.DriverDate
    pnp        = ($g.PNPDeviceID -replace '&SUBSYS.*$', '')
    vramGB     = $vram[$g.Name]
    curW       = $g.CurrentHorizontalResolution
    curH       = $g.CurrentVerticalResolution
    curHz      = $g.CurrentRefreshRate
    pcie       = $pcie
  }
})

# Active displays: current mode, best refresh at this resolution, sanitized EDID
$displays = @()
try {
  if (-not ('HCDisp' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
public class HCDisplay {
  public string Adapter { get; set; }
  public bool Primary { get; set; }
  public int Width { get; set; }
  public int Height { get; set; }
  public int Hz { get; set; }
  public int MaxHzAtRes { get; set; }
  public int MaxHz { get; set; }
  public int MaxWidth { get; set; }
  public int MaxHeight { get; set; }
  public string Monitor { get; set; }
  public string Instance { get; set; }
}
public static class HCDisp {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  public struct DISPLAY_DEVICE {
    public int cb;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string DeviceName;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string DeviceString;
    public int StateFlags;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string DeviceID;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string DeviceKey;
  }
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  public struct DEVMODE {
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string dmDeviceName;
    public short dmSpecVersion; public short dmDriverVersion; public short dmSize; public short dmDriverExtra;
    public int dmFields;
    public int dmPositionX; public int dmPositionY; public int dmDisplayOrientation; public int dmDisplayFixedOutput;
    public short dmColor; public short dmDuplex; public short dmYResolution; public short dmTTOption; public short dmCollate;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string dmFormName;
    public short dmLogPixels; public int dmBitsPerPel; public int dmPelsWidth; public int dmPelsHeight;
    public int dmDisplayFlags; public int dmDisplayFrequency;
    public int dmICMMethod; public int dmICMIntent; public int dmMediaType; public int dmDitherType;
    public int dmReserved1; public int dmReserved2; public int dmPanningWidth; public int dmPanningHeight;
  }
  [DllImport("user32.dll", CharSet = CharSet.Unicode, EntryPoint = "EnumDisplayDevicesW")]
  static extern bool EnumDisplayDevices(string lpDevice, uint iDevNum, ref DISPLAY_DEVICE lpDisplayDevice, uint dwFlags);
  [DllImport("user32.dll", CharSet = CharSet.Unicode, EntryPoint = "EnumDisplaySettingsW")]
  static extern bool EnumDisplaySettings(string lpszDeviceName, int iModeNum, ref DEVMODE lpDevMode);

  static DEVMODE NewMode() { DEVMODE m = new DEVMODE(); m.dmSize = (short)Marshal.SizeOf(typeof(DEVMODE)); return m; }
  static DISPLAY_DEVICE NewDev() { DISPLAY_DEVICE d = new DISPLAY_DEVICE(); d.cb = Marshal.SizeOf(typeof(DISPLAY_DEVICE)); return d; }

  public static List<HCDisplay> Get() {
    List<HCDisplay> list = new List<HCDisplay>();
    DISPLAY_DEVICE d = NewDev();
    for (uint i = 0; i < 64 && EnumDisplayDevices(null, i, ref d, 0); i++) {
      if ((d.StateFlags & 1) != 0) {
        HCDisplay x = new HCDisplay();
        x.Adapter = d.DeviceString;
        x.Primary = (d.StateFlags & 4) != 0;
        DEVMODE cur = NewMode();
        if (EnumDisplaySettings(d.DeviceName, -1, ref cur)) { x.Width = cur.dmPelsWidth; x.Height = cur.dmPelsHeight; x.Hz = cur.dmDisplayFrequency; }
        for (int k = 0; k < 10000; k++) {
          DEVMODE m = NewMode();
          if (!EnumDisplaySettings(d.DeviceName, k, ref m)) break;
          if (m.dmDisplayFrequency > x.MaxHz) x.MaxHz = m.dmDisplayFrequency;
          if (m.dmPelsWidth == x.Width && m.dmPelsHeight == x.Height && m.dmDisplayFrequency > x.MaxHzAtRes) x.MaxHzAtRes = m.dmDisplayFrequency;
          if ((long)m.dmPelsWidth * m.dmPelsHeight > (long)x.MaxWidth * x.MaxHeight) { x.MaxWidth = m.dmPelsWidth; x.MaxHeight = m.dmPelsHeight; }
        }
        DISPLAY_DEVICE mon = NewDev();
        if (EnumDisplayDevices(d.DeviceName, 0, ref mon, 1)) {
          x.Monitor = mon.DeviceString;
          string id = mon.DeviceID ?? "";
          if (id.StartsWith(@"\\?\")) id = id.Substring(4);
          int b = id.IndexOf("#{");
          if (b > 0) id = id.Substring(0, b);
          x.Instance = id.Replace('#', '\\');
        }
        list.Add(x);
      }
      d = NewDev();
    }
    return list;
  }
}
'@
  }
  $displays = @([HCDisp]::Get() | ForEach-Object {
    $x = $_
    $edid = $null
    if ($x.Instance) {
      $e = (Get-ItemProperty ("HKLM:\SYSTEM\CurrentControlSet\Enum\" + $x.Instance + "\Device Parameters")).EDID
      if ($e -is [byte[]] -and $e.Length -ge 128) {
        $b = [byte[]]$e[0..127]
        for ($i = 12; $i -lt 16; $i++) { $b[$i] = 0 }                 # strip serial number
        foreach ($o in 54, 72, 90, 108) {                              # strip serial string descriptor
          if ($b[$o] -eq 0 -and $b[$o + 1] -eq 0 -and $b[$o + 3] -eq 0xFF) { for ($j = $o + 5; $j -lt $o + 18; $j++) { $b[$j] = 0x20 } }
        }
        $edid = [Convert]::ToBase64String($b)
      }
    }
    $parts = "$($x.Instance)".Split('\')
    [ordered]@{
      adapter = $x.Adapter; primary = $x.Primary
      w = $x.Width; h = $x.Height; hz = $x.Hz
      maxHzAtRes = $x.MaxHzAtRes; maxHz = $x.MaxHz; maxW = $x.MaxWidth; maxH = $x.MaxHeight
      monitor = $x.Monitor
      pnp = if ($parts.Length -ge 2) { $parts[0] + '\' + $parts[1] } else { $null }
      edid = $edid
    }
  })
} catch { $displays = @() }

# Disks
$sysDisk = $null
try { $sysDisk = (Get-Partition -DriveLetter $env:SystemDrive.Substring(0, 1)).DiskNumber } catch {}
$disks = @(Get-PhysicalDisk | ForEach-Object {
  $d = $_
  $r = $null
  if ($isAdmin) { $r = $d | Get-StorageReliabilityCounter }
  [ordered]@{
    name   = T $d.FriendlyName
    media  = "$($d.MediaType)"
    bus    = "$($d.BusType)"
    sizeGB = [math]::Round($d.Size / 1GB)
    health = "$($d.HealthStatus)"
    system = ("$($d.DeviceId)" -eq "$sysDisk")
    wear   = $r.Wear
    temp   = $r.Temperature
    hours  = $r.PowerOnHours
  }
})
$ld = Get-CimInstance Win32_LogicalDisk -Filter ("DeviceID='" + $env:SystemDrive + "'")

# Power plan (GUID only, names are localized)
$pp = (powercfg /getactivescheme) -join ' '
$ppGuid = if ($pp -match '([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})') { $Matches[1].ToLower() } else { $null }

# Virtualization-based security / Memory integrity (HVCI)
$dg = Get-CimInstance -Namespace root\Microsoft\Windows\DeviceGuard -ClassName Win32_DeviceGuard

$report = [ordered]@{
  v       = 1
  tool    = 'hardcheck-ps/1.1'
  created = (Get-Date).ToString('yyyy-MM-dd HH:mm')
  admin   = $isAdmin
  system  = [ordered]@{ vendor = T $cs.Manufacturer; model = T $cs.Model; laptop = [bool]($cs.PCSystemType -eq 2 -or $bat.Count -gt 0); chassis = @($enc.ChassisTypes) }
  os      = [ordered]@{ name = T $os.Caption; build = [int]$os.BuildNumber; version = $os.Version }
  cpu     = [ordered]@{ name = T $cpu.Name; vendor = T $cpu.Manufacturer; cores = $cpu.NumberOfCores; threads = $cpu.NumberOfLogicalProcessors; maxMHz = $cpu.MaxClockSpeed; id = T $cpuReg.Identifier; ucode = $ucode }
  board   = [ordered]@{ vendor = T $bb.Manufacturer; model = T $bb.Product }
  bios    = [ordered]@{ vendor = T $bios.Manufacturer; version = T $bios.SMBIOSBIOSVersion; date = D $bios.ReleaseDate }
  ram     = [ordered]@{ slots = $slots; totalGB = [math]::Round($cs.TotalPhysicalMemory / 1GB, 1); modules = $ram }
  gpus    = $gpus
  displays = $displays
  disks   = $disks
  sysDrive = [ordered]@{ letter = $env:SystemDrive; sizeGB = [math]::Round($ld.Size / 1GB); freeGB = [math]::Round($ld.FreeSpace / 1GB, 1) }
  power   = [ordered]@{ scheme = $ppGuid }
  security = [ordered]@{ vbs = $dg.VirtualizationBasedSecurityStatus; hvci = [bool](@($dg.SecurityServicesRunning) -contains 2) }
}

$json = $report | ConvertTo-Json -Depth 6 -Compress
$utf8 = New-Object System.Text.UTF8Encoding $false
$file = $env:HC_OUT
if (-not $file) { $file = Join-Path ([Environment]::GetFolderPath('Desktop')) 'hardcheck-report.json' }
[IO.File]::WriteAllText($file, $json, $utf8)

# Upload to the server that served this script (the placeholder is replaced on download).
$url = $null
if ($HCServer -match '^https?://' -and -not $env:HC_NO_UPLOAD) {
  try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $resp = Invoke-RestMethod -Method Post -Uri ($HCServer.TrimEnd('/') + '/api/v1/reports') -ContentType 'application/json; charset=utf-8' -Body ($utf8.GetBytes($json)) -TimeoutSec 30 -ErrorAction Stop
    $url = $resp.url
  } catch { $url = $null }
}
$clip = $false
if (-not $url) { try { Set-Clipboard -Value $json -ErrorAction Stop; $clip = $true } catch {} }

if (-not $env:HC_QUIET) {
  Write-Host ''
  Write-Host ("  CPU : " + $report.cpu.name)
  foreach ($g in $gpus) { Write-Host ("  GPU : " + $g.name) }
  Write-Host ("  RAM : " + $report.ram.totalGB + " GB, modules: " + $ram.Count)
  Write-Host ''
  Write-Host 'Done!' -ForegroundColor Green
  if ($url) {
    Write-Host ('Your report: ' + $url) -ForegroundColor Green
    Start-Process $url
  } elseif ($clip) {
    Write-Host 'Report is copied to clipboard. Open the HardCheck page and press Ctrl+V.' -ForegroundColor Green
  }
  Write-Host ('Saved to: ' + $file)
  if (-not $isAdmin) { Write-Host 'Tip: run as Administrator to also check SSD/HDD wear (SMART).' -ForegroundColor DarkGray }
}
}
