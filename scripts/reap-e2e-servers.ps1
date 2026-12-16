# Stops e2e servers left behind by an interrupted Playwright run on Windows.
# Playwright starts api, worker and publisher through `go run`; when the run is killed,
# the go.exe parents and their server children survive and keep PostgreSQL connections open.
# A leaked server is one whose go.exe parent has lost its own parent. Live runs are left alone.
$leaked = Get-CimInstance Win32_Process |
  Where-Object { $_.Name -in 'api.exe', 'worker.exe', 'publisher.exe' } |
  Where-Object {
    $parent = Get-CimInstance Win32_Process -Filter "ProcessId=$($_.ParentProcessId)"
    $parent -and $parent.Name -eq 'go.exe' -and -not (Get-Process -Id $parent.ParentProcessId -ErrorAction SilentlyContinue)
  }
foreach ($p in $leaked) {
  Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue
  Stop-Process -Id $p.ParentProcessId -Force -ErrorAction SilentlyContinue
}
Write-Output "reaped $(@($leaked).Count) leaked e2e server(s)"
