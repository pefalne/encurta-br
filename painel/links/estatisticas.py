"""Agregações de cliques para a página de estatísticas de um link."""
from collections import Counter
from dataclasses import dataclass
from datetime import datetime, time, timedelta

from django.db.models import Count
from django.db.models.functions import TruncDate
from django.utils import timezone

from .utils import bandeira, classificar_dispositivo, dominio_do_referer, nome_do_pais

MESES = ["jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"]


@dataclass
class Fatia:
    rotulo: str
    total: int
    percentual: float
    extra: str = ""


def _fatias(contagem: Counter, limite: int = 8, extra=None) -> list[Fatia]:
    total = sum(contagem.values()) or 1
    itens = contagem.most_common()
    if len(itens) > limite:
        resto = sum(n for _, n in itens[limite - 1 :])
        itens = itens[: limite - 1] + [("Outros", resto)]
    return [
        Fatia(rotulo=str(r), total=n, percentual=round(100 * n / total, 1), extra=extra(r) if extra else "")
        for r, n in itens
    ]


def cliques_por_dia(link, dias: int = 30, agora=None) -> list[tuple]:
    """Lista (data, total) dos últimos `dias` dias, no fuso do painel, incluindo dias zerados."""
    fuso = timezone.get_current_timezone()
    hoje = timezone.localdate(agora or timezone.now())
    primeiro = hoje - timedelta(days=dias - 1)
    inicio = timezone.make_aware(datetime.combine(primeiro, time.min), fuso)
    linhas = (
        link.cliques.filter(criado_em__gte=inicio)
        .annotate(dia=TruncDate("criado_em", tzinfo=fuso))
        .values("dia")
        .annotate(total=Count("id"))
    )
    por_dia = {linha["dia"]: linha["total"] for linha in linhas}
    return [(primeiro + timedelta(days=i), por_dia.get(primeiro + timedelta(days=i), 0)) for i in range(dias)]


def grafico_barras(serie: list[tuple], largura: int = 720, altura: int = 200) -> dict:
    """Pré-calcula as coordenadas de um gráfico de barras em SVG (sem JavaScript)."""
    margem_esq, margem_dir, margem_topo, margem_base = 36, 8, 12, 26
    area_l = largura - margem_esq - margem_dir
    area_a = altura - margem_topo - margem_base
    maximo = max((n for _, n in serie), default=0)
    escala_max = max(4, _arredondar_para_cima(maximo))
    passo = area_l / max(len(serie), 1)
    largura_barra = max(passo * 0.68, 1)

    barras = []
    for i, (dia, total) in enumerate(serie):
        h = 0 if total == 0 else max(area_a * total / escala_max, 2)
        barras.append(
            {
                "x": _n(margem_esq + i * passo + (passo - largura_barra) / 2),
                "y": _n(margem_topo + area_a - (h if total else 1)),
                "w": _n(largura_barra),
                "h": _n(h if total else 1),
                "total": total,
                "dia": f"{dia.day:02d} {MESES[dia.month - 1]}",
                "rotulo": (i % 5 == 0 or i == len(serie) - 1),
                "cx": _n(margem_esq + i * passo + passo / 2),
            }
        )
    linhas_guia = []
    for k in range(5):
        valor = escala_max * k / 4
        linhas_guia.append(
            {"y": _n(margem_topo + area_a - area_a * k / 4), "valor": _n(valor)}
        )
    return {
        "largura": largura,
        "altura": altura,
        "barras": barras,
        "linhas": linhas_guia,
        "x0": margem_esq,
        "x_rotulo": margem_esq - 8,
        "x1": largura - margem_dir,
        "base_rotulo": altura - 6,
        "total": sum(n for _, n in serie),
        "maximo": maximo,
    }


def _n(valor: float) -> str:
    """Número para atributo SVG: sempre com ponto decimal, nunca localizado ("12,5" quebra o SVG)."""
    return f"{valor:.2f}".rstrip("0").rstrip(".")


def _arredondar_para_cima(n: int) -> int:
    if n <= 4:
        return 4
    for passo in (4, 8, 20, 40, 100, 200, 400, 1000, 2000, 4000, 10000):
        if n <= passo:
            return passo
    return ((n // 10000) + 1) * 10000


def por_pais(link) -> list[Fatia]:
    linhas = link.cliques.values("pais").annotate(total=Count("id"))
    contagem = Counter({linha["pais"]: linha["total"] for linha in linhas})
    fatias = _fatias(contagem, extra=bandeira)
    for f in fatias:
        if f.rotulo != "Outros":
            f.rotulo = nome_do_pais(f.rotulo)
    return fatias


def por_referer(link) -> list[Fatia]:
    contagem: Counter = Counter()
    for linha in link.cliques.values("referer").annotate(total=Count("id")):
        contagem[dominio_do_referer(linha["referer"])] += linha["total"]
    return _fatias(contagem)


def por_dispositivo(link) -> list[Fatia]:
    contagem: Counter = Counter()
    for linha in link.cliques.values("user_agent").annotate(total=Count("id")):
        contagem[classificar_dispositivo(linha["user_agent"])] += linha["total"]
    return _fatias(contagem)


def resumo(link, agora=None) -> dict:
    serie = cliques_por_dia(link, agora=agora)
    agora = agora or timezone.now()
    return {
        "serie": serie,
        "grafico": grafico_barras(serie),
        "total": link.cliques.count(),
        "ultimos_30": sum(n for _, n in serie),
        "ultimos_7": sum(n for _, n in serie[-7:]),
        "hoje": serie[-1][1] if serie else 0,
        "ultimo_clique": link.cliques.order_by("-criado_em").values_list("criado_em", flat=True).first(),
        "paises": por_pais(link),
        "referers": por_referer(link),
        "dispositivos": por_dispositivo(link),
    }
