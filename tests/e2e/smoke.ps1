param(
  [string]$BaseUrl = "http://localhost",
  [string]$Email = "requester@example.com",
  [string]$Password = $env:DEMO_PASSWORD
)
$ErrorActionPreference = "Stop"
if (-not $Password) { throw "Set DEMO_PASSWORD or pass -Password" }

function PostJson($Uri, $Body, $Headers = @{}) {
  $bytes = [Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 20))
  Invoke-RestMethod -Method Post -Uri $Uri -Headers $Headers -ContentType "application/json; charset=utf-8" -Body $bytes -TimeoutSec 30
}

$login = PostJson "$BaseUrl/api/v1/auth/login" @{ username = $Email; password = $Password }
if (-not $login.token) { throw "login returned no token" }
$auth = @{ Authorization = "Bearer $($login.token)" }
Write-Host "OK login: $($login.user.email)"

$dashboard = Invoke-RestMethod "$BaseUrl/api/v1/dashboard" -Headers $auth -TimeoutSec 20
Write-Host "OK dashboard: total=$($dashboard.total) pending=$($dashboard.pending)"
if ($dashboard.total -lt 0) { throw "invalid dashboard total" }

$key = "e2e-smoke-" + [guid]::NewGuid().ToString("N")
$payload = @{
  employee = $Email
  approver = "approver@example.com"
  services = @("EMAIL")
  reason = "E2E smoke test of the AccessFlow request path"
  start_date = (Get-Date).AddDays(1).ToString("yyyy-MM-dd")
  end_date = (Get-Date).AddDays(30).ToString("yyyy-MM-dd")
}
$headers = $auth.Clone()
$headers["Idempotency-Key"] = $key
$first = PostJson "$BaseUrl/api/v1/requests" $payload $headers
$second = PostJson "$BaseUrl/api/v1/requests" $payload $headers
if ($first.request.request_id -ne $second.request.request_id) { throw "idempotency failed" }
Write-Host "OK idempotent create: $($first.request.request_id)"

$requestId = $first.request.request_id
$detail = Invoke-RestMethod "$BaseUrl/api/v1/requests/$requestId" -Headers $auth -TimeoutSec 20
if ($detail.status -ne "Pending") { throw "expected Pending, got $($detail.status)" }
Write-Host "OK request detail: $requestId status=Pending"
Write-Host "SMOKE TEST PASSED"
