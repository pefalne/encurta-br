"""Funções auxiliares sem dependência de banco."""
import re
import secrets
from urllib.parse import urlsplit

# Sem caracteres ambíguos (0/O, 1/l/I) para facilitar ditar o link.
ALFABETO = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
TAMANHO_CODIGO = 7

PADRAO_CODIGO = re.compile(r"^[A-Za-z0-9_-]{3,32}$")

# Rotas do redirecionador e nomes que podem confundir quem recebe o link.
CODIGOS_RESERVADOS = {
    "saude", "admin", "api", "static", "painel", "entrar", "sair", "cadastro",
    "login", "logout", "links", "favicon.ico", "robots.txt",
}


def gerar_codigo(tamanho: int = TAMANHO_CODIGO) -> str:
    return "".join(secrets.choice(ALFABETO) for _ in range(tamanho))


_ROBOS = re.compile(
    r"bot|crawl|spider|slurp|facebookexternalhit|whatsapp|telegram|preview|"
    r"curl|wget|python-requests|httpclient|go-http-client|headless",
    re.IGNORECASE,
)


def classificar_dispositivo(user_agent: str) -> str:
    """Classifica o user-agent em Celular, Tablet, Computador, Robô ou Desconhecido."""
    ua = (user_agent or "").lower()
    if not ua.strip():
        return "Desconhecido"
    if _ROBOS.search(ua):
        return "Robô"
    if "ipad" in ua or "tablet" in ua or ("android" in ua and "mobile" not in ua):
        return "Tablet"
    if "mobi" in ua or "iphone" in ua or "ipod" in ua or "android" in ua:
        return "Celular"
    if any(p in ua for p in ("windows", "macintosh", "mac os", "x11", "linux", "cros")):
        return "Computador"
    return "Desconhecido"


def dominio_do_referer(referer: str) -> str:
    """Reduz o referer ao domínio ('www.' removido). Vazio vira 'Acesso direto'."""
    if not referer:
        return "Acesso direto"
    try:
        host = urlsplit(referer).hostname or ""
    except ValueError:
        host = ""
    if not host:
        return "Outros"
    return host.removeprefix("www.")


PAISES = {
    "BR": "Brasil", "PT": "Portugal", "US": "Estados Unidos", "AR": "Argentina",
    "UY": "Uruguai", "PY": "Paraguai", "CL": "Chile", "CO": "Colômbia", "MX": "México",
    "PE": "Peru", "BO": "Bolívia", "VE": "Venezuela", "EC": "Equador", "CA": "Canadá",
    "ES": "Espanha", "FR": "França", "DE": "Alemanha", "IT": "Itália", "GB": "Reino Unido",
    "IE": "Irlanda", "NL": "Países Baixos", "JP": "Japão", "CN": "China", "IN": "Índia",
    "AO": "Angola", "MZ": "Moçambique", "CV": "Cabo Verde",
}


def nome_do_pais(codigo: str) -> str:
    if not codigo:
        return "Não informado"
    return PAISES.get(codigo.upper(), codigo.upper())


def bandeira(codigo: str) -> str:
    """Converte 'BR' no emoji de bandeira correspondente."""
    if not codigo or len(codigo) != 2 or not codigo.isalpha():
        return "🌐"
    return "".join(chr(0x1F1E6 + ord(c) - ord("A")) for c in codigo.upper())
