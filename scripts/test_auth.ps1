# =====================================================================
#  Tests manuels des routes Auth (POST /auth/register, POST /auth/login)
#
#  Avant de lancer :
#    1. Demarrer Docker Desktop
#    2. docker compose up -d
#    3. go run ./cmd/api        (dans un autre terminal, laisser tourner)
#
#  Lancer (depuis la racine du projet) :
#    powershell -ExecutionPolicy Bypass -File scripts\test_auth.ps1
# =====================================================================

$Base = "http://localhost:8080"
# Email unique a chaque lancement, sinon le 2e lancement donnerait 409 au lieu de 201
$Email = "vendeur$(Get-Date -Format 'yyyyMMddHHmmss')@test.com"
$Password = "secret123"

$script:Passed = 0
$script:Failed = 0

# Envoie une requete et renvoie le code HTTP + le corps, MEME en cas d'erreur.
# (Invoke-WebRequest leve une exception pour les codes 4xx/5xx : on la rattrape
#  pour lire quand meme le code et le message renvoyes par l'API.)
function Invoke-Api {
    param([string]$Method, [string]$Path, [string]$Body)
    try {
        $r = Invoke-WebRequest -Method $Method -Uri "$Base$Path" -ContentType "application/json" -Body $Body -UseBasicParsing
        return @{ Code = [int]$r.StatusCode; Content = $r.Content }
    } catch {
        $resp = $_.Exception.Response
        if ($null -eq $resp) { throw }   # serveur injoignable : vraie erreur
        $reader = New-Object System.IO.StreamReader($resp.GetResponseStream())
        return @{ Code = [int]$resp.StatusCode; Content = $reader.ReadToEnd() }
    }
}

# Lance un cas de test et compare le code obtenu au code attendu.
function Test-Case {
    param([string]$Name, [int]$Expected, [string]$Method, [string]$Path, [string]$Body)
    $res = Invoke-Api -Method $Method -Path $Path -Body $Body
    if ($res.Code -eq $Expected) {
        Write-Host ("[OK]   {0,-45} attendu {1}, obtenu {2}" -f $Name, $Expected, $res.Code) -ForegroundColor Green
        $script:Passed++
    } else {
        Write-Host ("[ECHEC] {0,-44} attendu {1}, obtenu {2}" -f $Name, $Expected, $res.Code) -ForegroundColor Red
        Write-Host "        reponse : $($res.Content)" -ForegroundColor DarkGray
        $script:Failed++
    }
    return $res
}

# --- 0. Le serveur tourne-t-il ? ---------------------------------------
try {
    Invoke-WebRequest -Uri "$Base/health" -UseBasicParsing | Out-Null
} catch {
    Write-Host "Serveur injoignable sur $Base : lance d'abord 'go run ./cmd/api'." -ForegroundColor Red
    exit 1
}
Write-Host "Serveur OK - email de test : $Email`n"

# --- 1. Register ---------------------------------------------------------
Write-Host "== POST /auth/register ==" -ForegroundColor Cyan
$body = '{"email":"' + $Email + '","password":"' + $Password + '","role":"seller"}'
$reg = Test-Case "inscription valide" 201 Post "/auth/register" $body

if ($reg.Code -eq 201) {
    Write-Host "        reponse : $($reg.Content)" -ForegroundColor DarkGray
    if ($reg.Content -match "password") {
        Write-Host "[ECHEC] le hash du mot de passe apparait dans la reponse !" -ForegroundColor Red
        $script:Failed++
    } else {
        Write-Host "[OK]   pas de mot de passe dans la reponse" -ForegroundColor Green
        $script:Passed++
    }
}

Test-Case "meme email une 2e fois"             409 Post "/auth/register" $body | Out-Null
Test-Case "role inconnu (admin)"               422 Post "/auth/register" ('{"email":"a' + $Email + '","password":"secret123","role":"admin"}') | Out-Null
Test-Case "mot de passe trop court"            422 Post "/auth/register" ('{"email":"b' + $Email + '","password":"123","role":"buyer"}') | Out-Null
Test-Case "email invalide"                     422 Post "/auth/register" '{"email":"pas-un-email","password":"secret123","role":"buyer"}' | Out-Null
Test-Case "email au format 'nom <adresse>'"    422 Post "/auth/register" '{"email":"bob <bob@x.com>","password":"secret123","role":"buyer"}' | Out-Null
Test-Case "JSON illisible"                     400 Post "/auth/register" '{pas du json' | Out-Null

# --- 2. Login ------------------------------------------------------------
Write-Host "`n== POST /auth/login ==" -ForegroundColor Cyan
$login = Test-Case "connexion valide" 200 Post "/auth/login" ('{"email":"' + $Email + '","password":"' + $Password + '"}')

if ($login.Code -eq 200) {
    $token = ($login.Content | ConvertFrom-Json).token
    Write-Host "        token : $token" -ForegroundColor DarkGray
}

Test-Case "email en MAJUSCULES (normalise)"    200 Post "/auth/login" ('{"email":"' + $Email.ToUpper() + '","password":"' + $Password + '"}') | Out-Null
Test-Case "mauvais mot de passe"               401 Post "/auth/login" ('{"email":"' + $Email + '","password":"mauvais"}') | Out-Null
Test-Case "email inconnu"                      401 Post "/auth/login" '{"email":"inconnu@test.com","password":"secret123"}' | Out-Null
Test-Case "champs vides"                       401 Post "/auth/login" '{"email":"","password":""}' | Out-Null
Test-Case "JSON illisible"                     400 Post "/auth/login" '{pas du json' | Out-Null

# --- Bilan ---------------------------------------------------------------
Write-Host ""
$color = if ($script:Failed -eq 0) { "Green" } else { "Red" }
Write-Host "Bilan : $($script:Passed) OK, $($script:Failed) ECHEC(S)" -ForegroundColor $color
if ($script:Failed -gt 0) { exit 1 }
