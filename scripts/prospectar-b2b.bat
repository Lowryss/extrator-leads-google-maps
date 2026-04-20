@echo off
setlocal enabledelayedexpansion

REM ================================================================
REM  PROSPECTADOR B2B — Alto Ticket (1-2K+)
REM  Modo: Grid por cidade + extração de e-mail + score qualificado
REM
REM  USO: prospectar-b2b.bat [cidade] [celula_km]
REM       prospectar-b2b.bat sao-paulo 1.0
REM       prospectar-b2b.bat rio 2.0
REM ================================================================

REM -- Binário (ajuste o caminho se necessário)
set SCRAPER=.\google-maps-scraper.exe

REM -- Arquivo de queries (use o de alto ticket)
set QUERIES=..\queries-alto-ticket.txt

REM -- Pasta de resultados
set OUTPUT_DIR=..\resultados
if not exist "%OUTPUT_DIR%" mkdir "%OUTPUT_DIR%"

REM -- Parâmetros padrão
set CIDADE=%1
set CELL=%2
if "%CELL%"=="" set CELL=1.0

REM -- Timestamp para nomear o arquivo
for /f "tokens=2 delims==" %%I in ('wmic os get localdatetime /value') do set DT=%%I
set TIMESTAMP=%DT:~0,8%_%DT:~8,6%
set OUTPUT=%OUTPUT_DIR%\leads_%CIDADE%_%TIMESTAMP%.csv

REM -- Bounding boxes por cidade
if /i "%CIDADE%"=="sao-paulo"    set BBOX=-23.70,-46.83,-23.40,-46.36
if /i "%CIDADE%"=="sp-grande"    set BBOX=-24.01,-46.83,-23.35,-46.36
if /i "%CIDADE%"=="rio"          set BBOX=-23.08,-43.80,-22.74,-43.10
if /i "%CIDADE%"=="belo-horizonte" set BBOX=-20.10,-44.10,-19.77,-43.85
if /i "%CIDADE%"=="curitiba"     set BBOX=-25.63,-49.42,-25.32,-49.18
if /i "%CIDADE%"=="porto-alegre" set BBOX=-30.28,-51.33,-29.94,-51.06
if /i "%CIDADE%"=="brasilia"     set BBOX=-15.93,-48.28,-15.51,-47.80
if /i "%CIDADE%"=="salvador"     set BBOX=-13.05,-38.65,-12.83,-38.37
if /i "%CIDADE%"=="fortaleza"    set BBOX=-3.90,-38.63,-3.68,-38.41
if /i "%CIDADE%"=="recife"       set BBOX=-8.18,-35.02,-7.97,-34.87
if /i "%CIDADE%"=="campinas"     set BBOX=-23.05,-47.18,-22.83,-46.97
if /i "%CIDADE%"=="florianopolis" set BBOX=-27.70,-48.60,-27.49,-48.43
if /i "%CIDADE%"=="goiania"      set BBOX=-16.80,-49.42,-16.59,-49.17
if /i "%CIDADE%"=="manaus"       set BBOX=-3.18,-60.10,-2.97,-59.85

if "%BBOX%"=="" (
    echo.
    echo [ERRO] Cidade "%CIDADE%" nao reconhecida.
    echo.
    echo Cidades disponíveis:
    echo   sao-paulo, sp-grande, rio, belo-horizonte, curitiba
    echo   porto-alegre, brasilia, salvador, fortaleza, recife
    echo   campinas, florianopolis, goiania, manaus
    echo.
    echo Exemplo: prospectar-b2b.bat sao-paulo 1.0
    exit /b 1
)

echo.
echo ================================================================
echo  PROSPECTADOR B2B — %CIDADE%
echo  Grid: %BBOX%
echo  Célula: %CELL% km
echo  Queries: %QUERIES%
echo  Saída: %OUTPUT%
echo ================================================================
echo.

REM -- Executa o scraper com todos os flags otimizados
%SCRAPER% ^
  -input "%QUERIES%" ^
  -output "%OUTPUT%" ^
  -grid-bbox "%BBOX%" ^
  -grid-cell %CELL% ^
  -lang pt ^
  -depth 15 ^
  -c 5 ^
  -email

echo.
echo ================================================================
echo  Concluído! Arquivo gerado: %OUTPUT%
echo  Filtre a coluna "Qualificação" por PREMIUM ou QUALIFICADO.
echo ================================================================
